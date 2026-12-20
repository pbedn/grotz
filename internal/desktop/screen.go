package desktop

import (
	"image"
	"image/draw"
	"slices"
	"strings"

	"grotz/internal/blorb"
	"grotz/internal/fon"
)

const maxCanvasSize = 2048

type screen struct {
	version       byte
	archive       *blorb.Archive
	font          *fon.Font
	window        int
	width, height int
	cellW, cellH  int
	panels        [8]panel
	pictures      []placedPicture
	palette       blorb.Palette
	changed       bool
	artChanged    bool
}

type panel struct {
	rect     image.Rectangle
	row, col int
	lines    [][]screenCell
	placed   positionedText
}

type screenCell struct {
	text   rune
	bitmap *image.Alpha
}

type placedPicture struct {
	number uint16
	window int
	at     image.Point
	clip   image.Rectangle
	pixels image.Image
}

type screenFrame struct {
	width, height int
	cellW, cellH  int
	positioned    bool
	art           *image.NRGBA
	glyphs        *image.Alpha
	glyphWidth    int
	resetArt      bool
	panels        []panelFrame
}

type panelFrame struct {
	rect image.Rectangle
	text string
}

func makeScreen(version byte, archive *blorb.Archive) screen {
	v := screen{version: version, archive: archive, width: 640, height: 384, cellW: 8, cellH: 16}
	if version == 6 && archive != nil && archive.Width > 0 && archive.Height > 0 {
		v.width, v.height = min(archive.Width, maxCanvasSize), min(archive.Height, maxCanvasSize)
		v.cellW, v.cellH = max(1, v.width/80), max(1, v.height/24)
	}
	return v
}

func (v *screen) positioned() bool {
	return v.version == 6 && v.archive != nil && v.archive.PictureCount() != 0
}

func (s *session) ScreenSize() (int, int) {
	return s.screen.height / s.screen.cellH, s.screen.width / s.screen.cellW
}

func (s *session) PixelSize() (int, int, int, int) {
	v := &s.screen
	return v.height, v.width, v.cellH, v.cellW
}

func (s *session) SplitWindow(lines int) error {
	v := &s.screen
	if v.version != 6 {
		rows, cols := s.ScreenSize()
		p := &v.panels[1]
		p.rect = image.Rect(0, 0, cols, min(lines, rows))
		if v.version <= 3 {
			p.lines, p.row, p.col = nil, 0, 0
		}
		v.changed = true
	}
	return nil
}

func (s *session) PositionWindow(window, top, left, height, width int) error {
	p := &s.screen.panels[window]
	p.rect = image.Rect(left-1, top-1, left-1+width, top-1+height)
	s.screen.changed, s.screen.artChanged = true, true
	return nil
}

func (s *session) SetWindow(window int) error {
	s.screen.window = window
	if window == 1 && s.screen.version != 6 {
		s.screen.panels[window].row, s.screen.panels[window].col = 0, 0
	}
	return nil
}

func (v *screen) cellSize() (int, int) {
	if v.version == 6 {
		return v.cellW, v.cellH
	}
	return 1, 1
}

func (s *session) PlaceCursor(row, column int) error {
	w, h := s.screen.cellSize()
	p := &s.screen.panels[s.screen.window]
	p.row, p.col = (row-1)/h, (column-1)/w
	p.placed.cursor = image.Pt(column-1, row-1)
	return nil
}

func (s *session) EraseWindow(window int) error {
	v := &s.screen
	if window <= 0 && !v.positioned() {
		if err := s.flush(); err != nil {
			return err
		}
		if err := s.send(event{kind: clearStory}); err != nil {
			return err
		}
	}
	for i := range v.panels {
		if window < 0 || window == i {
			p := &v.panels[i]
			p.lines, p.row, p.col = nil, 0, 0
			p.placed.cells, p.placed.linesSinceInput = nil, 0
		}
	}
	v.pictures = slices.DeleteFunc(v.pictures, func(p placedPicture) bool {
		return window < 0 || window == p.window
	})
	v.changed, v.artChanged = true, true
	return nil
}

func (s *session) EraseLine() error {
	p := &s.screen.panels[s.screen.window]
	if s.screen.positioned() {
		p.placed.eraseLine()
		s.screen.changed = true
		return nil
	}
	if p.row < len(p.lines) {
		p.lines[p.row] = p.lines[p.row][:min(p.col, len(p.lines[p.row]))]
		s.screen.changed = true
	}
	return nil
}

