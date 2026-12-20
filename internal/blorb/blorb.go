// Package blorb reads executable and picture resources from IFF Blorb files.
package blorb

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
)

const maxFileSize = 64 << 20

type chunk struct {
	kind string
	data []byte
}

// Archive holds resources indexed by the numbers used by the story.
type Archive struct {
	Executable   []byte
	StoryTitle   string
	Release      uint16
	Frontispiece uint16
	Width        int
	Height       int
	pictures     map[uint16]Picture
	adaptive     map[uint16]bool
}

// Picture describes a PNG, JPEG or the dimensions of a placeholder.
type Picture struct {
	Width, Height int
	data          []byte
}

// Image decodes a picture. A placeholder has dimensions but no pixels.
func (p Picture) Image() (image.Image, error) {
	if len(p.data) == 0 {
		return nil, nil
	}
	img, _, err := image.Decode(bytes.NewReader(p.data))
	return img, err
}

func (a *Archive) Picture(number uint16) (Picture, bool) {
	p, ok := a.pictures[number]
	return p, ok
}

func (a *Archive) PictureCount() int { return len(a.pictures) }

// OnlyPicture returns the sole picture when the archive has exactly one.
func (a *Archive) OnlyPicture() (Picture, bool) {
	if len(a.pictures) == 1 {
		for _, picture := range a.pictures {
			return picture, true
		}
	}
	return Picture{}, false
}

// Load validates the container and resource offsets before exposing its data.
func Load(r io.Reader) (*Archive, error) {
	return load(r, true)
}

// LoadWithoutPictures reads executable and story metadata without loading pictures.
func LoadWithoutPictures(r io.Reader) (*Archive, error) { return load(r, false) }

func load(r io.Reader, withPictures bool) (*Archive, error) {
	file, err := io.ReadAll(io.LimitReader(r, maxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(file) > maxFileSize || len(file) < 12 || string(file[:4]) != "FORM" ||
		uint64(binary.BigEndian.Uint32(file[4:8])) != uint64(len(file)-8) || string(file[8:12]) != "IFRS" {
		return nil, fmt.Errorf("invalid Blorb FORM")
	}

	a := &Archive{pictures: make(map[uint16]Picture)}
	var legacyTitle string
	chunks := make(map[uint32]chunk)
	for offset := 12; offset < len(file); {
		if len(file)-offset < 8 {
			return nil, fmt.Errorf("truncated Blorb chunk header")
		}
		n := uint64(binary.BigEndian.Uint32(file[offset+4:]))
		padded := n + n%2
		if padded > uint64(len(file)-offset-8) {
			return nil, fmt.Errorf("truncated Blorb chunk %q", file[offset:offset+4])
		}
		c := chunk{string(file[offset : offset+4]), file[offset+8 : offset+8+int(n)]}
		chunks[uint32(offset)] = c
		switch c.kind {
		case "IFmd":
			a.StoryTitle = metadataTitle(c.data)
		case "SNam":
			legacyTitle = storyName(c.data)
		case "APal":
			if withPictures && len(c.data)%4 == 0 {
				a.adaptive = make(map[uint16]bool)
				for entries := c.data; len(entries) != 0; entries = entries[4:] {
					if number := binary.BigEndian.Uint32(entries); number <= 65535 {
						a.adaptive[uint16(number)] = true
					}
				}
			}
		case "Fspc":
			if len(c.data) == 4 {
				number := binary.BigEndian.Uint32(c.data)
				if number <= 65535 {
					a.Frontispiece = uint16(number)
				}
			}
		case "RelN":
			if len(c.data) == 2 {
				a.Release = binary.BigEndian.Uint16(c.data)
			}
		case "Reso":
			if len(c.data) >= 24 {
				width, height := binary.BigEndian.Uint32(c.data), binary.BigEndian.Uint32(c.data[4:])
				if width <= 65535 && height <= 65535 {
					a.Width, a.Height = int(width), int(height)
				}
			}
		}
		offset += 8 + int(padded)
	}

	if a.StoryTitle == "" {
		a.StoryTitle = legacyTitle
	}
	index := chunks[12]
	if index.kind != "RIdx" || len(index.data) < 4 ||
		uint64(binary.BigEndian.Uint32(index.data))*12 != uint64(len(index.data)-4) {
		return nil, fmt.Errorf("invalid Blorb resource index")
	}
	for entry := index.data[4:]; len(entry) != 0; entry = entry[12:] {
		usage := string(entry[:4])
		number := binary.BigEndian.Uint32(entry[4:8])
		if !withPictures && (usage != "Exec" || number != 0) {
			continue
		}
		c, ok := chunks[binary.BigEndian.Uint32(entry[8:12])]
		if !ok {
			return nil, fmt.Errorf("Blorb resource %q %d starts outside a chunk", usage, number)
		}
		switch {
		case usage == "Exec" && number == 0 && c.kind == "ZCOD":
			a.Executable = c.data
		case usage == "Pict" && number <= 65535:
			p, err := picture(c)
			if err != nil {
				return nil, fmt.Errorf("picture %d: %w", number, err)
			}
			a.pictures[uint16(number)] = p
		}
	}
	return a, nil
}

func picture(c chunk) (Picture, error) {
	switch c.kind {
	case "Rect":
		if len(c.data) == 8 {
			w, h := binary.BigEndian.Uint32(c.data), binary.BigEndian.Uint32(c.data[4:])
			if w <= 65535 && h <= 65535 {
				return Picture{Width: int(w), Height: int(h)}, nil
			}
		}
	case "PNG ", "JPEG":
		config, _, err := image.DecodeConfig(bytes.NewReader(c.data))
		if err != nil {
			return Picture{}, err
		}
		if config.Width > 0 && config.Height > 0 && int64(config.Width)*int64(config.Height) <= 16<<20 &&
			config.Width <= 65535 && config.Height <= 65535 {
			return Picture{Width: config.Width, Height: config.Height, data: c.data}, nil
		}
	}
	return Picture{}, fmt.Errorf("invalid or unsupported picture chunk %q", c.kind)
}
