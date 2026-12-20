package zmachine

import "fmt"

type routineFrame struct {
	returnPC   int
	stackBase  int
	result     byte
	localCount byte
	argMask    byte
	discard    bool
	locals     [15]uint16
}

func (m *Machine) frame() *routineFrame {
	return &m.frames[len(m.frames)-1]
}

func (f *routineFrame) local(variable byte) (*uint16, error) {
	if variable > f.localCount {
		return nil, fmt.Errorf("local variable %d is unavailable in this routine", variable)
	}
	return &f.locals[variable-1], nil
}

func (m *Machine) callRoutine(inst instruction, packed uint16, arguments []uint16, discard bool) (int, error) {
	if packed == 0 {
		if discard {
			return inst.nextPC, nil
		}
		return inst.nextPC, m.writeVariable(inst.store, 0, direct)
	}

	header := m.mem.image.Header()
	return m.enterRoutine(inst.nextPC, inst.store, header.PackedRoutine(packed), arguments, discard)
}

func (m *Machine) enterRoutine(returnPC int, result byte, addr int, arguments []uint16, discard bool) (int, error) {
	count, err := m.mem.byteAt(addr)
	if err != nil {
		return 0, fmt.Errorf("routine at %#x: %w", addr, err)
	}
	frame := routineFrame{
		returnPC:   returnPC,
		stackBase:  len(m.stack),
		result:     result,
		localCount: count,
		argMask:    byte(1<<len(arguments)) - 1,
		discard:    discard,
	}
	if int(count) > len(frame.locals) {
		return 0, fmt.Errorf("routine at %#x declares %d locals, maximum is 15", addr, count)
	}

	pc := addr + 1
	if m.mem.image.Header().Version <= 4 {
		for i := range frame.locals[:count] {
			frame.locals[i], err = m.mem.wordAt(pc)
			if err != nil {
				return 0, fmt.Errorf("routine at %#x local %d default: %w", addr, i+1, err)
			}
			pc += 2
		}
	}
	if pc >= m.mem.image.Len() {
		return 0, fmt.Errorf("%w: routine at %#x has no first instruction", errMemoryBounds, addr)
	}

	// Extra arguments are ignored. Missing arguments leave defaults in place.
	copy(frame.locals[:count], arguments)
	m.frames = append(m.frames, frame)
	return pc, nil
}

func (m *Machine) returnFromRoutine(value uint16) (int, error) {
	if len(m.frames) == 1 {
		return 0, fmt.Errorf("cannot return from the initial execution frame")
	}

	callee := m.frame()
	frames, stack := m.frames, m.stack
	m.frames = m.frames[:len(m.frames)-1]
	m.stack = m.stack[:callee.stackBase]
	if !callee.discard {
		if err := m.writeVariable(callee.result, value, direct); err != nil {
			m.frames, m.stack = frames, stack
			return 0, fmt.Errorf("store routine result: %w", err)
		}
	}
	return callee.returnPC, nil
}
