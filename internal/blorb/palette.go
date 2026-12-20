package blorb

import (
	"image"
	"image/color"
	"slices"
)

// Palette holds the current adaptive Blorb colors for one display session.
type Palette struct {
	colors [16]color.Color
}

// ApplyPalette resolves the colors for a draw without changing the decoded
// picture, so it can be cached or drawn later with a different palette.
func (a *Archive) ApplyPalette(state *Palette, number uint16, pixels image.Image) image.Image {
	indexed, ok := pixels.(*image.Paletted)
	if len(a.adaptive) == 0 || !ok {
		return pixels
	}
	end := min(len(indexed.Palette), len(state.colors))
	if !a.adaptive[number] {
		for i := 2; i < end; i++ {
			state.colors[i] = indexed.Palette[i]
		}
		return pixels
	}

	resolved := *indexed
	resolved.Palette = slices.Clone(indexed.Palette)
	for i := 2; i < end; i++ {
		if c := state.colors[i]; c != nil {
			resolved.Palette[i] = c
		}
	}
	return &resolved
}
