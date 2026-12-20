package zmachine

import (
	"encoding/binary"
	"fmt"
)

// Status carries the location and either score/turns or hours/minutes.
type Status struct {
	Location string
	Timed    bool
	First    int
	Second   int
}

// StatusHost displays the V3 status line separately from story text.
type StatusHost interface {
	UpdateStatus(Status) error
}

// WindowHost supports a separate upper window. Splitting clears that window.
type WindowHost interface {
	SplitWindow(lines int) error
	SetWindow(window int) error
}

// WindowTextLayout describes a Version 6 window's cursor and text margins
// in the window's screen units.
type WindowTextLayout struct {
	Row, Column             int
	LeftMargin, RightMargin int
	Wrap, Scroll            bool
	SuppressPaging          bool
}

// PositionedTextHost can present Version 6 text at its game-defined position.
type PositionedTextHost interface {
	LayoutWindowText(window int, layout WindowTextLayout)
	PositionedTextCursor() (row, column int, positioned bool)
	EchoPositionedCommand(line string) (bool, error)
}

func (m *Machine) layoutPositionedText() PositionedTextHost {
	host, ok := m.host.(PositionedTextHost)
	if !ok || m.mem.image.Header().Version != 6 {
		return nil
	}
	p := m.windows[m.window].prop
	cursor := m.cursors[m.window]
	host.LayoutWindowText(m.window, WindowTextLayout{
		Row: cursor.row, Column: cursor.col,
		LeftMargin: int(p[6]), RightMargin: int(p[7]),
		Wrap: p[14]&1 != 0, Scroll: p[14]&2 != 0,
		SuppressPaging: int16(p[15]) == -999,
	})
	return host
}

func (m *Machine) updateTextCursor(host PositionedTextHost, text string) {
	if host != nil {
		if row, column, positioned := host.PositionedTextCursor(); positioned {
			m.cursors[m.window] = cursor{row, column}
			return
		}
	}
	m.advanceCursor(text)
}

// SoundHost receives the operands of an optional V3 sound operation.
type SoundHost interface {
	PlaySound(operands []uint16) error
}

func (m *Machine) applyScreenCapabilities() {
	if m.mem.image.Header().Version >= 4 {
		rows, cols := m.screenSize()
		data := m.mem.dynamic
		data[1] = 0x10 // Fixed-pitch display.
		if _, ok := m.host.(TimedInputHost); ok {
			data[1] |= 0x80
		}
		data[0x1e], data[0x1f] = 6, 'G'
		data[0x20], data[0x21] = byte(min(rows, 254)), byte(min(cols, 255))
		if m.mem.image.Header().Version >= 5 {
			data[flags2LowByte] &^= 0xa0 // Mouse and sampled audio unavailable.
			height, width, fontHeight, fontWidth := rows, cols, 1, 1
			if m.mem.image.Header().Version == 6 {
				data[flags2LowByte-1] &^= 1 // Native menus unavailable.
				height, width, fontHeight, fontWidth = m.v6Metrics()
				if host, ok := m.host.(PictureHost); ok {
					if _, _, available := host.PictureInfo(0); available {
						data[1] |= 0x02
					}
				}
				if data[1]&2 == 0 {
					data[flags2LowByte] &^= 8
				}
			}
			binary.BigEndian.PutUint16(data[0x22:], uint16(min(width, 65535)))
			binary.BigEndian.PutUint16(data[0x24:], uint16(min(height, 65535)))
			data[0x26], data[0x27] = byte(fontHeight), byte(fontWidth)
			data[0x2c], data[0x2d] = 2, 9
		}
		return
	}
	flags := m.mem.dynamic[1] &^ (0x10 | 0x20 | 0x40)
	if _, ok := m.host.(StatusHost); !ok {
		flags |= 0x10
	}
	if _, ok := m.host.(WindowHost); ok {
		flags |= 0x20
	}
	m.mem.dynamic[1] = flags
}

func (m *Machine) refreshScreenSize() {
	version := m.mem.image.Header().Version
	if version < 4 {
		return
	}
	data := m.mem.dynamic
	rows, cols := m.screenSize()
	data[0x20], data[0x21] = byte(min(rows, 254)), byte(min(cols, 255))
	if version < 5 {
		return
	}
	height, width := rows, cols
	if version == 6 {
		var fontHeight, fontWidth int
		height, width, fontHeight, fontWidth = m.v6Metrics()
		if height != int(binary.BigEndian.Uint16(data[0x24:])) || width != int(binary.BigEndian.Uint16(data[0x22:])) {
			data[flags2LowByte] |= 4
		}
		data[0x26], data[0x27] = byte(fontHeight), byte(fontWidth)
	}
	binary.BigEndian.PutUint16(data[0x22:], uint16(min(width, 65535)))
	binary.BigEndian.PutUint16(data[0x24:], uint16(min(height, 65535)))
}

func (m *Machine) showStatus() error {
	if m.mem.image.Header().Version >= 4 {
		return nil
	}
	host, ok := m.host.(StatusHost)
	if !ok {
		return nil
	}
	location, err := m.mem.wordAt(m.globals)
	if err != nil {
		return err
	}
	name, err := m.objectName(location)
	if err != nil {
		return err
	}
	first, err := m.mem.wordAt(m.globals + 2)
	if err != nil {
		return err
	}
	second, err := m.mem.wordAt(m.globals + 4)
	if err != nil {
		return err
	}
	return host.UpdateStatus(Status{
		Location: m.renderZSCII(name),
		Timed:    m.mem.image.Header().Flags1&2 != 0,
		First:    int(int16(first)),
		Second:   int(second),
	})
}

func (m *Machine) executeWindow(op opcode, value int) error {
	switch op {
	case opSplitWindow:
		if m.mem.image.Header().Version == 6 {
			rows, cols, _, _ := m.v6Metrics()
			value = min(value, rows)
			lower, upper := &m.windows[0].prop, &m.windows[1].prop
			lower[0], lower[2], lower[3] = uint16(value+1), uint16(rows-value), uint16(cols)
			upper[0], upper[2], upper[3] = 1, uint16(value), uint16(cols)
			if err := m.syncWindow(0); err != nil {
				return err
			}
			if err := m.syncWindow(1); err != nil {
				return err
			}
		}
		if host, ok := m.host.(WindowHost); ok {
			if err := host.SplitWindow(value); err != nil {
				return err
			}
			if value == 0 && m.window != 0 {
				return m.executeWindow(opSetWindow, 0)
			}
		}
	case opSetWindow:
		if m.mem.image.Header().Version == 6 {
			var err error
			value, err = m.v6WindowNumber(uint16(value))
			if err != nil {
				return err
			}
			m.font = m.windows[value].prop[12]
		} else if value > 1 {
			return fmt.Errorf("invalid window %d", value)
		}
		if host, ok := m.host.(WindowHost); ok {
			if err := host.SetWindow(value); err != nil {
				return err
			}
		}
		if value == 1 && m.mem.image.Header().Version != 6 {
			m.cursors[value] = cursor{1, 1}
		}
		m.window = value
	}
	return nil
}
