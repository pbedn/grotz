package desktop

import (
	"image"
	"image/color"
	"testing"
)

func TestPictureFrameClipsToGameWindow(t *testing.T) {
	v := screen{version: 6, width: 4, height: 4, cellW: 1, cellH: 1, artChanged: true}
	v.panels[1].rect = image.Rect(1, 1, 3, 3)
	pixels := image.NewRGBA(image.Rect(0, 0, 4, 4))
	v.pictures = []placedPicture{{window: 1, at: image.Pt(0, 0), clip: pixels.Bounds(), pixels: pixels}}
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			pixels.Set(x, y, color.White)
		}
	}
	art := v.frame().art
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			visible := art.NRGBAAt(x, y).A != 0
			if visible != image.Pt(x, y).In(v.panels[1].rect) {
				t.Fatalf("pixel at %d,%d unexpectedly had visible=%v", x, y, visible)
			}
		}
	}
}

func TestPositionedTextRespectsMarginsAndScrolls(t *testing.T) {
	text := positionedText{
		cursor: image.Pt(3, 0), left: 3, right: 3, wrap: true, roll: true,
	}
	var cells []screenCell
	for _, r := range "abcde\nf" {
		cells = append(cells, screenCell{text: r})
	}
	if err := text.write(cells, image.Pt(10, 6), image.Pt(2, 2), func(amount int) error {
		text.scroll(amount, 6, 2)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	want := map[image.Point]rune{
		image.Pt(3, 0): 'c',
		image.Pt(5, 0): 'd',
		image.Pt(3, 2): 'e',
		image.Pt(3, 4): 'f',
	}
	if len(text.cells) != len(want) {
		t.Fatalf("expected only the scrolled lines, got %v", text.cells)
	}
	for at, run := range want {
		if got := text.cells[at].text; got != run {
			t.Errorf("position %v contains %q, want %q", at, got, run)
		}
	}
}

func TestCommandPromptClipsToVisibleTextArea(t *testing.T) {
	v := screen{width: 80, height: 40, cellW: 4, cellH: 8}
	p := &v.panels[0]
	p.rect = image.Rect(12, 16, 100, 64)
	p.placed = positionedText{cursor: image.Pt(2, 36), left: 8, right: 12}
	if got, want := v.commandPrompt(), image.Rect(20, 32, 80, 40); got != want {
		t.Errorf("prompt = %v, want %v", got, want)
	}
	p.placed.right = 87
	if got := v.commandPrompt(); !got.Empty() {
		t.Errorf("expected a fallback when no room remains, got %v", got)
	}
}

func TestPositionedScrollMovesPictureWithoutMovingOtherWindows(t *testing.T) {
	v := screen{version: 6, width: 4, height: 6, cellW: 1, cellH: 1, artChanged: true}
	v.panels[0].rect = image.Rect(1, 2, 4, 6)
	v.panels[1].rect = image.Rect(0, 0, 1, 6)
	pixels := image.NewRGBA(image.Rect(0, 0, 1, 2))
	pixels.Set(0, 0, color.White)
	pixels.Set(0, 1, color.RGBA{R: 255, A: 255})
	v.pictures = []placedPicture{
		{window: 0, at: image.Pt(1, 2), clip: image.Rect(1, 2, 2, 4), pixels: pixels},
		{window: 1, at: image.Pt(0, 4), clip: image.Rect(0, 4, 1, 6), pixels: pixels},
	}
	v.panels[0].placed.cells = map[image.Point]screenCell{image.Pt(1, 1): {text: 'x'}}
	v.scrollPositioned(0, 1)
	art := v.frame().art
	if art.NRGBAAt(1, 2).R != 255 || art.NRGBAAt(1, 2).G != 0 ||
		art.NRGBAAt(1, 3).A != 0 || art.NRGBAAt(0, 4).G != 255 ||
		v.panels[0].placed.cells[image.Pt(1, 0)].text != 'x' {
		t.Fatal("scroll should move and clip the art and text in the target window only")
	}
	v.scrollPositioned(0, -1)
	art = v.frame().art
	if art.NRGBAAt(1, 2).A != 0 || art.NRGBAAt(1, 3).R != 255 {
		t.Fatal("clipped picture pixels must stay erased after scrolling back")
	}
}
