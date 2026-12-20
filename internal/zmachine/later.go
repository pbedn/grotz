package zmachine

import "fmt"

const (
	opCall2S     opcode = 0x19
	opCall2N     opcode = 0x1a
	opSetColour  opcode = 0x1b
	opThrow      opcode = 0x1c
	opCall1S     opcode = 0x88
	opPiracy     opcode = 0xbf
	opCallVS2    opcode = 0xec
	opEraseWin   opcode = 0xed
	opEraseLine  opcode = 0xee
	opSetCursor  opcode = 0xef
	opGetCursor  opcode = 0xf0
	opTextStyle  opcode = 0xf1
	opBuffer     opcode = 0xf2
	opReadChar   opcode = 0xf6
	opScanTable  opcode = 0xf7
	opNotVAR     opcode = 0xf8
	opCallVN     opcode = 0xf9
	opCallVN2    opcode = 0xfa
	opTokenise   opcode = 0xfb
	opEncode     opcode = 0xfc
	opCopyTable  opcode = 0xfd
	opPrintTable opcode = 0xfe
	opArgCount   opcode = 0xff

	opSaveExt      opcode = 0x100
	opRestoreExt   opcode = 0x101
	opLogShift     opcode = 0x102
	opArtShift     opcode = 0x103
	opSetFont      opcode = 0x104
	opSaveUndo     opcode = 0x109
	opRestoreUndo  opcode = 0x10a
	opPrintUnicode opcode = 0x10b
	opCheckUnicode opcode = 0x10c
	opTrueColour   opcode = 0x10d

	opCall1N  opcode = 0x200
	opCatch   opcode = 0x201
	opIgnored opcode = 0x202
)

func (op opcode) laterLayout() opcodeLayout {
	switch op {
	case opCall1S:
		return opcodeLayout{name: "call_1s", minOperands: 1, maxOperands: 1, stores: true, minVersion: 4}
	case opCall2S:
		return opcodeLayout{name: "call_2s", minOperands: 2, maxOperands: 2, stores: true, minVersion: 4}
	case opCallVS2:
		return opcodeLayout{name: "call_vs2", minOperands: 1, maxOperands: 8, stores: true, minVersion: 4}
	case opCall1N:
		return opcodeLayout{name: "call_1n", minOperands: 1, maxOperands: 1, minVersion: 5}
	case opCall2N:
		return opcodeLayout{name: "call_2n", minOperands: 2, maxOperands: 2, minVersion: 5}
	case opCallVN:
		return opcodeLayout{name: "call_vn", minOperands: 1, maxOperands: 4, minVersion: 5}
	case opCallVN2:
		return opcodeLayout{name: "call_vn2", minOperands: 1, maxOperands: 8, minVersion: 5}
	case opCatch:
		return opcodeLayout{name: "catch", stores: true, minVersion: 5}
	case opThrow:
		return opcodeLayout{name: "throw", minOperands: 2, maxOperands: 2, minVersion: 5}
	case opArgCount:
		return opcodeLayout{name: "check_arg_count", minOperands: 1, maxOperands: 1, branches: true, minVersion: 5}
	case opNotVAR:
		return opcodeLayout{name: "not", minOperands: 1, maxOperands: 1, stores: true, minVersion: 5}
	case opPiracy:
		return opcodeLayout{name: "piracy", branches: true, minVersion: 5}
	case opScanTable:
		return opcodeLayout{name: "scan_table", minOperands: 3, maxOperands: 4, stores: true, branches: true, minVersion: 4}
	case opTokenise:
		return opcodeLayout{name: "tokenise", minOperands: 2, maxOperands: 4, minVersion: 5}
	case opEncode:
		return opcodeLayout{name: "encode_text", minOperands: 4, maxOperands: 4, minVersion: 5}
	case opCopyTable:
		return opcodeLayout{name: "copy_table", minOperands: 3, maxOperands: 3, minVersion: 5}
	case opPrintTable:
		return opcodeLayout{name: "print_table", minOperands: 2, maxOperands: 4, minVersion: 5}
	case opSaveExt:
		return opcodeLayout{name: "save", maxOperands: 4, stores: true, minVersion: 5}
	case opRestoreExt:
		return opcodeLayout{name: "restore", maxOperands: 4, stores: true, minVersion: 5}
	case opSaveUndo:
		return opcodeLayout{name: "save_undo", stores: true, minVersion: 5}
	case opRestoreUndo:
		return opcodeLayout{name: "restore_undo", stores: true, minVersion: 5}
	case opLogShift:
		return opcodeLayout{name: "log_shift", minOperands: 2, maxOperands: 2, stores: true, minVersion: 5}
	case opArtShift:
		return opcodeLayout{name: "art_shift", minOperands: 2, maxOperands: 2, stores: true, minVersion: 5}
	case opSetFont:
		return opcodeLayout{name: "set_font", minOperands: 1, maxOperands: 1, stores: true, minVersion: 5}
	case opPrintUnicode:
		return opcodeLayout{name: "print_unicode", minOperands: 1, maxOperands: 1, minVersion: 5}
	case opCheckUnicode:
		return opcodeLayout{name: "check_unicode", minOperands: 1, maxOperands: 1, stores: true, minVersion: 5}
	case opEraseWin:
		return opcodeLayout{name: "erase_window", minOperands: 1, maxOperands: 1, minVersion: 4}
	case opEraseLine:
		return opcodeLayout{name: "erase_line", minOperands: 1, maxOperands: 1, minVersion: 4}
	case opSetCursor:
		return opcodeLayout{name: "set_cursor", minOperands: 2, maxOperands: 2, minVersion: 4}
	case opGetCursor:
		return opcodeLayout{name: "get_cursor", minOperands: 1, maxOperands: 1, minVersion: 4}
	case opTextStyle:
		return opcodeLayout{name: "set_text_style", minOperands: 1, maxOperands: 1, minVersion: 4}
	case opBuffer:
		return opcodeLayout{name: "buffer_mode", minOperands: 1, maxOperands: 1, minVersion: 4}
	case opReadChar:
		return opcodeLayout{name: "read_char", minOperands: 1, maxOperands: 3, stores: true, minVersion: 4}
	case opSetColour:
		return opcodeLayout{name: "set_colour", minOperands: 2, maxOperands: 2, minVersion: 5}
	case opTrueColour:
		return opcodeLayout{name: "set_true_colour", minOperands: 2, maxOperands: 2, minVersion: 5}
	}
	return op.v6Layout()
}

