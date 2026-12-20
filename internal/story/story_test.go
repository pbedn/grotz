package story

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"
)

func syntheticStory(size int) []byte {
	data := make([]byte, size)
	data[0] = 3
	data[1] = 2
	copy(data[0x12:], "840726")
	binary.BigEndian.PutUint16(data[0x02:], 88)
	binary.BigEndian.PutUint16(data[0x04:], 0x400)
	binary.BigEndian.PutUint16(data[0x06:], 0x401)
	binary.BigEndian.PutUint16(data[0x08:], 0x380)
	binary.BigEndian.PutUint16(data[0x0a:], 0x180)
	binary.BigEndian.PutUint16(data[0x0c:], 0x201)
	binary.BigEndian.PutUint16(data[0x0e:], 0x400)
	binary.BigEndian.PutUint16(data[0x10:], 3)
	binary.BigEndian.PutUint16(data[0x18:], 0x40)
	binary.BigEndian.PutUint16(data[0x1a:], uint16(size/2))
	data[0x3f] = 0xfe
	return data
}

func TestLoadHeaderAndPadding(t *testing.T) {
	data := syntheticStory(0x600)
	r := bytes.NewReader(append(data, 0x11, 0x22))
	image, err := Load(r)
	if err != nil {
		t.Fatal(err)
	}
	want := Header{
		Version: 3, Flags1: 2, Release: 88, HighMemory: 0x400, InitialPC: 0x401,
		Dictionary: 0x380, Objects: 0x180, Globals: 0x201, StaticMemory: 0x400,
		Flags2: 3, Serial: [6]byte{'8', '4', '0', '7', '2', '6'},
		Abbreviations: 0x40, LengthWord: 0x300, Checksum: 0,
	}
	if got := image.Header(); got != want {
		t.Fatalf("header = %+v, want %+v", got, want)
	}
	if image.Len() != 0x600 || r.Len() != 2 || image.ChecksumStatus() != ChecksumMatch {
		t.Fatalf("size = %#x, unread padding = %d, checksum status = %v",
			image.Len(), r.Len(), image.ChecksumStatus())
	}
	var raw [1]byte
	if n, err := image.ReadAt(raw[:], 0x3f); n != 1 || err != nil || raw[0] != 0xfe {
		t.Fatalf("original reserved byte = %#x, n = %d, err = %v", raw[0], n, err)
	}
	if n, err := image.ReadAt(raw[:], int64(image.Len())); n != 0 || err != io.EOF {
		t.Fatalf("read at logical end = %d, %v", n, err)
	}
	var tail [2]byte
	if n, err := image.ReadAt(tail[:], int64(image.Len()-1)); n != 1 || err != io.EOF {
		t.Fatalf("partial read at logical end = %d, %v", n, err)
	}
	if n, err := image.ReadAt(raw[:], -1); n != 0 || err == nil {
		t.Fatalf("read at negative offset = %d, %v", n, err)
	}
}

