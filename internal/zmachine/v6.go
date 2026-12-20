package zmachine

import (
	"encoding/binary"
	"fmt"
)

const (
	opDrawPicture  opcode = 0x105
	opPictureData  opcode = 0x106
	opErasePicture opcode = 0x107
	opSetMargins   opcode = 0x108
	opMoveWindow   opcode = 0x110
	opWindowSize   opcode = 0x111
	opWindowStyle  opcode = 0x112
	opGetWindProp  opcode = 0x113
	opScrollWindow opcode = 0x114
	opPopStack     opcode = 0x115
	opReadMouse    opcode = 0x116
	opMouseWindow  opcode = 0x117
	opPushStack    opcode = 0x118
	opPutWindProp  opcode = 0x119
	opPrintForm    opcode = 0x11a
	opMakeMenu     opcode = 0x11b
	opPictureTable opcode = 0x11c
	opBufferScreen opcode = 0x11d
)

type v6Window struct {
	// Property numbers and order come from Standard 1.1 §8.8.3.2.
	prop [18]uint16
}

// PictureHost reports or displays optional Version 6 companion pictures.
// Picture zero reports the resource count in height and the release in width.
type PictureHost interface {
	PictureInfo(number uint16) (height, width uint16, available bool)
	DisplayPicture(number uint16, row, column int, erase bool) error
}

// PositionWindowHost receives the Version 6 window layout in screen units.
type PositionWindowHost interface {
	PositionWindow(window, top, left, height, width int) error
	ScrollWindow(window, amount int) error
}

func (op opcode) v6Layout() opcodeLayout {
	layout := opcodeLayout{minVersion: 6}
	switch op {
	case opDrawPicture:
		layout.name, layout.minOperands, layout.maxOperands = "draw_picture", 1, 3
	case opPictureData:
		layout.name, layout.minOperands, layout.maxOperands, layout.branches = "picture_data", 2, 2, true
	case opErasePicture:
		layout.name, layout.minOperands, layout.maxOperands = "erase_picture", 1, 3
	case opSetMargins:
		layout.name, layout.minOperands, layout.maxOperands = "set_margins", 2, 3
	case opMoveWindow:
		layout.name, layout.minOperands, layout.maxOperands = "move_window", 3, 3
	case opWindowSize:
		layout.name, layout.minOperands, layout.maxOperands = "window_size", 3, 3
	case opWindowStyle:
		layout.name, layout.minOperands, layout.maxOperands = "window_style", 2, 3
	case opGetWindProp:
		layout.name, layout.minOperands, layout.maxOperands, layout.stores = "get_wind_prop", 2, 2, true
	case opScrollWindow:
		layout.name, layout.minOperands, layout.maxOperands = "scroll_window", 2, 2
	case opPopStack:
		layout.name, layout.minOperands, layout.maxOperands = "pop_stack", 1, 2
	case opReadMouse:
		layout.name, layout.minOperands, layout.maxOperands = "read_mouse", 1, 1
	case opMouseWindow:
		layout.name, layout.minOperands, layout.maxOperands = "mouse_window", 1, 1
	case opPushStack:
		layout.name, layout.minOperands, layout.maxOperands, layout.branches = "push_stack", 2, 2, true
	case opPutWindProp:
		layout.name, layout.minOperands, layout.maxOperands = "put_wind_prop", 3, 3
	case opPrintForm:
		layout.name, layout.minOperands, layout.maxOperands = "print_form", 1, 1
	case opMakeMenu:
		layout.name, layout.minOperands, layout.maxOperands, layout.branches = "make_menu", 2, 2, true
	case opPictureTable:
		layout.name, layout.minOperands, layout.maxOperands = "picture_table", 1, 1
	case opBufferScreen:
		layout.name, layout.minOperands, layout.maxOperands, layout.stores = "buffer_screen", 1, 1, true
	}
	return layout
}