func (m *Machine) executeLater(inst instruction, values []uint16) (int, error) {
	switch inst.op {
	case opCall1S, opCall2S, opCallVS2:
		return m.callRoutine(inst, values[0], values[1:], false)
	case opCall1N, opCall2N, opCallVN, opCallVN2:
		return m.callRoutine(inst, values[0], values[1:], true)
	case opCatch:
		frame := len(m.frames) - 1
		if m.mem.image.Header().Version == 6 {
			frame++
		}
		return inst.nextPC, m.writeVariable(inst.store, uint16(frame), direct)
	case opThrow:
		frame := int(values[1])
		if m.mem.image.Header().Version == 6 {
			frame--
		}
		if frame <= 0 || frame >= len(m.frames) {
			return 0, fmt.Errorf("invalid throw frame %d", frame)
		}
		before := m.frames
		m.frames = m.frames[:frame+1]
		pc, err := m.returnFromRoutine(values[0])
		if err != nil {
			m.frames = before
		}
		return pc, err
	case opArgCount:
		count := values[0]
		return m.takeBranch(inst, count == 0 || count <= 7 && m.frame().argMask&(1<<(count-1)) != 0)
	case opNotVAR:
		return inst.nextPC, m.writeVariable(inst.store, ^values[0], direct)
	case opPiracy:
		return m.takeBranch(inst, true)
	case opScanTable, opTokenise, opEncode, opCopyTable, opPrintTable:
		return m.executeLaterTables(inst, values)
	case opSaveExt:
		if len(values) != 0 {
			return inst.nextPC, m.auxiliaryFile(inst, values)
		}
		return m.saveGame(inst)
	case opRestoreExt:
		if len(values) != 0 {
			return inst.nextPC, m.auxiliaryFile(inst, values)
		}
		return m.restoreGame(inst)
	case opSaveUndo, opRestoreUndo:
		return m.executeNativeUndo(inst)
	case opLogShift, opArtShift:
		word, places := values[0], int16(values[1])
		if places < -15 || places > 15 {
			return 0, fmt.Errorf("invalid bit shift %d", places)
		}
		if places >= 0 {
			word <<= places
		} else if inst.op == opArtShift {
			word = uint16(int16(word) >> -places)
		} else {
			word >>= -places
		}
		return inst.nextPC, m.writeVariable(inst.store, word, direct)
	case opSetFont, opPrintUnicode, opCheckUnicode, opReadChar,
		opEraseWin, opEraseLine, opSetCursor, opGetCursor, opTextStyle, opBuffer, opSetColour, opTrueColour:
		return inst.nextPC, m.executeLaterScreen(inst, values)
	default:
		return m.executeV6(inst, values)
	}
}
