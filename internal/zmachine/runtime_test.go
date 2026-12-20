package zmachine

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"grotz/internal/story"
)

func TestRandomReseeding(t *testing.T) {
	program := []byte{0xe7, 0x3f, 0x80, 0, 0, 0xe7, 0x7f, 97, 0, 0xe7, 0x7f, 97, 0, 0xe7, 0x7f, 1, 0, 0xba}
	var want []uint16
	for run := 0; run < 2; run++ {
		m := machineWithCode(t, testPC, program)
		if err := m.Run(5); err != nil {
			t.Fatal(err)
		}
		if len(m.stack) != 4 || m.stack[0] != 0 || m.stack[1] < 1 || m.stack[1] > 97 ||
			m.stack[2] < 1 || m.stack[2] > 97 || m.stack[3] != 1 {
			t.Fatalf("unexpected random results %v", m.stack)
		}
		if run == 0 {
			want = slices.Clone(m.stack)
		} else if !slices.Equal(m.stack, want) {
			t.Fatalf("reseeded = %v, want %v", m.stack, want)
		}
	}
}

func TestVerifyUsesOriginalImage(t *testing.T) {
	for _, tc := range []struct {
		name      string
		missing   bool
		corrupted bool
		wantPC    int
	}{
		{"checksum matches", false, false, testPC + 3},
		{"checksum mismatch", false, true, testPC + 2},
		{"checksum unavailable", true, false, testPC + 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := testStoryBytes()
			copy(data[testPC:], []byte{0xbd, 0xc3, 0xb4, 0xba})
			var sum uint16
			for _, b := range data[0x40:] {
				sum += uint16(b)
			}
			binary.BigEndian.PutUint16(data[0x1c:], sum)
			if tc.missing {
				binary.BigEndian.PutUint16(data[0x1a:], 0)
			}
			if tc.corrupted {
				data[0x42]++
			}
			img, err := story.Load(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			m := New(img)
			if err := m.mem.setByte(0x42, 17); err != nil {
				t.Fatal(err)
			}
			if _, err := m.Step(); err != nil || m.pc != tc.wantPC {
				t.Fatalf("PC %#x, want %#x (%v)", m.pc, tc.wantPC, err)
			}
		})
	}
}

func TestRestartFromRoutine(t *testing.T) {
	main := []byte{
		0xe8, 0x7f, 99,
		0xe2, 0x57, 0x11, 0, 3,
		0x0d, 0x10, 5,
		0xe0, 0x3f, 0x02, 0x80, 0x10,
	}
	m := machineWithCode(t, testPC, routineProgram(main, []byte{1, 0, 5, 0xb7}))
	m.SetHost(&streamTestHost{})
	if err := m.Run(5); !errors.Is(err, ErrInstructionLimit) {
		t.Fatalf("restart should return to a running state: %v", err)
	}
	if m.pc != testPC || len(m.frames) != 1 || len(m.stack) != 0 {
		t.Fatalf("after restart: PC %#x, frames %d, stack %v", m.pc, len(m.frames), m.stack)
	}
	if got, _ := m.mem.wordAt(m.globals); got != 0 {
		t.Errorf("global after restart = %d, want 0", got)
	}
	if got, _ := m.mem.byteAt(flags2LowByte); got != 3 {
		t.Errorf("Flags 2 after restart = %#x, want 3", got)
	}
}