func (s *session) ScrollWindow(window, amount int) error {
	p := &s.screen.panels[window]
	if s.screen.positioned() {
		s.screen.scrollPositioned(window, amount)
		return nil
	}
	lines := amount / s.screen.cellH
	if lines >= 0 {
		p.lines = p.lines[min(lines, len(p.lines)):]
	} else {
		limit := p.rect.Dy() / s.screen.cellH
		p.lines = append(make([][]screenCell, min(-lines, limit)), p.lines...)
		p.lines = p.lines[:min(len(p.lines), limit)]
	}
	s.screen.changed = true
	return nil
}

func (v *screen) scrollPositioned(window, amount int) {
	if amount == 0 {
		return
	}
	p := &v.panels[window]
	p.placed.scroll(amount, p.rect.Dy(), v.cellH)
	for i := range v.pictures {
		picture := &v.pictures[i]
		if picture.window == window {
			offset := image.Pt(0, -amount)
			picture.at = picture.at.Add(offset)
			picture.clip = picture.clip.Add(offset).Intersect(p.rect)
			v.artChanged = true
		}
	}
	v.pictures = slices.DeleteFunc(v.pictures, func(picture placedPicture) bool {
		return picture.window == window && picture.clip.Empty()
	})
	v.changed = true
}

func (s *session) writePanel(text string) error {
	cells := make([]screenCell, 0, len(text))
	for _, r := range text {
		cells = append(cells, screenCell{text: r})
	}
	return s.writeCells(cells)
}

func (s *session) writeCells(cells []screenCell) error {
	v := &s.screen
	p := &v.panels[v.window]
	if v.positioned() {
		v.changed = true
		return p.placed.write(cells, p.rect.Size(), image.Pt(v.cellW, v.cellH), func(amount int) error {
			if !p.placed.noPause && p.placed.linesSinceInput >= max(1, p.rect.Dy()/v.cellH-1) {
				v.changed = true
				if _, err := s.request(event{kind: moreRequest}, 0); err != nil {
					return err
				}
				p.placed.linesSinceInput = 0
			}
			v.scrollPositioned(v.window, amount)
			return nil
		})
	}
	w, h := v.cellSize()
	rows, cols := min(p.rect.Dy()/h, 256), min(p.rect.Dx()/w, 512)
	for _, cell := range cells {
		r := cell.text
		if r == '\n' || p.col >= cols {
			p.row++
			p.col = 0
			if r == '\n' {
				continue
			}
		}
		if p.row >= rows || p.col >= cols {
			break
		}
		for p.row >= len(p.lines) {
			p.lines = append(p.lines, nil)
		}
		for p.col >= len(p.lines[p.row]) {
			p.lines[p.row] = append(p.lines[p.row], screenCell{text: ' '})
		}
		p.lines[p.row][p.col] = cell
		p.col++
	}
	v.changed = true
	return nil
}

func (s *session) PictureInfo(number uint16) (uint16, uint16, bool) {
	archive := s.screen.archive
	if archive == nil {
		return 0, 0, false
	}
	if number == 0 {
		n := archive.PictureCount()
		return uint16(min(65535, n)), archive.Release, n != 0
	}
	p, ok := archive.Picture(number)
	return uint16(p.Height), uint16(p.Width), ok
}

func (s *session) DisplayPicture(number uint16, row, column int, erase bool) error {
	v := &s.screen
	if v.archive == nil {
		return nil
	}
	at := image.Pt(column-1, row-1)
	index := slices.IndexFunc(v.pictures, func(p placedPicture) bool {
		return p.number == number && p.window == v.window && p.at == at
	})
	if erase {
		if index >= 0 {
			v.pictures = slices.Delete(v.pictures, index, index+1)
			v.changed, v.artChanged = true, true
		}
		return nil
	}
	p, ok := v.archive.Picture(number)
	if !ok {
		return nil
	}
	pixels, err := p.Image()
	if err != nil || pixels == nil {
		return err
	}
	pixels = v.archive.ApplyPalette(&v.palette, number, pixels)
	if index >= 0 {
		v.pictures = slices.Delete(v.pictures, index, index+1)
	}
	if len(v.pictures) >= 128 {
		v.pictures = v.pictures[1:]
	}
	area := image.Rectangle{Min: at, Max: at.Add(pixels.Bounds().Size())}
	clip := area.Intersect(v.panels[v.window].rect)
	if !clip.Empty() {
		v.pictures = append(v.pictures, placedPicture{number, v.window, at, clip, pixels})
	}
	v.changed, v.artChanged = true, true
	return nil
}

