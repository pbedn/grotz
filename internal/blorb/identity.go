package blorb

import (
	"encoding/binary"
	"fmt"
	"io"
)

// StoryID is the Z-code identity stored in a Blorb IFhd chunk.
type StoryID struct {
	Release  uint16
	Serial   [6]byte
	Checksum uint16
}

// ReadStoryID scans a Blorb's headers without reading its resource payloads.
// It returns nil when the archive has no IFhd chunk.
func ReadStoryID(r io.ReaderAt, size int64) (*StoryID, error) {
	var form [12]byte
	if size < int64(len(form)) || size > maxFileSize {
		return nil, fmt.Errorf("invalid Blorb size")
	}
	if _, err := r.ReadAt(form[:], 0); err != nil {
		return nil, err
	}
	if string(form[:4]) != "FORM" || string(form[8:]) != "IFRS" ||
		int64(binary.BigEndian.Uint32(form[4:8])) != size-8 {
		return nil, fmt.Errorf("invalid Blorb FORM")
	}

	var chunk [8]byte
	for offset := int64(len(form)); offset < size; {
		if _, err := r.ReadAt(chunk[:], offset); err != nil {
			return nil, err
		}
		length := int64(binary.BigEndian.Uint32(chunk[4:]))
		payload := offset + int64(len(chunk))
		next := payload + length + length%2
		if next > size {
			return nil, io.ErrUnexpectedEOF
		}
		if string(chunk[:4]) == "IFhd" {
			if length < 13 {
				return nil, fmt.Errorf("truncated Blorb IFhd")
			}
			var id [10]byte
			if _, err := r.ReadAt(id[:], payload); err != nil {
				return nil, err
			}
			return &StoryID{
				Release:  binary.BigEndian.Uint16(id[:2]),
				Serial:   [6]byte(id[2:8]),
				Checksum: binary.BigEndian.Uint16(id[8:]),
			}, nil
		}
		offset = next
	}
	return nil, nil
}
