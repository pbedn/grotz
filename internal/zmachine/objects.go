package zmachine

import (
	"encoding/binary"
	"fmt"
)

const (
	objectDefaultsSize = 31 * 2
	objectEntrySize    = 9
	objectParent       = 4
	objectSibling      = 5
	objectChild        = 6
	objectProperties   = 7
)

func (m *Machine) objectEntry(id uint16) (int, error) {
	header := m.mem.image.Header()
	defaults, width := objectDefaultsSize, objectEntrySize
	if header.Version >= 4 {
		defaults, width = 63*2, 14
	}
	if id == 0 || (header.Version == 3 && id > 255) {
		return 0, fmt.Errorf("invalid V%d object number %d", header.Version, id)
	}
	addr := header.Objects + defaults + (int(id)-1)*width
	if addr+width > len(m.mem.dynamic) {
		return 0, fmt.Errorf("object %d entry outside dynamic memory", id)
	}
	return addr, nil
}

func (m *Machine) linkAddress(entry, field int) int {
	if m.mem.image.Header().Version >= 4 {
		return entry + 6 + 2*(field-objectParent)
	}
	return entry + field
}

func (m *Machine) linkAt(addr int) uint16 {
	if m.mem.image.Header().Version >= 4 {
		return binary.BigEndian.Uint16(m.mem.dynamic[addr:])
	}
	return uint16(m.mem.dynamic[addr])
}

func (m *Machine) setLink(addr int, value uint16) {
	if m.mem.image.Header().Version >= 4 {
		binary.BigEndian.PutUint16(m.mem.dynamic[addr:], value)
	} else {
		m.mem.dynamic[addr] = byte(value)
	}
}

func (m *Machine) objectName(id uint16) ([]byte, error) {
	entry, err := m.objectEntry(id)
	if err != nil {
		return nil, err
	}
	start, end, err := m.objectNameRange(entry)
	if err != nil || start == end {
		return nil, err
	}
	name, _, err := m.decodeText(start, end, false)
	return name, err
}

func (m *Machine) objectNameRange(entry int) (start, end int, err error) {
	word, err := m.mem.wordAt(m.linkAddress(entry, objectProperties))
	if err != nil {
		return 0, 0, err
	}
	addr := int(word)
	if addr < storyHeaderSize || addr >= len(m.mem.dynamic) {
		return 0, 0, fmt.Errorf("object property table at %#x outside dynamic memory", addr)
	}
	start, end = addr+1, addr+1+2*int(m.mem.dynamic[addr])
	if end > len(m.mem.dynamic) {
		return 0, 0, fmt.Errorf("object short name at %#x outside dynamic memory", addr)
	}
	return start, end, nil
}

func (m *Machine) executeObject(inst instruction, id, other, value uint16) (int, error) {
	if inst.op == opGetPropLen {
		size, err := m.propertyLength(int(id))
		if err != nil {
			return 0, err
		}
		return inst.nextPC, m.writeVariable(inst.store, uint16(size), direct)
	}
	// Match the recoverable lookup results used by Frotz for null objects.
	if id == 0 {
		switch inst.op {
		case opGetChild, opGetSibling:
			return m.storeAndBranch(inst, 0, false)
		case opGetParent, opGetProp, opGetPropAddr, opGetNextProp:
			return inst.nextPC, m.writeVariable(inst.store, 0, direct)
		case opJin:
			return m.takeBranch(inst, other == 0)
		case opTestAttr:
			return m.takeBranch(inst, false)
		}
	}
	addr, err := m.objectEntry(id)
	if err != nil {
		return 0, err
	}
	dynamic := m.mem.dynamic
	switch inst.op {
	case opJin:
		return m.takeBranch(inst, m.linkAt(m.linkAddress(addr, objectParent)) == other)
	case opGetParent:
		return inst.nextPC, m.writeVariable(inst.store, m.linkAt(m.linkAddress(addr, objectParent)), direct)
	case opGetSibling:
		link := m.linkAt(m.linkAddress(addr, objectSibling))
		return m.storeAndBranch(inst, link, link != 0)
	case opGetChild:
		link := m.linkAt(m.linkAddress(addr, objectChild))
		return m.storeAndBranch(inst, link, link != 0)
	case opTestAttr, opSetAttr, opClearAttr:
		limit := uint16(32)
		if m.mem.image.Header().Version >= 4 {
			limit = 48
		}
		if other >= limit {
			return 0, fmt.Errorf("invalid attribute number %d", other)
		}
		index, mask := addr+int(other/8), byte(0x80>>(other%8))
		switch inst.op {
		case opTestAttr:
			return m.takeBranch(inst, dynamic[index]&mask != 0)
		case opSetAttr:
			dynamic[index] |= mask
		case opClearAttr:
			dynamic[index] &^= mask
		}
	case opRemoveObj, opInsertObj:
		return inst.nextPC, m.moveObject(id, addr, other)
	case opGetProp, opGetPropAddr, opGetNextProp, opPutProp:
		return inst.nextPC, m.executeProperty(inst, addr, other, value)
	case opPrintObj:
		name, err := m.objectName(id)
		if err != nil {
			return 0, err
		}
		return inst.nextPC, m.emit(name)
	}
	return inst.nextPC, nil
}

