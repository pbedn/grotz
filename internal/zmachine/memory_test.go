package zmachine

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"testing"

	"grotz/internal/story"
)

const (
	testStatic = 0x401
	testLength = 0x10004
	testPC     = 0x450
)

func testStoryBytes() []byte {
	data := make([]byte, testLength)
	data[0] = 3
	binary.BigEndian.PutUint16(data[0x04:], 0x450)
	binary.BigEndian.PutUint16(data[0x06:], testPC)
	binary.BigEndian.PutUint16(data[0x08:], 0x440)
	binary.BigEndian.PutUint16(data[0x0a:], 0x190)
	binary.BigEndian.PutUint16(data[0x0c:], 0x201)
	binary.BigEndian.PutUint16(data[0x0e:], testStatic)
	binary.BigEndian.PutUint16(data[0x18:], 0x40)
	binary.BigEndian.PutUint16(data[0x1a:], testLength/2)
	data[testStatic-1], data[testStatic] = 0x12, 0x34
	data[testLength-2], data[testLength-1] = 0xab, 0xcd
	return data
}

func loadTestImage(t testing.TB) *story.Image {
	t.Helper()
	data := testStoryBytes()
	image, err := story.Load(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return image
}

func TestMemoryReads(t *testing.T) {
	m := newMemory(loadTestImage(t))
	for _, tc := range []struct {
		addr int
		want uint16
	}{
		{0, 0x0300},
		{testStatic - 1, 0x1234},
		{testStatic, 0x3400},
		{testLength - 2, 0xabcd},
	} {
		got, err := m.wordAt(tc.addr)
		if got != tc.want || err != nil {
			t.Errorf("word at %#x = %#x, %v, want %#x", tc.addr, got, err, tc.want)
		}
	}
	if got, err := m.byteAt(testLength - 1); got != 0xcd || err != nil {
		t.Errorf("last byte = %#x, %v, want 0xcd", got, err)
	}
	for _, addr := range []int{-1, testLength, math.MaxInt} {
		if _, err := m.byteAt(addr); !errors.Is(err, errMemoryBounds) {
			t.Errorf("byte at %#x: %v, want bounds error", addr, err)
		}
	}
	if _, err := m.wordAt(testLength - 1); !errors.Is(err, errMemoryBounds) {
		t.Errorf("word at last byte: %v, want bounds error", err)
	}
}

func TestMemoryWritesAndReset(t *testing.T) {
	image := loadTestImage(t)
	m, other := newMemory(image), newMemory(image)
	if err := m.setWord(0x201, 0xbcde); err != nil {
		t.Fatal(err)
	}
	if got, err := m.wordAt(0x201); got != 0xbcde || err != nil {
		t.Errorf("unaligned word = %#x, %v, want 0xbcde", got, err)
	}
	if err := m.setByte(testStatic-1, 0x56); err != nil {
		t.Fatal(err)
	}
	if err := m.setWord(testStatic-1, 0x789a); !errors.Is(err, errReadOnly) {
		t.Errorf("cross-boundary write = %v, want read-only error", err)
	}
	if err := m.setByte(testStatic, 0xff); !errors.Is(err, errReadOnly) {
		t.Errorf("static byte write = %v, want read-only error", err)
	}
	if got, err := m.wordAt(testStatic - 1); got != 0x5634 || err != nil {
		t.Errorf("word after rejected write = %#x, %v, want 0x5634", got, err)
	}
	if got, err := other.wordAt(testStatic - 1); got != 0x1234 || err != nil {
		t.Errorf("other machine word = %#x, %v, want 0x1234", got, err)
	}
	m.resetDynamic()
	if got, err := m.wordAt(testStatic - 1); got != 0x1234 || err != nil {
		t.Errorf("reset word = %#x, %v, want 0x1234", got, err)
	}
}

func FuzzMemoryWord(f *testing.F) {
	image := loadTestImage(f)
	for _, addr := range []int{-1, 0, testStatic - 2, testStatic - 1, testStatic, testLength - 2, testLength - 1, math.MaxInt} {
		f.Add(addr, uint16(0xface))
	}
	f.Fuzz(func(t *testing.T, addr int, value uint16) {
		m := newMemory(image)
		before, readErr := m.wordAt(addr)
		writeErr := m.setWord(addr, value)
		switch {
		case addr < 0 || addr > testLength-2:
			if !errors.Is(readErr, errMemoryBounds) || !errors.Is(writeErr, errMemoryBounds) {
				t.Fatalf("out-of-range word at %d: read %v, write %v", addr, readErr, writeErr)
			}
		case addr > testStatic-2:
			after, err := m.wordAt(addr)
			if readErr != nil || !errors.Is(writeErr, errReadOnly) || err != nil || after != before {
				t.Fatalf("read-only word at %#x: before %#x (%v), after %#x (%v), write %v",
					addr, before, readErr, after, err, writeErr)
			}
		default:
			after, err := m.wordAt(addr)
			if readErr != nil || writeErr != nil || err != nil || after != value {
				t.Fatalf("writable word at %#x: got %#x (%v), want %#x, first read %v, write %v",
					addr, after, err, value, readErr, writeErr)
			}
		}
	})
}
