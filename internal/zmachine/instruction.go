package zmachine

import "fmt"

type opcode uint16

// Each opcode uses one canonical value regardless of how its operands are encoded.
const (
	opJE           opcode = 0x01
	opJL           opcode = 0x02
	opJG           opcode = 0x03
	opDecChk       opcode = 0x04
	opIncChk       opcode = 0x05
	opJin          opcode = 0x06
	opTest         opcode = 0x07
	opOr           opcode = 0x08
	opAnd          opcode = 0x09
	opTestAttr     opcode = 0x0a
	opSetAttr      opcode = 0x0b
	opClearAttr    opcode = 0x0c
	opStore        opcode = 0x0d
	opInsertObj    opcode = 0x0e
	opLoadW        opcode = 0x0f
	opLoadB        opcode = 0x10
	opGetProp      opcode = 0x11
	opGetPropAddr  opcode = 0x12
	opGetNextProp  opcode = 0x13
	opAdd          opcode = 0x14
	opSub          opcode = 0x15
	opMul          opcode = 0x16
	opDiv          opcode = 0x17
	opMod          opcode = 0x18
	opJZ           opcode = 0x80
	opGetSibling   opcode = 0x81
	opGetChild     opcode = 0x82
	opGetParent    opcode = 0x83
	opGetPropLen   opcode = 0x84
	opInc          opcode = 0x85
	opDec          opcode = 0x86
	opPrintAddr    opcode = 0x87
	opRemoveObj    opcode = 0x89
	opPrintObj     opcode = 0x8a
	opRet          opcode = 0x8b
	opJump         opcode = 0x8c
	opPrintPAddr   opcode = 0x8d
	opLoad         opcode = 0x8e
	opNot          opcode = 0x8f
	opRTrue        opcode = 0xb0
	opRFalse       opcode = 0xb1
	opPrint        opcode = 0xb2
	opPrintRet     opcode = 0xb3
	opNop          opcode = 0xb4
	opSave         opcode = 0xb5
	opRestore      opcode = 0xb6
	opRestart      opcode = 0xb7
	opRetPopped    opcode = 0xb8
	opPop          opcode = 0xb9
	opQuit         opcode = 0xba
	opNewLine      opcode = 0xbb
	opShowStatus   opcode = 0xbc
	opVerify       opcode = 0xbd
	opCall         opcode = 0xe0
	opStoreW       opcode = 0xe1
	opStoreB       opcode = 0xe2
	opPutProp      opcode = 0xe3
	opRead         opcode = 0xe4
	opPrintChar    opcode = 0xe5
	opPrintNum     opcode = 0xe6
	opRandom       opcode = 0xe7
	opPush         opcode = 0xe8
	opPull         opcode = 0xe9
	opSplitWindow  opcode = 0xea
	opSetWindow    opcode = 0xeb
	opOutputStream opcode = 0xf3
	opInputStream  opcode = 0xf4
	opSoundEffect  opcode = 0xf5
)

type opcodeLayout struct {
	name                     string
	minOperands, maxOperands int
	stores, branches         bool
	minVersion               byte
}