func (m *Machine) storeAndBranch(inst instruction, value uint16, condition bool) (int, error) {
	// Check the branch before storing. A failing branch must not overwrite
	// a result slot or a stack operand that Step may restore.
	if condition == inst.branch.onTrue {
		if inst.branch.offset == 0 || inst.branch.offset == 1 {
			if len(m.frames) == 1 {
				return 0, fmt.Errorf("cannot return from the initial execution frame")
			}
			result := m.frame().result
			if !m.frame().discard && result > 0 && result < 16 {
				if _, err := m.frames[len(m.frames)-2].local(result); err != nil {
					return 0, err
				}
			}
		} else if _, err := m.relativeTarget(inst.nextPC, inst.branch.offset); err != nil {
			return 0, err
		}
	}
	if err := m.writeVariable(inst.store, value, direct); err != nil {
		return 0, err
	}
	return m.takeBranch(inst, condition)
}

func (m *Machine) moveObject(id uint16, addr int, destination uint16) error {
	destAddr := 0
	maxObjects := len(m.mem.dynamic) / objectEntrySize
	// Ensure the destination is not the object itself or its descendant.
	for ancestor, steps := destination, 0; ancestor != 0; steps++ {
		if ancestor == id || steps == maxObjects {
			return fmt.Errorf("moving object %d would create or encounter a cycle", id)
		}
		entry, err := m.objectEntry(ancestor)
		if err != nil {
			return err
		}
		if steps == 0 {
			destAddr = entry
		}
		ancestor = m.linkAt(m.linkAddress(entry, objectParent))
	}

	parentAddr, siblingAddr := m.linkAddress(addr, objectParent), m.linkAddress(addr, objectSibling)
	parent, sibling := m.linkAt(parentAddr), m.linkAt(siblingAddr)
	linkAddr := 0
	if parent != 0 {
		entry, err := m.objectEntry(parent)
		if err != nil {
			return err
		}
		linkAddr = m.linkAddress(entry, objectChild)
		for steps := 0; m.linkAt(linkAddr) != id; steps++ {
			if m.linkAt(linkAddr) == 0 || steps == maxObjects {
				return fmt.Errorf("object %d is missing from parent %d's child list", id, parent)
			}
			entry, err := m.objectEntry(m.linkAt(linkAddr))
			if err != nil {
				return err
			}
			linkAddr = m.linkAddress(entry, objectSibling)
		}
	}

	if linkAddr != 0 {
		m.setLink(linkAddr, sibling)
	}
	m.setLink(parentAddr, destination)
	m.setLink(siblingAddr, 0)
	if destination != 0 {
		childAddr := m.linkAddress(destAddr, objectChild)
		m.setLink(siblingAddr, m.linkAt(childAddr))
		m.setLink(childAddr, id)
	}
	return nil
}
