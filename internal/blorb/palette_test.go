package blorb

import (
	"image"
	"image/color"
	"testing"
)

func TestAdaptivePaletteTracksEachDraw(t *testing.T) {
	red := color.NRGBA{R: 255, A: 255}
	green := color.NRGBA{G: 255, A: 255}
	blue := color.NRGBA{B: 255, A: 255}
	transparent, black, white := color.Transparent, color.Black, color.White
	indexed := func(palette color.Palette) *image.Paletted {
		return image.NewPaletted(image.Rect(0, 0, 3, 1), palette)
	}
	first := indexed(color.Palette{black, white, red, blue})
	second := indexed(color.Palette{black, white, green})
	adaptive := indexed(color.Palette{transparent, white, black, black})
	adaptive.Pix = []byte{2, 3, 0}
	archive := Archive{adaptive: map[uint16]bool{7: true}}
	var palette Palette

	archive.ApplyPalette(&palette, 1, first)
	redDraw := archive.ApplyPalette(&palette, 7, adaptive)
	archive.ApplyPalette(&palette, 2, second)
	greenDraw := archive.ApplyPalette(&palette, 7, adaptive)

	for _, check := range []struct {
		img  image.Image
		want []color.Color
	}{
		{redDraw, []color.Color{red, blue, transparent}},
		{greenDraw, []color.Color{green, blue, transparent}},
		{adaptive, []color.Color{black, black, transparent}},
	} {
		for x, want := range check.want {
			if got := check.img.At(x, 0); got != want {
				t.Errorf("pixel %d = %v, want %v", x, got, want)
			}
		}
	}
}