func TestLoadChecksums(t *testing.T) {
	data := syntheticStory(0x600)
	// 258 * 255 = 0x100fe. The bytes before 0x40 are excluded.
	for i := 0x40; i < 0x40+258; i++ {
		data[i] = 0xff
	}
	for _, tc := range []struct {
		name       string
		lengthWord uint16
		checksum   uint16
		want       ChecksumStatus
	}{
		{"wrapped match", 0x300, 0xfe, ChecksumMatch},
		{"mismatch is diagnostic", 0x300, 0, ChecksumMismatch},
		{"early story", 0, 0xfe, ChecksumUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			binary.BigEndian.PutUint16(data[0x1a:], tc.lengthWord)
			binary.BigEndian.PutUint16(data[0x1c:], tc.checksum)
			image, err := Load(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if got := image.ChecksumStatus(); got != tc.want {
				t.Errorf("checksum status = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLoadRejectsInvalidLayout(t *testing.T) {
	for _, tc := range []struct {
		name   string
		offset int
		value  uint16
		want   string
	}{
		{"unsupported version", 0, 0x0200, "unsupported story version 2"},
		{"length below header", 0x1a, 31, "declared story length"},
		{"static overlaps header", 0x0e, 63, "static memory base"},
		{"static outside story", 0x0e, 0x600, "static memory base"},
		{"high overlaps dynamic", 0x04, 0x3ff, "high memory base"},
		{"high at logical end", 0x04, 0x600, "high memory base"},
		{"initial PC in header", 0x06, 0x3f, "initial PC"},
		{"initial PC outside story", 0x06, 0x600, "initial PC"},
		{"globals cross static base", 0x0c, 0x221, "globals table"},
		{"object defaults cross static base", 0x0a, 0x3c3, "object property defaults"},
		{"abbreviations extend past story", 0x18, 0x541, "abbreviations table"},
		{"dictionary outside story", 0x08, 0x600, "dictionary"},
		{"dictionary in header", 0x08, 0x01, "dictionary"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := syntheticStory(0x600)
			binary.BigEndian.PutUint16(data[tc.offset:], tc.value)
			image, err := Load(bytes.NewReader(data))
			if image != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load returned image=%t and %v, want %q error", image != nil, err, tc.want)
			}
		})
	}
}

func TestLoadSizeBoundaries(t *testing.T) {
	const ceiling = 128 * 1024
	data := syntheticStory(ceiling)
	binary.BigEndian.PutUint16(data[0x06:], 0x3ff)  // Startup code below the high-memory mark.
	binary.BigEndian.PutUint16(data[0x18:], 0xff40) // Ends exactly at the direct address limit.
	image, err := Load(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if image.Len() != ceiling || image.ChecksumStatus() != ChecksumUnavailable {
		t.Fatalf("size = %#x, checksum status = %v", image.Len(), image.ChecksumStatus())
	}
	if _, err := Load(bytes.NewReader(append(data, 0))); err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Fatalf("oversized early story: %v", err)
	}
	binary.BigEndian.PutUint16(data[0x1a:], 0xffff)
	image, err = Load(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if image.Len() != ceiling-2 || image.ChecksumStatus() != ChecksumMatch {
		t.Fatalf("maximum declared size = %#x, checksum status = %v", image.Len(), image.ChecksumStatus())
	}
	binary.BigEndian.PutUint16(data[0x18:], 0xff41)
	if _, err := Load(bytes.NewReader(data)); err == nil || !strings.Contains(err.Error(), "abbreviations table") {
		t.Fatalf("abbreviations beyond direct address range: %v", err)
	}
}

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

func TestLoadReadErrors(t *testing.T) {
	data := syntheticStory(0x600)
	boom := errors.New("read failure")
	for _, tc := range []struct {
		name string
		r    io.Reader
		want error
	}{
		{"short header", bytes.NewReader(data[:63]), io.ErrUnexpectedEOF},
		{"short body", bytes.NewReader(data[:len(data)-1]), io.ErrUnexpectedEOF},
		{"header I/O error", failingReader{boom}, boom},
		{"body I/O error", io.MultiReader(bytes.NewReader(data[:64]), failingReader{boom}), boom},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Load(tc.r); !errors.Is(err, tc.want) {
				t.Fatalf("Load error = %v, want %v", err, tc.want)
			}
		})
	}
}

func FuzzLoad(f *testing.F) {
	f.Add(syntheticStory(0x600))
	f.Add([]byte{3})
	f.Fuzz(func(t *testing.T, data []byte) {
		image, err := Load(bytes.NewReader(data))
		if err != nil {
			return
		}
		h := image.Header()
		if image.Len() > len(data) || image.Len() > 128*1024 ||
			h.Version != 3 || h.StaticMemory < 64 || h.StaticMemory > h.HighMemory ||
			h.HighMemory >= image.Len() || h.InitialPC < 64 || h.InitialPC >= image.Len() {
			t.Fatalf("invalid successful load: header %+v, length %d", h, image.Len())
		}
	})
}