func (op opcode) layout() opcodeLayout {
	switch op {
	case opJE:
		return opcodeLayout{name: "je", minOperands: 2, maxOperands: 4, branches: true}
	case opJL:
		return opcodeLayout{name: "jl", minOperands: 2, maxOperands: 2, branches: true}
	case opJG:
		return opcodeLayout{name: "jg", minOperands: 2, maxOperands: 2, branches: true}
	case opDecChk:
		return opcodeLayout{name: "dec_chk", minOperands: 2, maxOperands: 2, branches: true}
	case opIncChk:
		return opcodeLayout{name: "inc_chk", minOperands: 2, maxOperands: 2, branches: true}
	case opJin:
		return opcodeLayout{name: "jin", minOperands: 2, maxOperands: 2, branches: true}
	case opTest:
		return opcodeLayout{name: "test", minOperands: 2, maxOperands: 2, branches: true}
	case opOr:
		return opcodeLayout{name: "or", minOperands: 2, maxOperands: 2, stores: true}
	case opAnd:
		return opcodeLayout{name: "and", minOperands: 2, maxOperands: 2, stores: true}
	case opTestAttr:
		return opcodeLayout{name: "test_attr", minOperands: 2, maxOperands: 2, branches: true}
	case opSetAttr:
		return opcodeLayout{name: "set_attr", minOperands: 2, maxOperands: 2}
	case opClearAttr:
		return opcodeLayout{name: "clear_attr", minOperands: 2, maxOperands: 2}
	case opStore:
		return opcodeLayout{name: "store", minOperands: 2, maxOperands: 2}
	case opInsertObj:
		return opcodeLayout{name: "insert_obj", minOperands: 2, maxOperands: 2}
	case opLoadW:
		return opcodeLayout{name: "loadw", minOperands: 2, maxOperands: 2, stores: true}
	case opLoadB:
		return opcodeLayout{name: "loadb", minOperands: 2, maxOperands: 2, stores: true}
	case opGetProp:
		return opcodeLayout{name: "get_prop", minOperands: 2, maxOperands: 2, stores: true}
	case opGetPropAddr:
		return opcodeLayout{name: "get_prop_addr", minOperands: 2, maxOperands: 2, stores: true}
	case opGetNextProp:
		return opcodeLayout{name: "get_next_prop", minOperands: 2, maxOperands: 2, stores: true}
	case opAdd:
		return opcodeLayout{name: "add", minOperands: 2, maxOperands: 2, stores: true}
	case opSub:
		return opcodeLayout{name: "sub", minOperands: 2, maxOperands: 2, stores: true}
	case opMul:
		return opcodeLayout{name: "mul", minOperands: 2, maxOperands: 2, stores: true}
	case opDiv:
		return opcodeLayout{name: "div", minOperands: 2, maxOperands: 2, stores: true}
	case opMod:
		return opcodeLayout{name: "mod", minOperands: 2, maxOperands: 2, stores: true}
	case opJZ:
		return opcodeLayout{name: "jz", minOperands: 1, maxOperands: 1, branches: true}
	case opGetSibling:
		return opcodeLayout{name: "get_sibling", minOperands: 1, maxOperands: 1, stores: true, branches: true}
	case opGetChild:
		return opcodeLayout{name: "get_child", minOperands: 1, maxOperands: 1, stores: true, branches: true}
	case opGetParent:
		return opcodeLayout{name: "get_parent", minOperands: 1, maxOperands: 1, stores: true}
	case opGetPropLen:
		return opcodeLayout{name: "get_prop_len", minOperands: 1, maxOperands: 1, stores: true}
	case opInc:
		return opcodeLayout{name: "inc", minOperands: 1, maxOperands: 1}
	case opDec:
		return opcodeLayout{name: "dec", minOperands: 1, maxOperands: 1}
	case opPrintAddr:
		return opcodeLayout{name: "print_addr", minOperands: 1, maxOperands: 1}
	case opRemoveObj:
		return opcodeLayout{name: "remove_obj", minOperands: 1, maxOperands: 1}
	case opPrintObj:
		return opcodeLayout{name: "print_obj", minOperands: 1, maxOperands: 1}
	case opRet:
		return opcodeLayout{name: "ret", minOperands: 1, maxOperands: 1}
	case opJump:
		return opcodeLayout{name: "jump", minOperands: 1, maxOperands: 1}
	case opPrintPAddr:
		return opcodeLayout{name: "print_paddr", minOperands: 1, maxOperands: 1}
	case opLoad:
		return opcodeLayout{name: "load", minOperands: 1, maxOperands: 1, stores: true}
	case opNot:
		return opcodeLayout{name: "not", minOperands: 1, maxOperands: 1, stores: true}
	case opRTrue:
		return opcodeLayout{name: "rtrue"}
	case opRFalse:
		return opcodeLayout{name: "rfalse"}
	case opPrint:
		return opcodeLayout{name: "print"}
	case opPrintRet:
		return opcodeLayout{name: "print_ret"}
	case opNop:
		return opcodeLayout{name: "nop"}
	case opSave:
		return opcodeLayout{name: "save", branches: true}
	case opRestore:
		return opcodeLayout{name: "restore", branches: true}
	case opRestart:
		return opcodeLayout{name: "restart"}
	case opRetPopped:
		return opcodeLayout{name: "ret_popped"}
	case opPop:
		return opcodeLayout{name: "pop"}
	case opQuit:
		return opcodeLayout{name: "quit"}
	case opNewLine:
		return opcodeLayout{name: "new_line"}
	case opShowStatus:
		return opcodeLayout{name: "show_status"}
	case opVerify:
		return opcodeLayout{name: "verify", branches: true}
	case opCall:
		return opcodeLayout{name: "call", minOperands: 1, maxOperands: 4, stores: true}
	case opStoreW:
		return opcodeLayout{name: "storew", minOperands: 3, maxOperands: 3}
	case opStoreB:
		return opcodeLayout{name: "storeb", minOperands: 3, maxOperands: 3}
	case opPutProp:
		return opcodeLayout{name: "put_prop", minOperands: 3, maxOperands: 3}
	case opRead:
		return opcodeLayout{name: "sread", minOperands: 2, maxOperands: 2}
	case opPrintChar:
		return opcodeLayout{name: "print_char", minOperands: 1, maxOperands: 1}
	case opPrintNum:
		return opcodeLayout{name: "print_num", minOperands: 1, maxOperands: 1}
	case opRandom:
		return opcodeLayout{name: "random", minOperands: 1, maxOperands: 1, stores: true}
	case opPush:
		return opcodeLayout{name: "push", minOperands: 1, maxOperands: 1}
	case opPull:
		return opcodeLayout{name: "pull", minOperands: 1, maxOperands: 1}
	case opSplitWindow:
		return opcodeLayout{name: "split_window", minOperands: 1, maxOperands: 1}
	case opSetWindow:
		return opcodeLayout{name: "set_window", minOperands: 1, maxOperands: 1}
	case opOutputStream:
		return opcodeLayout{name: "output_stream", minOperands: 1, maxOperands: 2}
	case opInputStream:
		return opcodeLayout{name: "input_stream", minOperands: 1, maxOperands: 1}
	case opSoundEffect:
		return opcodeLayout{name: "sound_effect", maxOperands: 3}
	default:
		return op.laterLayout()
	}
}

