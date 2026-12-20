package zmachine

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type cursor struct {
	row, col int
}

func (m *Machine) resetCursors() {
	for i := range m.cursors {
		m.cursors[i] = cursor{1, 1}
	}
}

// ScreenSizeHost reports terminal dimensions in character cells.
type ScreenSizeHost interface {
	ScreenSize() (rows, columns int)
}

// PixelHost reports a Version 6 display and font dimensions in screen units.
type PixelHost interface {
	PixelSize() (rows, columns, fontHeight, fontWidth int)
}

// CursorHost applies cursor and erase operations in a screen implementation.
type CursorHost interface {
	PlaceCursor(row, column int) error
	EraseWindow(window int) error
	EraseLine() error
}

// KeyHost handles single-key input in Version 4 and later.
type KeyHost interface {
	ReadKey() (rune, error)
}

func (m *Machine) screenSize() (int, int) {
	if host, ok := m.host.(ScreenSizeHost); ok {
		rows, cols := host.ScreenSize()
		return max(1, rows), max(1, cols)
	}
	return 24, 80
}

func (m *Machine) v6Metrics() (rows, cols, fontHeight, fontWidth int) {
	if host, ok := m.host.(PixelHost); ok {
		return host.PixelSize()
	}
	rows, cols = m.screenSize()
	return rows * 8, cols * 8, 8, 8
}

func (m *Machine) advanceCursor(text string) {
	c := &m.cursors[m.window]
	rows, cols := m.screenSize()
	height, width, left := 1, 1, 1
	if m.mem.image.Header().Version == 6 {
		_, _, height, width = m.v6Metrics()
		window := m.windows[m.window].prop
		rows, cols, left = int(window[2]), int(window[3])-int(window[7]), int(window[6])+1
	}
	for _, r := range text {
		if r == '\n' || c.col > cols {
			c.row += height
			c.col = left
			if r == '\n' {
				continue
			}
		}
		c.col += width
	}
	if m.window == 0 && c.row > rows {
		c.row = max(1, rows-height+1)
	}
}

func (m *Machine) executeLaterScreen(inst instruction, values []uint16) error {
	switch inst.op {
	case opReadChar:
		var r rune
		if m.inInterrupt {
			return fmt.Errorf("single-key input inside an interrupt")
		}
		if len(values) == 3 && m.hasTimedInput(values[1], values[2]) {
			key, expired, err := m.readTimedKey(values[1], values[2])
			if err != nil {
				return err
			}
			if expired {
				return m.writeVariable(inst.store, 0, direct)
			}
			r = key
		} else if host, ok := m.host.(KeyHost); ok {
			key, err := host.ReadKey()
			if err != nil {
				return err
			}
			r = key
		} else if m.host != nil {
			line, err := m.readInput()
			if err != nil {
				return err
			}
			if line == "" {
				r = '\n'
			} else {
				r, _ = utf8.DecodeRuneInString(line)
			}
		} else {
			return fmt.Errorf("no single-key input host")
		}
		code := uint16(13)
		if r != '\r' && r != '\n' {
			if r >= 129 && r <= 154 {
				code = uint16(r)
			} else if b := m.encodeCharacters(string(r), 1, false); len(b) != 0 {
				code = uint16(b[0])
			}
		}
		return m.writeVariable(inst.store, code, direct)
	case opSetCursor:
		row, col := int(values[0]), 1
		if len(values) >= 2 {
			col = int(values[1])
		}
		window := m.window
		if m.mem.image.Header().Version == 6 {
			if int16(values[0]) < 0 {
				return nil
			}
			if len(values) == 3 {
				var err error
				window, err = m.v6WindowNumber(values[2])
				if err != nil {
					return err
				}
			}
			w := m.windows[window].prop
			row, col = max(1, row), max(int(w[6])+1, col)
			if col > int(w[3])-int(w[7]) {
				col = int(w[6]) + 1
			}
		}
		if row < 1 || col < 1 {
			return fmt.Errorf("invalid cursor position %d,%d", row, col)
		}
		if host, ok := m.host.(CursorHost); ok && window == m.window {
			if err := host.PlaceCursor(row, col); err != nil {
				return err
			}
		}
		m.cursors[window] = cursor{row, col}
	case opGetCursor:
		c := m.cursors[m.window]
		return m.storyWrite(int(values[0]), []byte{byte(c.row >> 8), byte(c.row), byte(c.col >> 8), byte(c.col)})
	case opEraseWin:
		window := int(int16(values[0]))
		if host, ok := m.host.(CursorHost); ok {
			if err := host.EraseWindow(window); err != nil {
				return err
			}
		}
		switch {
		case window < 0:
			m.resetCursors()
			if window == -1 {
				return m.executeWindow(opSplitWindow, 0)
			}
		case window < len(m.cursors):
			m.cursors[window] = cursor{1, 1}
		}
	case opEraseLine:
		if host, ok := m.host.(CursorHost); ok && values[0] == 1 {
			m.layoutPositionedText()
			return host.EraseLine()
		}
	case opSetFont:
		window := m.window
		if len(values) == 2 {
			var err error
			window, err = m.v6WindowNumber(values[1])
			if err != nil {
				return err
			}
		}
		previous := m.font
		v6 := m.mem.image.Header().Version == 6
		if v6 {
			previous = m.windows[window].prop[12]
		}
		newFont := values[0]
		switch newFont {
		case 0:
		case 1, 3, 4:
			if window == m.window {
				m.font = newFont
			}
			if v6 {
				m.windows[window].prop[12] = newFont
			}
		default:
			previous = 0
		}
		return m.writeVariable(inst.store, previous, direct)
	case opPrintUnicode:
		r := rune(values[0])
		if !unicode.IsPrint(r) {
			return fmt.Errorf("invalid Unicode output U+%04X", r)
		}
		if len(m.streams.memory) != 0 {
			return m.emit(m.encodeCharacters(string(r), 1, false))
		}
		return m.emitText(string(r))
	case opCheckUnicode:
		var result uint16
		r := rune(values[0])
		if unicode.IsPrint(r) {
			result = 1
		}
		if r >= 32 && r <= 126 || strings.ContainsRune(m.extraCharacters(), r) {
			result |= 2
		}
		return m.writeVariable(inst.store, result, direct)
	case opTextStyle, opBuffer, opSetColour, opTrueColour:
		// Capabilities for these optional display attributes are not advertised.
	}
	return nil
}
