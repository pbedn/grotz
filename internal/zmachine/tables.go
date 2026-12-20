package zmachine

import (
	"encoding/binary"
	"fmt"
)

func (m *Machine) directBytes(addr, count int) ([]byte, error) {
	if addr < 0 || count < 0 || addr+count > min(m.mem.image.Len(), directAddressLimit) {
		return nil, fmt.Errorf("%w: direct read of %d bytes at %#x", errMemoryBounds, count, addr)
	}
	out := make([]byte, count)
	return out, m.mem.read(addr, out)
}

func (m *Machine) executeLaterTables(inst instruction, operands []uint16) (int, error) {
	var values [4]uint16
	copy(values[:], operands)
	switch inst.op {
	case opScanTable:
		form := uint16(0x82)
		if len(operands) == 4 {
			form = values[3]
		}
		base, stride := int(values[1]), int(form&0x7f)
		for index := 0; index < int(values[2]); index++ {
			addr := int(uint16(base + index*stride))
			var value uint16
			if form&0x80 == 0 {
				b, err := m.mem.byteAt(addr)
				if err != nil {
					return 0, err
				}
				value = uint16(b)
			} else {
				if addr == directAddressLimit-1 {
					return 0, errMemoryBounds
				}
				word, err := m.mem.wordAt(addr)
				if err != nil {
					return 0, err
				}
				value = word
			}
			if value == values[0] {
				return m.storeAndBranch(inst, uint16(addr), addr != 0)
			}
		}
		return m.storeAndBranch(inst, 0, false)
	case opTokenise:
		text, err := m.directBytes(int(values[0]), 2)
		if err != nil {
			return 0, err
		}
		line, err := m.directBytes(int(values[0])+2, int(text[1]))
		if err != nil {
			return 0, err
		}
		parseAddr := int(values[1])
		limit, err := m.parseBufferLimit(parseAddr)
		if err != nil {
			return 0, err
		}
		dict := int(values[2])
		if dict == 0 {
			dict = m.mem.image.Header().Dictionary
		}
		var preserve []byte
		if values[3] != 0 {
			preserve = m.mem.dynamic[parseAddr+2:]
		}
		result, err := m.tokenize(line, limit, 2, dict, preserve)
		if err != nil {
			return 0, err
		}
		return inst.nextPC, m.storyWrite(parseAddr+1, result)
	case opEncode:
		data, err := m.directBytes(int(values[0]+values[2]), int(values[1]))
		if err != nil {
			return 0, err
		}
		var key [8]byte
		binary.BigEndian.PutUint64(key[:], encodeDictionary(data, m.alphabets(), 3))
		return inst.nextPC, m.storyWrite(int(values[3]), key[2:])
	case opCopyTable:
		return inst.nextPC, m.copyTable(values[0], values[1], values[2])
	case opPrintTable:
		height := uint16(1)
		if len(operands) > 2 {
			height = values[2]
		}
		return inst.nextPC, m.printTable(values[0], values[1], height, values[3])
	}
	return 0, fmt.Errorf("unsupported table opcode %#x", inst.op)
}

func (m *Machine) copyTable(source, target, size uint16) error {
	if target == 0 {
		return m.storyWrite(int(source), make([]byte, int(size)))
	}
	n := int(int16(size))
	forward := n < 0
	if forward {
		n = -n
	}
	data, err := m.directBytes(int(source), n)
	if err != nil {
		return err
	}
	if forward && target > source {
		delta := int(target - source)
		for i := delta; i < len(data); i++ {
			data[i] = data[i-delta]
		}
	}
	return m.storyWrite(int(target), data)
}

func (m *Machine) printTable(base, width, height, skip uint16) error {
	if height == 0 || width == 0 {
		return nil
	}
	step := int(width) + int(skip)
	end := int(base) + (int(height)-1)*step + int(width)
	if end > min(m.mem.image.Len(), directAddressLimit) {
		return fmt.Errorf("%w: print_table outside direct memory", errMemoryBounds)
	}
	start := m.cursors[m.window]
	for i := 0; i < int(height); i++ {
		if i != 0 {
			if host, ok := m.host.(CursorHost); ok {
				if err := host.PlaceCursor(start.row+i, start.col); err != nil {
					return err
				}
				m.cursors[m.window] = cursor{start.row + i, start.col}
			} else if err := m.emit([]byte{13}); err != nil {
				return err
			}
		}
		line, err := m.directBytes(int(base)+i*step, int(width))
		if err != nil {
			return err
		}
		if err := m.emit(line); err != nil {
			return err
		}
	}
	return nil
}
