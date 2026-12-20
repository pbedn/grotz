package zmachine

import "fmt"

const directAddressLimit = 1 << 16

// The effective byte address wraps at 16 bits before the memory access.
func arrayAddress(base, index, stride uint16) int {
	return int(base + index*stride)
}

func (m *Machine) executeArray(inst instruction, base, index, value uint16) error {
	switch inst.op {
	case opLoadB:
		b, err := m.mem.byteAt(arrayAddress(base, index, 1))
		if err != nil {
			return err
		}
		return m.writeVariable(inst.store, uint16(b), direct)
	case opLoadW:
		addr := arrayAddress(base, index, 2)
		if addr+2 > directAddressLimit {
			return fmt.Errorf("%w: word read at %#x crosses the direct address limit", errMemoryBounds, addr)
		}
		word, err := m.mem.wordAt(addr)
		if err != nil {
			return err
		}
		return m.writeVariable(inst.store, word, direct)
	case opStoreB:
		return m.storyWrite(arrayAddress(base, index, 1), []byte{byte(value)})
	case opStoreW:
		return m.storyWrite(arrayAddress(base, index, 2), []byte{byte(value >> 8), byte(value)})
	default:
		return fmt.Errorf("unsupported array opcode %#02x", byte(inst.op))
	}
}
