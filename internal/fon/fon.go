// Package fon reads raster fonts from Windows NE font resources.
package fon

import (
	"encoding/binary"
	"fmt"
	"image"
	"io"
)

type Font struct {
	Width, Height int
	glyphs        [256]*image.Alpha
}

// Load reads the raster sizes in an NE resource file and selects the size
// closest to the requested pixel height.
func Load(r io.Reader, height int) (*Font, error) {
	const maxFileSize = 4 << 20
	data, err := io.ReadAll(io.LimitReader(r, maxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) < 64 || len(data) > maxFileSize || string(data[:2]) != "MZ" {
		return nil, fmt.Errorf("invalid Windows FON file")
	}
	word := binary.LittleEndian.Uint16
	ne := int(binary.LittleEndian.Uint32(data[0x3c:]))
	if ne < 0 || ne > len(data)-0x28 || string(data[ne:ne+2]) != "NE" {
		return nil, fmt.Errorf("missing NE font header")
	}
	table := ne + int(word(data[ne+0x24:]))
	end := ne + int(word(data[ne+0x26:]))
	if table > len(data)-2 || end < table+2 || end > len(data) {
		return nil, fmt.Errorf("invalid NE resource table")
	}
	shift := word(data[table:])
	if shift > 16 {
		return nil, fmt.Errorf("invalid NE resource alignment")
	}
	var best *Font
	for pos := table + 2; pos+2 <= end; {
		kind := word(data[pos:])
		if kind == 0 {
			break
		}
		if pos+8 > end {
			return nil, io.ErrUnexpectedEOF
		}
		count := int(word(data[pos+2:]))
		pos += 8
		if count > (end-pos)/12 {
			return nil, io.ErrUnexpectedEOF
		}
		for i := 0; i < count; i++ {
			entry := data[pos : pos+12]
			pos += 12
			if kind != 0x8008 {
				continue
			}
			offset := int64(word(entry)) << shift
			length := int64(word(entry[2:])) << shift
			if offset+length > int64(len(data)) {
				return nil, io.ErrUnexpectedEOF
			}
			font, err := loadRaster(data[offset : offset+length])
			if err != nil {
				return nil, err
			}
			if best == nil || distance(font.Height, height) < distance(best.Height, height) {
				best = font
			}
		}
	}
	if best == nil {
		return nil, fmt.Errorf("no raster font in FON file")
	}
	return best, nil
}

func loadRaster(data []byte) (*Font, error) {
	const smallHeader, largeHeader = 118, 148
	if len(data) < smallHeader || binary.LittleEndian.Uint16(data[66:])&1 != 0 {
		return nil, fmt.Errorf("invalid or vector FNT resource")
	}
	word := binary.LittleEndian.Uint16
	dword := binary.LittleEndian.Uint32
	header, entrySize := smallHeader, 4
	switch word(data) {
	case 0x200:
	case 0x300:
		header, entrySize = largeHeader, 6
	default:
		return nil, fmt.Errorf("unsupported raster FNT version")
	}
	size := int(dword(data[2:]))
	if size < header || size > len(data) {
		return nil, fmt.Errorf("invalid FNT resource size")
	}
	data = data[:size]
	first, last, height := int(data[95]), int(data[96]), int(word(data[88:]))
	tableEnd := header + (last-first+2)*entrySize
	if last < first || height < 1 || height > 128 || tableEnd > len(data) {
		return nil, fmt.Errorf("invalid FNT glyph table")
	}

	font := &Font{Height: height}
	for code := first; code <= last; code++ {
		entry := data[header+(code-first)*entrySize:]
		width := int(word(entry))
		offset := int(word(entry[2:]))
		if entrySize == 6 {
			offset = int(dword(entry[2:]))
		}
		columns := (width + 7) / 8
		if width > 128 || offset < tableEnd || offset > len(data)-columns*height {
			return nil, fmt.Errorf("invalid FNT bitmap for code %d", code)
		}
		mask := image.NewAlpha(image.Rect(0, 0, width, height))
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				if data[offset+x/8*height+y]&(0x80>>(x%8)) != 0 {
					mask.Pix[y*mask.Stride+x] = 255
				}
			}
		}
		font.glyphs[code] = mask
		font.Width = max(font.Width, width)
	}
	if font.Width == 0 {
		return nil, fmt.Errorf("empty raster FNT font")
	}
	return font, nil
}

func distance(a, b int) int {
	return max(a-b, b-a)
}

func (f *Font) Glyph(code byte) *image.Alpha { return f.glyphs[code] }
