package zmachine

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	"grotz/internal/story"
)

// ErrInstructionLimit means Run used its instruction budget before quitting.
// A later Run or Step can resume execution at the next instruction.
var ErrInstructionLimit = errors.New("instruction budget exhausted")

var errStackUnderflow = errors.New("evaluation stack underflow")

// Options selects interpreter behavior needed for legacy story files.
// Zero values use the standard behavior.
type Options struct {
	AdvanceBeforeNewlineInterrupt bool
}

// Machine holds a single running instance of a validated story.
type Machine struct {
	mem         *memory
	options     Options
	pc          int
	globals     int
	stack       []uint16
	frames      []routineFrame
	rng         rand.PCG
	host        Host
	streams     streams
	window      int
	cursors     [8]cursor
	font        uint16
	nativeUndo  *undoState
	startErr    error
	windows     [8]v6Window
	inInterrupt bool
	undo        []undoState
	undoLimit   int
	halted      bool
}

// New prepares a story image returned by story.Load for execution.
func New(image *story.Image) *Machine {
	return NewWithOptions(image, Options{})
}

// NewWithOptions prepares a story with explicitly selected VM behavior.
func NewWithOptions(image *story.Image, options Options) *Machine {
	header := image.Header()
	m := &Machine{
		mem:     newMemory(image),
		options: options,
		pc:      header.InitialPC,
		globals: header.Globals,
		frames:  []routineFrame{{}},
		rng:     unseededRNG(),
		font:    1,
	}
	m.applyScreenCapabilities()
	m.resetCursors()
	if header.Version == 6 {
		m.initV6Windows()
		m.frames = nil
		m.pc, m.startErr = m.enterRoutine(0, 0, header.InitialPC, nil, true)
	}
	return m
}

// Run executes up to maxInstructions instructions. It returns nil on quit.
func (m *Machine) Run(maxInstructions int) error {
	for i := 0; i < maxInstructions && !m.halted; i++ {
		if _, err := m.Step(); err != nil {
			return err
		}
	}
	if m.halted {
		return nil
	}
	return fmt.Errorf("%w at PC %#x", ErrInstructionLimit, m.pc)
}

// Step executes one instruction and reports whether the story has quit.
func (m *Machine) Step() (halted bool, err error) {
	if m.startErr != nil {
		return false, m.startErr
	}
	if m.halted {
		return true, nil
	}
	inst, err := decodeInstruction(m.mem, m.pc)
	if err != nil {
		return false, fmt.Errorf("PC %#x: %w", m.pc, err)
	}

	stack := m.stack
	recordUndo := m.undoLimit > 0 && inst.op == opRead
	var snapshot undoState
	if recordUndo {
		snapshot = m.captureUndo()
	}
	nextPC, err := m.execute(inst)
	if err != nil {
		// Operand resolution can pop values before an instruction fails.
		m.stack = stack
		if inst.op == opRead && errors.Is(err, ErrUndoRequested) {
			return false, m.undoTurn()
		}
		return false, fmt.Errorf("PC %#x (%s): %w", m.pc, inst.op.layout().name, err)
	}
	if recordUndo {
		m.rememberUndo(snapshot)
	}
	m.pc = nextPC
	m.halted = m.halted || inst.op == opQuit
	return m.halted, nil
}

func (m *Machine) execute(inst instruction) (int, error) {
	if inst.op == opIgnored {
		return inst.nextPC, nil
	}
	var values [8]uint16
	for i, operand := range inst.operands[:inst.count] {
		value := operand.raw
		if operand.kind == variableOperand {
			var err error
			value, err = m.readVariable(byte(value), direct)
			if err != nil {
				return 0, fmt.Errorf("operand %d: %w", i+1, err)
			}
		}
		values[i] = value
	}

	switch inst.op {
	case opNop, opQuit:
		return inst.nextPC, nil
	case opRestart:
		return m.restart()
	case opSave:
		return m.saveGame(inst)
	case opRestore:
		return m.restoreGame(inst)
	case opVerify:
		return m.takeBranch(inst, m.mem.image.ChecksumStatus() == story.ChecksumMatch)
	case opRandom:
		return inst.nextPC, m.random(inst.store, int16(values[0]))
	case opRead:
		if m.inInterrupt {
			return 0, fmt.Errorf("line input inside an interrupt")
		}
		terminator, err := m.readLine(int(values[0]), int(values[1]), values[2], values[3])
		if err != nil {
			return 0, err
		}
		if m.mem.image.Header().Version >= 5 {
			return inst.nextPC, m.writeVariable(inst.store, terminator, direct)
		}
		return inst.nextPC, nil
	case opShowStatus:
		return inst.nextPC, m.showStatus()
	case opSplitWindow, opSetWindow:
		return inst.nextPC, m.executeWindow(inst.op, int(values[0]))
	case opOutputStream:
		return inst.nextPC, m.outputStream(inst, values[0], values[1], values[2])
	case opInputStream:
		return inst.nextPC, m.selectInput(values[0])
	case opSoundEffect:
		if host, ok := m.host.(SoundHost); ok {
			return inst.nextPC, host.PlaySound(values[:inst.count])
		}
		return inst.nextPC, nil
	case opPrint, opPrintRet, opPrintAddr, opPrintPAddr, opNewLine, opPrintChar, opPrintNum:
		return m.executeText(inst, values[0])
	case opPush:
		return inst.nextPC, m.writeVariable(0, values[0], direct)
	case opPop:
		_, err := m.readVariable(0, direct)
		return inst.nextPC, err
	case opAdd, opSub, opMul, opDiv, opMod, opAnd, opOr, opNot:
		return inst.nextPC, m.executeArithmetic(inst, values[0], values[1])
	case opLoad, opStore, opPull, opInc, opDec, opIncChk, opDecChk:
		if inst.op == opPull && m.mem.image.Header().Version == 6 {
			return inst.nextPC, m.v6Pull(inst, values[0])
		}
		return m.executeIndirect(inst, values[0], values[1])
	case opLoadB, opLoadW, opStoreB, opStoreW:
		return inst.nextPC, m.executeArray(inst, values[0], values[1], values[2])
	case opJin, opTestAttr, opSetAttr, opClearAttr, opInsertObj, opRemoveObj, opPrintObj,
		opGetSibling, opGetChild, opGetParent, opGetProp, opGetPropAddr, opGetNextProp, opGetPropLen, opPutProp:
		return m.executeObject(inst, values[0], values[1], values[2])
	case opTest:
		return m.takeBranch(inst, values[0]&values[1] == values[1])
	case opJZ:
		return m.takeBranch(inst, values[0] == 0)
	case opJE:
		return m.takeBranch(inst, slices.Contains(values[1:inst.count], values[0]))
	case opJL:
		return m.takeBranch(inst, int16(values[0]) < int16(values[1]))
	case opJG:
		return m.takeBranch(inst, int16(values[0]) > int16(values[1]))
	case opJump:
		return m.relativeTarget(inst.nextPC, int(int16(values[0])))
	case opCall:
		return m.callRoutine(inst, values[0], values[1:inst.count], false)
	case opRet:
		return m.returnFromRoutine(values[0])
	case opRTrue:
		return m.returnFromRoutine(1)
	case opRFalse:
		return m.returnFromRoutine(0)
	case opRetPopped:
		value, err := m.readVariable(0, direct)
		if err != nil {
			return 0, err
		}
		return m.returnFromRoutine(value)
	default:
		return m.executeLater(inst, values[:inst.count])
	}
}

