// Package story loads and validates the original memory image of a story file.
package story

import (
	"encoding/binary"
	"fmt"
	"io"
)

const (
	headerSize         = 0x40
	maxVersion3Size    = 128 * 1024
	directAddressLimit = 1 << 16
)

// Header describes the original story header. Addresses are byte offsets.
// LengthWord stores the file length in version-specific units.
type Header struct {
	Version       byte
	Flags1        byte
	Release       uint16
	HighMemory    int
	InitialPC     int
	Dictionary    int
	Objects       int
	Globals       int
	StaticMemory  int
	Flags2        uint16
	Serial        [6]byte
	Abbreviations int
	LengthWord    uint16
	Checksum      uint16
	Alphabet      int
	Extension     int
	Terminators   int
	RoutineOffset int
	StringOffset  int
}

// PackedRoutine converts a packed routine address to bytes.
func (h Header) PackedRoutine(value uint16) int {
	if h.Version == 6 {
		return int(value)*4 + h.RoutineOffset
	}
	return int(value) * lengthScale(h.Version)
}

// PackedString converts a packed string address to bytes.
func (h Header) PackedString(value uint16) int {
	if h.Version == 6 {
		return int(value)*4 + h.StringOffset
	}
	return int(value) * lengthScale(h.Version)
}

// ChecksumStatus describes the comparison with the story's stored checksum.
type ChecksumStatus uint8

const (
	ChecksumUnavailable ChecksumStatus = iota
	ChecksumMatch
	ChecksumMismatch
)

// Image contains the validated header and immutable logical story bytes.
type Image struct {
	header   Header
	data     []byte
	checksum ChecksumStatus
}

// Load reads one raw story. A declared extent leaves trailing padding unread.
func Load(r io.Reader) (*Image, error) {
	var rawHeader [headerSize]byte
	if _, err := io.ReadFull(r, rawHeader[:]); err != nil {
		return nil, fmt.Errorf("read story header: %w", err)
	}

	switch rawHeader[0] {
	case 3, 4, 5, 6, 8:
	default:
		return nil, fmt.Errorf("unsupported story version %d", rawHeader[0])
	}
	header := parseHeader(rawHeader[:])

	data, err := readImage(r, rawHeader[:], header)
	if err != nil {
		return nil, err
	}
	if err := validateLayout(header, len(data)); err != nil {
		return nil, err
	}

	image := &Image{header: header, data: data}
	if header.LengthWord != 0 {
		var sum uint16
		for _, b := range data[headerSize:] {
			sum += uint16(b)
		}
		image.checksum = ChecksumMismatch
		if sum == header.Checksum {
			image.checksum = ChecksumMatch
		}
	}
	return image, nil
}

func parseHeader(raw []byte) Header {
	word := func(offset int) uint16 { return binary.BigEndian.Uint16(raw[offset:]) }
	h := Header{
		Version:       raw[0x00],
		Flags1:        raw[0x01],
		Release:       word(0x02),
		HighMemory:    int(word(0x04)),
		InitialPC:     int(word(0x06)),
		Dictionary:    int(word(0x08)),
		Objects:       int(word(0x0a)),
		Globals:       int(word(0x0c)),
		StaticMemory:  int(word(0x0e)),
		Flags2:        word(0x10),
		Serial:        [6]byte(raw[0x12:0x18]),
		Abbreviations: int(word(0x18)),
		LengthWord:    word(0x1a),
		Checksum:      word(0x1c),
	}
	if h.Version >= 5 {
		h.Alphabet = int(word(0x34))
		h.Extension = int(word(0x36))
		h.Terminators = int(word(0x2e))
	}
	if h.Version == 6 {
		h.RoutineOffset = 8 * int(word(0x28))
		h.StringOffset = 8 * int(word(0x2a))
		h.InitialPC = h.PackedRoutine(word(0x06))
	}
	return h
}

func lengthScale(version byte) int {
	switch version {
	case 3:
		return 2
	case 4, 5:
		return 4
	default:
		return 8
	}
}

func readImage(r io.Reader, rawHeader []byte, header Header) ([]byte, error) {
	if header.LengthWord == 0 {
		if header.Version != 3 {
			return nil, fmt.Errorf("missing Version %d story length", header.Version)
		}
		body, err := io.ReadAll(io.LimitReader(r, maxVersion3Size-headerSize+1))
		if err != nil {
			return nil, fmt.Errorf("read story body: %w", err)
		}
		if len(body) > maxVersion3Size-headerSize {
			return nil, fmt.Errorf("story exceeds the Version 3 size limit of %d bytes", maxVersion3Size)
		}
		return append(rawHeader, body...), nil
	}

	size := int(header.LengthWord) * lengthScale(header.Version)
	if size < headerSize {
		return nil, fmt.Errorf("declared story length %#x is smaller than the header", size)
	}
	data := make([]byte, size)
	copy(data, rawHeader)
	if _, err := io.ReadFull(r, data[headerSize:]); err != nil {
		return nil, fmt.Errorf("read story body (declared length %#x): %w", size, err)
	}
	return data, nil
}

func validateLayout(h Header, size int) error {
	if h.StaticMemory < headerSize || h.StaticMemory >= size {
		return fmt.Errorf("static memory base %#x is outside [%#x, %#x)", h.StaticMemory, headerSize, size)
	}
	if h.HighMemory < h.StaticMemory || h.HighMemory >= size {
		return fmt.Errorf("high memory base %#x is outside [%#x, %#x)", h.HighMemory, h.StaticMemory, size)
	}
	if h.InitialPC < headerSize || h.InitialPC >= size {
		return fmt.Errorf("initial PC %#x is outside the story body", h.InitialPC)
	}

	directEnd := min(size, directAddressLimit)
	defaults := 31
	if h.Version >= 4 {
		defaults = 63
	}
	for _, table := range []struct {
		name  string
		start int
		width int
		end   int
	}{
		{"globals table", h.Globals, 240 * 2, h.StaticMemory},
		{"object property defaults", h.Objects, defaults * 2, h.StaticMemory},
		{"abbreviations table", h.Abbreviations, 96 * 2, directEnd},
		{"dictionary", h.Dictionary, 1, directEnd},
	} {
		if table.start < headerSize || table.start+table.width > table.end {
			return fmt.Errorf("%s at %#x (%d bytes) is outside [%#x, %#x)",
				table.name, table.start, table.width, headerSize, table.end)
		}
	}
	return nil
}

// Header returns a copy of the parsed file header.
func (s *Image) Header() Header { return s.header }

// Len returns the logical size of the story in bytes.
func (s *Image) Len() int { return len(s.data) }

// ChecksumStatus returns the result of checking the original story bytes.
func (s *Image) ChecksumStatus() ChecksumStatus { return s.checksum }

// ReadAt copies original story bytes starting at a byte offset.
func (s *Image) ReadAt(p []byte, offset int64) (int, error) {
	if offset < 0 {
		return 0, fmt.Errorf("negative story offset %d", offset)
	}
	if offset >= int64(len(s.data)) {
		return 0, io.EOF
	}
	n := copy(p, s.data[offset:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}
