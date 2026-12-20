package zmachine

import "fmt"

type objectProperty struct {
	number uint16
	addr   int
	length int
}

func (m *Machine) propertyAt(header int) (objectProperty, error) {
	if header < storyHeaderSize || header >= len(m.mem.dynamic) {
		return objectProperty{}, fmt.Errorf("property header at %#x outside dynamic memory", header)
	}
	size := m.mem.dynamic[header]
	if size == 0 {
		return objectProperty{}, nil
	}
	p := objectProperty{number: uint16(size & 31), addr: header + 1, length: int(size>>5) + 1}
	if m.mem.image.Header().Version >= 4 {
		p.number = uint16(size & 63)
		p.length = 1
		if size&0x80 != 0 {
			if p.addr >= len(m.mem.dynamic) {
				return objectProperty{}, fmt.Errorf("truncated property size at %#x", header)
			}
			p.length = longPropertyLength(m.mem.dynamic[p.addr])
			p.addr++
		} else if size&0x40 != 0 {
			p.length = 2
		}
	}
	if p.number == 0 || p.addr+p.length > len(m.mem.dynamic) {
		return objectProperty{}, fmt.Errorf("invalid property at %#x", header)
	}
	return p, nil
}

func longPropertyLength(size byte) int {
	if size&63 == 0 {
		return 64
	}
	return int(size & 63)
}

func (m *Machine) propertyLength(addr int) (int, error) {
	if addr == 0 {
		return 0, nil
	}
	if m.mem.image.Header().Version >= 4 {
		if addr <= storyHeaderSize || addr >= len(m.mem.dynamic) {
			return 0, fmt.Errorf("invalid property address %#x", addr)
		}
		size := m.mem.dynamic[addr-1]
		length := 1
		if size&0x80 != 0 {
			length = longPropertyLength(size)
		} else if size&0x40 != 0 {
			length = 2
		}
		if addr+length > len(m.mem.dynamic) {
			return 0, fmt.Errorf("property at %#x outside dynamic memory", addr)
		}
		return length, nil
	}
	p, err := m.propertyAt(addr - 1)
	if err != nil {
		return 0, err
	}
	if p.number == 0 {
		return 0, fmt.Errorf("invalid property address %#x", addr)
	}
	return p.length, nil
}

func (m *Machine) executeProperty(inst instruction, entry int, number, value uint16) error {
	limit := uint16(31)
	if m.mem.image.Header().Version >= 4 {
		limit = 63
	}
	if number > limit || (number == 0 && inst.op != opGetNextProp) {
		return fmt.Errorf("invalid property number %d", number)
	}
	_, header, err := m.objectNameRange(entry)
	if err != nil {
		return err
	}

	p, err := m.propertyAt(header)
	if err != nil {
		return err
	}
	for number != 0 && p.number > number {
		previous := p.number
		p, err = m.propertyAt(p.addr + p.length)
		if err != nil {
			return err
		}
		if p.number >= previous {
			return fmt.Errorf("properties are not in descending order")
		}
	}

	var result uint16
	switch inst.op {
	case opGetNextProp:
		if number == 0 {
			result = p.number
		} else {
			if p.number != number {
				return fmt.Errorf("object lacks property %d", number)
			}
			next, err := m.propertyAt(p.addr + p.length)
			if err != nil {
				return err
			}
			if next.number >= p.number {
				return fmt.Errorf("properties are not in descending order")
			}
			result = next.number
		}
	case opGetPropAddr:
		if p.number == number {
			result = uint16(p.addr)
		}
	case opGetProp:
		switch {
		case p.number != number:
			result, err = m.mem.wordAt(m.mem.image.Header().Objects + 2*(int(number)-1))
		case p.length == 1:
			result = uint16(m.mem.dynamic[p.addr])
		default:
			// Frotz reads the first word for longer properties.
			result, err = m.mem.wordAt(p.addr)
		}
		if err != nil {
			return err
		}
	case opPutProp:
		if p.number != number {
			return fmt.Errorf("object lacks property %d", number)
		}
		if p.length == 1 {
			return m.mem.setByte(p.addr, byte(value))
		}
		if p.length != 2 {
			return fmt.Errorf("put_prop requires a one- or two-byte property")
		}
		return m.mem.setWord(p.addr, value)
	}
	return m.writeVariable(inst.store, result, direct)
}
