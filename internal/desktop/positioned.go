package desktop

import (
	"cmp"
	"image"
	"slices"
	"strings"

	"grotz/internal/zmachine"
)

type positionedText struct {
	cursor              image.Point
	left, right         int
	wrap, roll, noPause bool
	linesSinceInput     int
	cells               map[image.Point]screenCell
}

func (s *session) LayoutWindowText(window int, layout zmachine.WindowTextLayout) {
	if !s.screen.positioned() {
		return
	}
	p := &s.screen.panels[window].placed
	p.cursor = image.Pt(layout.Column-1, layout.Row-1)
	p.left, p.right = layout.LeftMargin, layout.RightMargin
	p.wrap, p.roll = layout.Wrap, layout.Scroll
	p.noPause = layout.SuppressPaging
}

func (s *session) PositionedTextCursor() (row, column int, positioned bool) {
	p := s.screen.panels[s.screen.window].placed.cursor
	return p.Y + 1, p.X + 1, s.screen.positioned()
}

func (v *screen) commandPrompt() image.Rectangle {
	p := &v.panels[v.window]
	text := p.rect
	text.Min.X += p.placed.left
	text.Max.X -= p.placed.right
	text = text.Intersect(image.Rect(0, 0, v.width, v.height))
	if text.Dx() < v.cellW || text.Dy() < v.cellH {
		return image.Rectangle{}
	}
	at := p.rect.Min.Add(p.placed.cursor)
	at.X = min(max(at.X, text.Min.X), text.Max.X-v.cellW)
	at.Y = min(max(at.Y, text.Min.Y), text.Max.Y-v.cellH)
	return image.Rect(at.X, at.Y, text.Max.X, at.Y+v.cellH)
}

func (s *session) EchoPositionedCommand(line string) (bool, error) {
	if !s.screen.positioned() {
		return false, nil
	}
	return true, s.writePanel(line + "\n")
}

func (p *positionedText) eraseLine() {
	for at := range p.cells {
		if at.Y == p.cursor.Y && at.X >= p.cursor.X {
			delete(p.cells, at)
		}
	}
}

func (p *positionedText) scroll(amount, height, cellHeight int) {
	if amount == 0 || len(p.cells) == 0 {
		return
	}
	moved := make(map[image.Point]screenCell, len(p.cells))
	for at, ch := range p.cells {
		at.Y -= amount
		if at.Y >= 0 && at.Y+cellHeight <= height {
			moved[at] = ch
		}
	}
	p.cells = moved
}

func (p *positionedText) nextLine(height, cellHeight int, scroll func(int) error) error {
	p.linesSinceInput++
	next := p.cursor.Y + cellHeight
	if next+cellHeight > height {
		if p.roll {
			// Scroll by one font row, retaining any pixel offset chosen by the story.
			if err := scroll(cellHeight); err != nil {
				return err
			}
			next = p.cursor.Y
		} else {
			next = 0
		}
	}
	p.cursor = image.Pt(p.left, next)
	return nil
}

func (p *positionedText) write(cells []screenCell, size, cell image.Point, scroll func(int) error) error {
	if size.Y < cell.Y || size.X <= p.left+p.right {
		return nil
	}
	right := size.X - p.right
	if p.cells == nil {
		p.cells = make(map[image.Point]screenCell)
	}
	for len(cells) != 0 {
		if cells[0].text == '\n' {
			if err := p.nextLine(size.Y, cell.Y, scroll); err != nil {
				return err
			}
			cells = cells[1:]
			continue
		}
		// Treat leading spaces and the following word as a unit when it can
		// fit on a line. Words wider than the margins still wrap by character.
		end := 0
		for end < len(cells) && cells[end].text == ' ' {
			end++
		}
		for end < len(cells) && cells[end].text != ' ' && cells[end].text != '\n' {
			end++
		}
		part := cells[:end]
		cells = cells[end:]
		if p.wrap && p.cursor.X > p.left && end*cell.X > right-p.cursor.X && end*cell.X <= right-p.left {
			if err := p.nextLine(size.Y, cell.Y, scroll); err != nil {
				return err
			}
			if part[0].text == ' ' {
				part = part[1:]
			}
		}
		for _, ch := range part {
			p.cursor.X = max(p.cursor.X, p.left)
			if p.cursor.X+cell.X > right {
				if !p.wrap || p.left+cell.X > right {
					continue
				}
				if err := p.nextLine(size.Y, cell.Y, scroll); err != nil {
					return err
				}
			}
			if p.cursor.Y >= 0 && p.cursor.Y+cell.Y <= size.Y {
				// A changed margin can shift the next write off the old grid.
				for dx := 1 - cell.X; dx < cell.X; dx++ {
					delete(p.cells, p.cursor.Add(image.Pt(dx, 0)))
				}
				p.cells[p.cursor] = ch
			}
			p.cursor.X += cell.X
		}
	}
	return nil
}

func (v *screen) positionedPanels(f *screenFrame) {
	for _, p := range v.panels {
		positions := make([]image.Point, 0, len(p.placed.cells))
		for at := range p.placed.cells {
			if at.In(image.Rectangle{Max: p.rect.Size()}) {
				positions = append(positions, at)
			}
		}
		slices.SortFunc(positions, func(a, b image.Point) int {
			if a.Y != b.Y {
				return cmp.Compare(a.Y, b.Y)
			}
			return cmp.Compare(a.X, b.X)
		})
		for i := 0; i < len(positions); {
			start := positions[i]
			at := start
			var text strings.Builder
			for i < len(positions) && positions[i] == at {
				cell := p.placed.cells[at]
				if cell.bitmap == nil {
					text.WriteRune(cell.text)
				} else {
					v.addV6Glyph(f, p.rect, cell.bitmap, p.rect.Min.Add(at))
					text.WriteByte(' ')
				}
				i++
				at.X += v.cellW
			}
			box := image.Rectangle{
				Min: p.rect.Min.Add(start),
				Max: p.rect.Min.Add(image.Pt(at.X, start.Y+v.cellH)),
			}
			f.panels = append(f.panels, panelFrame{box.Intersect(p.rect), text.String()})
		}
	}
}
