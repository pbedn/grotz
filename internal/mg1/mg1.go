// Package mg1 reads Infocom MCGA graphics files.
package mg1

import (
	"bytes"
	"compress/lzw"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
)

// Picture decodes one numbered image. The MCGA directory uses little-endian
// words and big-endian three-byte offsets. Pixel data is 8-bit LSB-first LZW.
func Picture(r io.Reader, number uint16) (image.Image, error) {
	const maxFileSize = 32 << 20
	data, err := io.ReadAll(io.LimitReader(r, maxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) < 16 || len(data) > maxFileSize || data[8] != 14 {
		return nil, fmt.Errorf("invalid MCGA picture directory")
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	end := 16 + count*14
	if end > len(data) {
		return nil, io.ErrUnexpectedEOF
	}
	for offset := 16; offset < end; offset += 14 {
		entry := data[offset : offset+14]
		if binary.LittleEndian.Uint16(entry) == number {
			return decodePicture(data, entry, end)
		}
	}
	return nil, fmt.Errorf("MCGA picture %d not found", number)
}

func decodePicture(data, entry []byte, directoryEnd int) (image.Image, error) {
	word := binary.LittleEndian.Uint16
	width, height := int(word(entry[2:4])), int(word(entry[4:6]))
	flags := word(entry[6:8])
	pixelsAt, paletteAt := offset24(entry[8:11]), offset24(entry[11:14])
	if width == 0 || height == 0 || int64(width)*int64(height) > 16<<20 ||
		pixelsAt < directoryEnd || pixelsAt >= len(data) ||
		paletteAt < directoryEnd || paletteAt >= len(data) {
		return nil, fmt.Errorf("invalid MCGA picture dimensions or offsets")
	}
	colorCount := min(int(data[paletteAt]), 14)
	start := paletteAt + 1
	if start+colorCount*3 > len(data) {
		return nil, io.ErrUnexpectedEOF
	}
	palette := color.Palette{color.Black, color.NRGBA{B: 170, A: 255}}
	for i := 0; i < colorCount; i++ {
		rgb := data[start+i*3 : start+i*3+3]
		palette = append(palette, color.NRGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 255})
	}
	if flags&1 != 0 {
		transparent := int(flags >> 12)
		if transparent >= len(palette) {
			return nil, fmt.Errorf("MCGA transparency index outside palette")
		}
		palette[transparent] = color.Transparent
	}
	decoder := lzw.NewReader(bytes.NewReader(data[pixelsAt:]), lzw.LSB, 8)
	defer decoder.Close()
	pixels, err := io.ReadAll(io.LimitReader(decoder, int64(width)*int64(height)+1))
	if err != nil {
		return nil, fmt.Errorf("decode MCGA pixels: %w", err)
	}
	if len(pixels) != width*height {
		return nil, fmt.Errorf("MCGA pixel count does not match dimensions")
	}
	for _, pixel := range pixels {
		if int(pixel) >= len(palette) {
			return nil, fmt.Errorf("MCGA pixel index outside palette")
		}
	}
	return &image.Paletted{Pix: pixels, Stride: width, Rect: image.Rect(0, 0, width, height), Palette: palette}, nil
}

func offset24(b []byte) int {
	return int(b[0])<<16 | int(b[1])<<8 | int(b[2])
}
