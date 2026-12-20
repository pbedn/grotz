package terminal

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"grotz/internal/blorb"
)

type panel struct {
	top, left, height, width int
	row, column              int
	lines                    [][]rune
}

type drawing struct {
	number       uint16
	window, y, x int
	pixels       image.Image
}

func (c *Modern) UseVersion(version byte, archive *blorb.Archive) {
	c.version = version
	c.v6 = version == 6
	if c.v6 {
		c.pictures = archive
		h, w, _, _ := c.PixelSize()
		c.panels[0] = panel{top: 1, left: 1, height: h, width: w, row: 1, column: 1}
	}
}

func (c *Modern) PixelSize() (rows, cols, fontHeight, fontWidth int) {
	rows, cols = c.ScreenSize()
	if c.pictures != nil && c.pictures.Height > 0 && c.pictures.Width > 0 {
		return c.pictures.Height, c.pictures.Width,
			max(1, (c.pictures.Height+rows-1)/rows), max(1, (c.pictures.Width+cols-1)/cols)
	}
	return rows * 8, cols * 8, 8, 8
}

func (c *Modern) PictureInfo(number uint16) (uint16, uint16, bool) {
	if c.pictures == nil {
		return 0, 0, false
	}
	if number == 0 {
		n := c.pictures.PictureCount()
		return uint16(min(65535, n)), c.pictures.Release, n != 0
	}
	p, ok := c.pictures.Picture(number)
	return uint16(p.Height), uint16(p.Width), ok
}

func (c *Modern) DisplayPicture(number uint16, row, column int, erase bool) error {
	if c.pictures == nil {
		return nil
	}
	index := slices.IndexFunc(c.drawings, func(entry drawing) bool {
		return entry.number == number && entry.window == c.window && entry.x == column && entry.y == row
	})
	if erase {
		if index >= 0 {
			c.drawings = slices.Delete(c.drawings, index, index+1)
		}
		return nil
	}
	p, ok := c.pictures.Picture(number)
	if !ok {
		return nil
	}
	if c.pictureCache == nil {
		c.pictureCache = make(map[uint16]image.Image)
	}
	pixels, cached := c.pictureCache[number]
	if !cached {
		var err error
		pixels, err = p.Image()
		if err != nil {
			return err
		}
		if len(c.pictureCache) >= 24 {
			clear(c.pictureCache)
		}
		c.pictureCache[number] = pixels
	}
	if pixels == nil {
		return nil
	}
	pixels = c.pictures.ApplyPalette(&c.palette, number, pixels)
	if index >= 0 {
		c.drawings = slices.Delete(c.drawings, index, index+1)
	}
	if len(c.drawings) >= 128 {
		c.drawings = c.drawings[1:]
	}
	c.drawings = append(c.drawings, drawing{number: number, window: c.window, y: row, x: column, pixels: pixels})
	return nil
}

func (c *Modern) PositionWindow(window, top, left, height, width int) error {
	p := &c.panels[window]
	p.top, p.left, p.height, p.width = top, left, height, width
	return nil
}

func (c *Modern) ScrollWindow(window, amount int) error {
	_, _, fontHeight, _ := c.PixelSize()
	p := &c.panels[window]
	lines := amount / fontHeight
	if lines >= 0 {
		p.lines = p.lines[min(lines, len(p.lines)):]
	} else {
		blank := make([][]rune, min(-lines, max(1, p.height/fontHeight)))
		p.lines = append(blank, p.lines...)
		p.lines = p.lines[:min(len(p.lines), max(1, p.height/fontHeight))]
	}
	return nil
}

func (c *Modern) writePanel(s string) {
	p := &c.panels[c.window]
	_, _, fontHeight, fontWidth := c.PixelSize()
	rows, cols := p.height/fontHeight, p.width/fontWidth
	row := max(0, p.row-1) / fontHeight
	col := max(0, p.column-1) / fontWidth
	for _, r := range s {
		if r == '\n' || col >= cols {
			row, col = row+1, 0
			if r == '\n' {
				continue
			}
		}
		if row >= rows || col >= cols {
			break
		}
		for row >= len(p.lines) {
			p.lines = append(p.lines, nil)
		}
		for col >= len(p.lines[row]) {
			p.lines[row] = append(p.lines[row], ' ')
		}
		p.lines[row][col] = r
		col++
	}
	p.row, p.column = row*fontHeight+1, col*fontWidth+1
}

func (c *Modern) drawGraphics(out *strings.Builder, rows, cols int) {
	if !c.v6 {
		return
	}
	_, _, fontHeight, fontWidth := c.PixelSize()
	for _, d := range c.drawings {
		bounds := d.pixels.Bounds()
		yCell, xCell := (d.y-1)/fontHeight+3, (d.x-1)/fontWidth+1
		height := (bounds.Dy() + fontHeight - 1) / fontHeight
		width := (bounds.Dx() + fontWidth - 1) / fontWidth
		for row := max(0, 3-yCell); row < min(height, rows-1-yCell); row++ {
			for col := max(0, 1-xCell); col < min(width, cols-xCell+1); col++ {
				x := min(bounds.Max.X-1, bounds.Min.X+col*fontWidth+fontWidth/2)
				y1 := min(bounds.Max.Y-1, bounds.Min.Y+row*fontHeight+fontHeight/4)
				y2 := min(bounds.Max.Y-1, bounds.Min.Y+row*fontHeight+3*fontHeight/4)
				r1, g1, b1, a1 := d.pixels.At(x, y1).RGBA()
				r2, g2, b2, a2 := d.pixels.At(x, y2).RGBA()
				if a1 == 0 && a2 == 0 {
					continue
				}
				fmt.Fprintf(out, "\x1b[%d;%dH\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀",
					yCell+row, xCell+col, r1>>8, g1>>8, b1>>8, r2>>8, g2>>8, b2>>8)
			}
		}
	}
	out.WriteString("\x1b[0m")
	for i, p := range c.panels {
		if i == 0 || p.width == 0 {
			continue
		}
		y, x := max(1, p.top-1)/fontHeight+3, max(1, p.left-1)/fontWidth+1
		if x > cols {
			continue
		}
		for row, text := range p.lines[:min(len(p.lines), p.height/fontHeight)] {
			if y+row >= rows-1 {
				break
			}
			fmt.Fprintf(out, "\x1b[%d;%dH%s", y+row, x, clip(string(text), cols-x+1))
		}
	}
}