type operandType byte

const (
	largeConstant operandType = iota
	smallConstant
	variableOperand
	omittedOperand
)

type operand struct {
	kind operandType
	raw  uint16
}

type branch struct {
	onTrue bool
	offset int
}

type instruction struct {
	op       opcode
	operands [8]operand
	count    int
	store    byte
	storePC  int
	branch   branch
	branchPC int
	nextPC   int
}

// decodeInstruction reads the bytes of a supported instruction. Variable
// operands still hold their encoded variable numbers when decoding finishes.
func decodeInstruction(mem *memory, pc int) (instruction, error) {
	raw, err := mem.byteAt(pc)
	if err != nil {
		return instruction{}, fmt.Errorf("fetch opcode: %w", err)
	}
	pc++
	version := mem.image.Header().Version
	inst := instruction{op: opcode(raw)}
	types := [2]byte{0xff, 0xff}
	variableForm := raw>>6 == 3
	switch raw >> 6 {
	case 0, 1: // Long form, always 2OP.
		first := smallConstant
		if raw&0x40 != 0 {
			first = variableOperand
		}
		second := smallConstant
		if raw&0x20 != 0 {
			second = variableOperand
		}
		types[0] = byte(first)<<6 | byte(second)<<4 | 0x0f
		inst.op = opcode(raw & 0x1f)
	case 2: // Short form, 0OP or 1OP.
		kind := operandType(raw >> 4 & 3)
		types[0] = byte(kind)<<6 | 0x3f
		if kind != omittedOperand {
			inst.op = opcode(raw & 0x8f)
		}
	case 3: // Variable form, 2OP or VAR.
		if raw&0x20 == 0 {
			inst.op = opcode(raw & 0x1f)
		}
	}
	if version >= 5 {
		switch inst.op {
		case 0xbe:
			extended, err := mem.byteAt(pc)
			if err != nil {
				return instruction{}, fmt.Errorf("extended opcode: %w", err)
			}
			pc++
			inst.op = 0x100 | opcode(extended)
			variableForm = true
		case opNot:
			inst.op = opCall1N
		case opPop:
			inst.op = opCatch
		}
	}

	layout := inst.op.layout()
	if inst.op >= 0x11d && inst.op <= 0x1ff && (layout.name == "" || version < layout.minVersion) {
		inst.op = opIgnored
		layout = opcodeLayout{name: "unknown extended opcode", maxOperands: 4}
	}
	if layout.name == "" || version < layout.minVersion ||
		version >= 5 && (inst.op == opSave || inst.op == opRestore) {
		if inst.op < 0x100 {
			return instruction{}, fmt.Errorf("unsupported V%d opcode %#02x", version, raw)
		}
		return instruction{}, fmt.Errorf("unsupported V%d extended opcode %#02x", version, inst.op&0xff)
	}
	switch inst.op {
	case opRead:
		if version >= 4 {
			layout.maxOperands = 4
		}
		layout.stores = version >= 5
	case opSave, opRestore:
		layout.stores = version == 4
		layout.branches = version <= 3
	}
	if version == 6 {
		switch inst.op {
		case opPull:
			layout.minOperands, layout.stores = 0, true
		case opSetCursor:
			layout.minOperands, layout.maxOperands = 1, 3
		case opOutputStream, opSetColour, opTrueColour:
			layout.maxOperands = 3
		case opSetFont:
			layout.maxOperands = 2
		case opSoundEffect:
			layout.maxOperands = 4
		}
	}
	if variableForm {
		types[0], err = mem.byteAt(pc)
		if err != nil {
			return instruction{}, fmt.Errorf("%s operand types: %w", layout.name, err)
		}
		pc++
		if inst.op == opCallVS2 || inst.op == opCallVN2 {
			types[1], err = mem.byteAt(pc)
			if err != nil {
				return instruction{}, fmt.Errorf("%s second operand types: %w", layout.name, err)
			}
			pc++
		}
	}

	for i := range inst.operands {
		kind := operandType(types[i/4] >> (6 - 2*(i%4)) & 3)
		if kind == omittedOperand {
			continue
		}
		if i != inst.count {
			return instruction{}, fmt.Errorf("%s operand %d follows an omitted operand", layout.name, i+1)
		}
		var value uint16
		if kind == largeConstant {
			value, err = mem.wordAt(pc)
			pc += 2
		} else {
			var b byte
			b, err = mem.byteAt(pc)
			value = uint16(b)
			pc++
		}
		if err != nil {
			return instruction{}, fmt.Errorf("%s operand %d: %w", layout.name, i+1, err)
		}
		inst.operands[i] = operand{kind: kind, raw: value}
		inst.count++
	}
	if inst.count < layout.minOperands || inst.count > layout.maxOperands {
		if layout.minOperands == layout.maxOperands {
			return instruction{}, fmt.Errorf("%s has %d operands, want %d", layout.name, inst.count, layout.minOperands)
		}
		return instruction{}, fmt.Errorf("%s has %d operands, want %d to %d",
			layout.name, inst.count, layout.minOperands, layout.maxOperands)
	}
	if layout.stores {
		inst.storePC = pc
		inst.store, err = mem.byteAt(pc)
		if err != nil {
			return instruction{}, fmt.Errorf("%s result variable: %w", layout.name, err)
		}
		pc++
	}
	if layout.branches {
		inst.branchPC = pc
		inst.branch, pc, err = decodeBranch(mem, pc)
		if err != nil {
			return instruction{}, fmt.Errorf("%s branch: %w", layout.name, err)
		}
	}
	inst.nextPC = pc
	return inst, nil
}

func decodeBranch(mem *memory, pc int) (branch, int, error) {
	first, err := mem.byteAt(pc)
	if err != nil {
		return branch{}, 0, err
	}
	decoded := branch{onTrue: first&0x80 != 0, offset: int(first & 0x3f)}
	if first&0x40 != 0 {
		return decoded, pc + 1, nil
	}
	second, err := mem.byteAt(pc + 1)
	if err != nil {
		return branch{}, 0, err
	}
	offset := uint16(first&0x3f)<<8 | uint16(second)
	decoded.offset = int(int16(offset<<2) >> 2) // Sign-extend the 14-bit offset.
	return decoded, pc + 2, nil
}
