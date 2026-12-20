package zmachine

import (
	"errors"
	"math/rand/v2"
	"slices"
)

// ErrUndoRequested lets a host request interpreter undo instead of entering a
// story command. The story's own command vocabulary is unaffected.
var ErrUndoRequested = errors.New("undo requested")

type undoState struct {
	pc      int
	dynamic []byte
	frames  []routineFrame
	stack   []uint16
	rng     rand.PCG
}

// EnableUndo sets the number of input turns retained for host undo.
func (m *Machine) EnableUndo(turns int) {
	m.undoLimit = max(0, turns)
	m.undo = nil
}

func (m *Machine) captureUndo() undoState {
	return undoState{m.pc, slices.Clone(m.mem.dynamic), slices.Clone(m.frames), slices.Clone(m.stack), m.rng}
}

func (m *Machine) rememberUndo(snapshot undoState) {
	if len(m.undo) == m.undoLimit {
		copy(m.undo, m.undo[1:])
		m.undo = m.undo[:len(m.undo)-1]
	}
	m.undo = append(m.undo, snapshot)
}

func (m *Machine) undoTurn() error {
	if len(m.undo) == 0 {
		m.reportGameError(errors.New("no turn to undo"))
		return nil
	}
	if err := m.executeWindow(opSplitWindow, 0); err != nil {
		return err
	}
	last := len(m.undo) - 1
	previous := m.undo[last]
	m.undo[last] = undoState{}
	m.undo = m.undo[:last]
	flags := m.mem.dynamic[flags2LowByte] & writableFlags2
	m.mem.dynamic = previous.dynamic
	m.mem.dynamic[flags2LowByte] = m.mem.dynamic[flags2LowByte]&^writableFlags2 | flags
	m.pc, m.frames, m.stack, m.rng = previous.pc, previous.frames, previous.stack, previous.rng
	m.applyScreenCapabilities()
	return nil
}

func (m *Machine) executeNativeUndo(inst instruction) (int, error) {
	if inst.op == opSaveUndo {
		snapshot := m.captureUndo()
		snapshot.pc = inst.storePC
		if err := m.writeVariable(inst.store, 1, direct); err != nil {
			return 0, err
		}
		m.nativeUndo = &snapshot
		return inst.nextPC, nil
	}
	if m.nativeUndo == nil {
		return inst.nextPC, m.writeVariable(inst.store, 0, direct)
	}
	snapshot := m.nativeUndo
	candidate := *m
	candidate.mem = &memory{image: m.mem.image, dynamic: snapshot.dynamic}
	candidate.frames, candidate.stack, candidate.rng = snapshot.frames, snapshot.stack, snapshot.rng
	store, err := candidate.mem.byteAt(snapshot.pc)
	if err != nil {
		return 0, err
	}
	if err := candidate.writeVariable(store, 2, direct); err != nil {
		return 0, err
	}
	flags := m.mem.dynamic[flags2LowByte] & writableFlags2
	m.mem, m.frames, m.stack, m.rng = candidate.mem, candidate.frames, candidate.stack, candidate.rng
	m.mem.dynamic[flags2LowByte] = m.mem.dynamic[flags2LowByte]&^writableFlags2 | flags
	m.applyScreenCapabilities()
	m.nativeUndo = nil
	return snapshot.pc + 1, nil
}