func (m *Machine) takeBranch(inst instruction, condition bool) (int, error) {
	if condition != inst.branch.onTrue {
		return inst.nextPC, nil
	}
	if inst.branch.offset == 0 || inst.branch.offset == 1 {
		return m.returnFromRoutine(uint16(inst.branch.offset))
	}
	return m.relativeTarget(inst.nextPC, inst.branch.offset)
}

func (m *Machine) relativeTarget(nextPC, offset int) (int, error) {
	target := nextPC + offset - 2
	if target < 0 || target >= m.mem.image.Len() {
		return 0, fmt.Errorf("%w: control flow target %#x", errMemoryBounds, target)
	}
	return target, nil
}

func (m *Machine) executeIndirect(inst instruction, reference, operand uint16) (int, error) {
	if reference > 255 {
		return 0, fmt.Errorf("invalid variable number %#x", reference)
	}
	variable := byte(reference)
	switch inst.op {
	case opLoad:
		value, err := m.readVariable(variable, indirect)
		if err != nil {
			return 0, err
		}
		return inst.nextPC, m.writeVariable(inst.store, value, direct)
	case opPull:
		value, err := m.readVariable(0, direct)
		if err != nil {
			return 0, err
		}
		return inst.nextPC, m.writeVariable(variable, value, indirect)
	case opStore:
		return inst.nextPC, m.writeVariable(variable, operand, indirect)
	default: // inc, dec, inc_chk, dec_chk
		return m.updateVariable(inst, variable, int16(operand))
	}
}

func (m *Machine) updateVariable(inst instruction, variable byte, limit int16) (int, error) {
	before, err := m.readVariable(variable, indirect)
	if err != nil {
		return 0, err
	}
	after := before + 1
	if inst.op == opDec || inst.op == opDecChk {
		after = before - 1
	}
	if err := m.writeVariable(variable, after, indirect); err != nil {
		return 0, err
	}

	var condition bool
	switch inst.op {
	case opIncChk:
		condition = int16(after) > limit
	case opDecChk:
		condition = int16(after) < limit
	default:
		return inst.nextPC, nil
	}

	nextPC, err := m.takeBranch(inst, condition)
	if err != nil {
		// A failing branch leaves the current frame and variable slot intact.
		_ = m.writeVariable(variable, before, indirect)
	}
	return nextPC, err
}

type variableAccess bool

const (
	direct   variableAccess = false
	indirect variableAccess = true
)

func (m *Machine) readVariable(variable byte, access variableAccess) (uint16, error) {
	switch {
	case variable == 0:
		top := len(m.stack) - 1
		if top < m.frame().stackBase {
			return 0, errStackUnderflow
		}
		value := m.stack[top]
		if access == direct {
			m.stack = m.stack[:top]
		}
		return value, nil
	case variable < 16:
		local, err := m.frame().local(variable)
		if err != nil {
			return 0, err
		}
		return *local, nil
	default:
		return m.mem.wordAt(m.globals + 2*int(variable-16))
	}
}

func (m *Machine) writeVariable(variable byte, value uint16, access variableAccess) error {
	switch {
	case variable == 0:
		if access == direct {
			m.stack = append(m.stack, value)
			return nil
		}
		if len(m.stack) == m.frame().stackBase {
			return errStackUnderflow
		}
		m.stack[len(m.stack)-1] = value
		return nil
	case variable < 16:
		local, err := m.frame().local(variable)
		if err != nil {
			return err
		}
		*local = value
		return nil
	default:
		return m.mem.setWord(m.globals+2*int(variable-16), value)
	}
}