func (m *Machine) initV6Windows() {
	rows, cols, fontHeight, fontWidth := m.v6Metrics()
	for i := range m.windows {
		w := &m.windows[i]
		w.prop = [18]uint16{1, 1, 0, 0, 1, 1, 0, 0, 0, 0, 0, 0x0902, 1, uint16(fontHeight<<8 | fontWidth), 8, 0, 0, 0x7fff}
	}
	m.windows[0].prop[2], m.windows[0].prop[3], m.windows[0].prop[14] = uint16(rows), uint16(cols), 15
	for i := range m.windows {
		_ = m.syncWindow(i)
	}
}

func (m *Machine) v6WindowNumber(value uint16) (int, error) {
	if value == 0xfffd {
		return m.window, nil
	}
	if value >= 8 {
		return 0, fmt.Errorf("invalid V6 window number %d", int16(value))
	}
	return int(value), nil
}

func (m *Machine) syncWindow(index int) error {
	w := m.windows[index].prop
	if host, ok := m.host.(PositionWindowHost); ok {
		return host.PositionWindow(index, int(w[0]), int(w[1]), int(w[2]), int(w[3]))
	}
	return nil
}

func (m *Machine) executeV6(inst instruction, operands []uint16) (int, error) {
	if m.mem.image.Header().Version != 6 {
		return 0, fmt.Errorf("unsupported opcode %#x", inst.op)
	}
	var v [4]uint16
	copy(v[:], operands)
	switch inst.op {
	case opDrawPicture, opErasePicture:
		if host, ok := m.host.(PictureHost); ok {
			c := m.cursors[m.window]
			row, col := int(int16(v[1])), int(int16(v[2]))
			if row == 0 {
				row = c.row
			}
			if col == 0 {
				col = c.col
			}
			w := m.windows[m.window].prop
			return inst.nextPC, host.DisplayPicture(v[0], row+int(w[0])-1, col+int(w[1])-1, inst.op == opErasePicture)
		}
	case opPictureData:
		var available bool
		if host, ok := m.host.(PictureHost); ok {
			height, width, present := host.PictureInfo(v[0])
			available = present
			if present || v[0] == 0 {
				result := binary.BigEndian.AppendUint16(nil, height)
				result = binary.BigEndian.AppendUint16(result, width)
				if err := m.storyWrite(int(v[1]), result); err != nil {
					return 0, err
				}
			}
		} else if v[0] == 0 {
			if err := m.storyWrite(int(v[1]), []byte{0, 0, 0, 0}); err != nil {
				return 0, err
			}
		}
		return m.takeBranch(inst, available)
	case opSetMargins:
		window := m.window
		if len(operands) == 3 {
			var err error
			window, err = m.v6WindowNumber(v[2])
			if err != nil {
				return 0, err
			}
		}
		p := &m.windows[window].prop
		p[6], p[7] = v[0], v[1]
		if m.cursors[window].col <= int(v[0]) || m.cursors[window].col > int(p[3])-int(v[1]) {
			m.cursors[window].col = int(v[0]) + 1
		}
	case opMoveWindow, opWindowSize, opWindowStyle, opGetWindProp, opPutWindProp, opScrollWindow:
		return inst.nextPC, m.changeV6Window(inst, v)
	case opPopStack, opPushStack:
		return m.executeV6Stack(inst, v[0], v[1])
	case opReadMouse:
		return inst.nextPC, m.storyWrite(int(v[0]), make([]byte, 8))
	case opMouseWindow, opPictureTable:
	case opMakeMenu:
		return m.takeBranch(inst, false)
	case opBufferScreen:
		return inst.nextPC, m.writeVariable(inst.store, 0, direct)
	case opPrintForm:
		return inst.nextPC, m.printForm(int(v[0]))
	default:
		return 0, fmt.Errorf("unsupported V6 opcode %#x", inst.op)
	}
	return inst.nextPC, nil
}