func (v *screen) frame() *screenFrame {
	width, height, cellH := v.width, v.height, v.cellH
	if v.version != 6 {
		width, height, cellH = 0, v.panels[1].rect.Dy(), 1
	}
	f := &screenFrame{
		width: width, height: height, cellW: v.cellW, cellH: cellH,
		positioned: v.positioned(), resetArt: v.artChanged,
	}
	if v.artChanged && len(v.pictures) != 0 {
		f.art = image.NewNRGBA(image.Rect(0, 0, width, height))
		for _, p := range v.pictures {
			bounds := p.pixels.Bounds()
			clip := p.clip.Intersect(v.panels[p.window].rect).Intersect(f.art.Bounds())
			if !clip.Empty() {
				draw.Draw(f.art, clip, p.pixels, bounds.Min.Add(clip.Min.Sub(p.at)), draw.Over)
			}
		}
	}
	if f.positioned {
		v.positionedPanels(f)
	} else {
		v.fixedPanels(f, cellH)
	}
	v.changed, v.artChanged = false, false
	return f
}

func (v *screen) fixedPanels(f *screenFrame, cellH int) {
	for _, p := range v.panels[1:] {
		if p.rect.Empty() {
			continue
		}
		var text strings.Builder
		rows := min(len(p.lines), p.rect.Dy()/cellH)
		for i, row := range p.lines[:rows] {
			if i != 0 {
				text.WriteByte('\n')
			}
			for col, cell := range row {
				if cell.bitmap == nil {
					text.WriteRune(cell.text)
					continue
				}
				v.addPanelGlyph(f, p.rect, cell.bitmap, col, i, rows)
				text.WriteByte(' ')
			}
		}
		rect := p.rect
		if f.glyphs != nil && v.version != 6 {
			rect = f.glyphs.Bounds()
		}
		f.panels = append(f.panels, panelFrame{rect, text.String()})
	}
	if f.glyphs != nil && v.version != 6 {
		f.width, f.height, f.cellH = f.glyphs.Bounds().Dx(), f.glyphs.Bounds().Dy(), v.font.Height
	}
}

func (v *screen) addPanelGlyph(f *screenFrame, panel image.Rectangle, glyph *image.Alpha, col, row, rows int) {
	fontWidth, fontHeight := v.font.Width, v.font.Height
	if v.version != 6 {
		if f.glyphs == nil {
			f.glyphs = image.NewAlpha(image.Rect(0, 0, panel.Dx()*fontWidth, rows*fontHeight))
			f.glyphWidth = fontWidth
		}
		drawGlyph(f.glyphs, glyph, image.Pt(col*fontWidth, row*fontHeight))
		return
	}

	v.addV6Glyph(f, panel, glyph, panel.Min.Add(image.Pt(col*v.cellW, row*v.cellH)))
}

func (v *screen) addV6Glyph(f *screenFrame, panel image.Rectangle, glyph *image.Alpha, at image.Point) {
	fontWidth, fontHeight := v.font.Width, v.font.Height

	if f.glyphs == nil {
		f.glyphs = image.NewAlpha(image.Rect(0, 0, f.width, f.height))
		f.glyphWidth = v.cellW
	}
	cell := image.Rectangle{Min: at, Max: at.Add(image.Pt(v.cellW, v.cellH))}
	clip := cell.Intersect(panel).Intersect(f.glyphs.Bounds())
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		for x := clip.Min.X; x < clip.Max.X; x++ {
			srcX := (x-at.X)*fontWidth/v.cellW + glyph.Rect.Min.X
			srcY := (y-at.Y)*fontHeight/v.cellH + glyph.Rect.Min.Y
			if image.Pt(srcX, srcY).In(glyph.Rect) {
				f.glyphs.SetAlpha(x, y, glyph.AlphaAt(srcX, srcY))
			}
		}
	}
}

func drawGlyph(dst, glyph *image.Alpha, at image.Point) {
	draw.Draw(dst, glyph.Bounds().Add(at), glyph, glyph.Bounds().Min, draw.Src)
}