func (m *Machine) changeV6Window(inst instruction, values [4]uint16) error {
	i, err := m.v6WindowNumber(values[0])
	if err != nil {
		return err
	}
	w := &m.windows[i].prop
	switch inst.op {
	case opMoveWindow:
		w[0], w[1] = values[1], values[2]
		return m.syncWindow(i)
	case opWindowSize:
		w[2], w[3] = values[1], values[2]
		if m.cursors[i].row > int(w[2]) || m.cursors[i].col > int(w[3]) {
			m.cursors[i] = cursor{1, int(w[6]) + 1}
		}
		return m.syncWindow(i)
	case opWindowStyle:
		switch values[2] {
		case 0:
			w[14] = values[1]
		case 1:
			w[14] |= values[1]
		case 2:
			w[14] &^= values[1]
		case 3:
			w[14] ^= values[1]
		default:
			return fmt.Errorf("invalid window style operation %d", values[2])
		}
	case opGetWindProp:
		prop := values[1]
		if prop >= uint16(len(w)) {
			return fmt.Errorf("invalid window property %d", prop)
		}
		value := w[prop]
		if prop == 4 {
			value = uint16(m.cursors[i].row)
		} else if prop == 5 {
			value = uint16(m.cursors[i].col)
		}
		return m.writeVariable(inst.store, value, direct)
	case opPutWindProp:
		prop := values[1]
		if prop > 15 {
			return fmt.Errorf("invalid window property %d", prop)
		}
		w[prop] = values[2]
		if prop == 4 {
			m.cursors[i].row = int(values[2])
		} else if prop == 5 {
			m.cursors[i].col = int(values[2])
		}
	case opScrollWindow:
		if host, ok := m.host.(PositionWindowHost); ok {
			return host.ScrollWindow(i, int(int16(values[1])))
		}
	}
	return nil
}

func (m *Machine) executeV6Stack(inst instruction, value, table uint16) (int, error) {
	if inst.op == opPopStack && table == 0 {
		n := len(m.stack) - int(value)
		if n < m.frame().stackBase {
			return 0, errStackUnderflow
		}
		m.stack = m.stack[:n]
		return inst.nextPC, nil
	}
	addr := int(table)
	if addr < storyHeaderSize {
		return 0, fmt.Errorf("invalid user-stack address %#x", addr)
	}
	free, err := m.mem.wordAt(addr)
	if err != nil {
		return 0, err
	}
	if inst.op == opPopStack {
		return inst.nextPC, m.mem.setWord(addr, free+value)
	}
	if free == 0 {
		return m.takeBranch(inst, false)
	}
	slot := addr + 2*int(free)
	if err := m.mem.checkWrite(slot, 2); err != nil {
		return 0, err
	}
	if err := m.mem.checkWrite(addr, 2); err != nil {
		return 0, err
	}
	next, err := m.takeBranch(inst, true)
	if err != nil {
		return 0, err
	}
	_ = m.mem.setWord(slot, value)
	_ = m.mem.setWord(addr, free-1)
	return next, nil
}

func (m *Machine) v6Pull(inst instruction, table uint16) error {
	if table == 0 {
		value, err := m.readVariable(0, direct)
		if err != nil {
			return err
		}
		return m.writeVariable(inst.store, value, direct)
	}
	addr := int(table)
	if addr < storyHeaderSize {
		return fmt.Errorf("invalid user-stack address %#x", addr)
	}
	if err := m.mem.checkWrite(addr, 2); err != nil {
		return err
	}
	free, _ := m.mem.wordAt(addr)
	slot := addr + 2*(int(free)+1)
	if err := m.mem.checkWrite(slot, 2); err != nil {
		return err
	}
	value, _ := m.mem.wordAt(slot)
	if err := m.writeVariable(inst.store, value, direct); err != nil {
		return err
	}
	return m.mem.setWord(addr, free+1)
}

func (m *Machine) printForm(addr int) error {
	var text []byte
	for addr+2 <= min(m.mem.image.Len(), directAddressLimit) {
		size, err := m.mem.wordAt(addr)
		if err != nil {
			return err
		}
		addr += 2
		if size == 0 {
			return m.emit(text)
		}
		line, err := m.directBytes(addr, int(size))
		if err != nil {
			return err
		}
		if len(text) > 0 {
			text = append(text, 13)
		}
		text = append(text, line...)
		addr += int(size)
	}
	return fmt.Errorf("unterminated formatted table")
}
