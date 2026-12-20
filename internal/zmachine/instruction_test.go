package zmachine

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestDecodeVersion3Forms(t *testing.T) {
	for _, tc := range []struct {
		name     string
		code     []byte
		op       opcode
		operands []operand
		store    byte
	}{
		{"short zero operands", []byte{0xba}, opQuit, nil, 0},
		{"short small constant", []byte{0x9e, 0x10, 0x11}, opLoad, []operand{{smallConstant, 0x10}}, 0x11},
		{"short large constant", []byte{0x8e, 0, 0x10, 0xff}, opLoad, []operand{{largeConstant, 0x10}}, 0xff},
		{"short variable", []byte{0xae, 0x15, 0}, opLoad, []operand{{variableOperand, 0x15}}, 0},
		{"long variable first", []byte{0x54, 0, 4, 0x10}, opAdd, []operand{{variableOperand, 0}, {smallConstant, 4}}, 0x10},
		{"long variable second", []byte{0x2d, 0x11, 0x10}, opStore, []operand{{smallConstant, 0x11}, {variableOperand, 0x10}}, 0},
		{"variable form 2OP", []byte{0xd5, 0x8f, 0, 0x12, 0x34, 0}, opSub, []operand{{variableOperand, 0}, {largeConstant, 0x1234}}, 0},
		{"variable form VAR", []byte{0xe8, 0x3f, 0x12, 0x34}, opPush, []operand{{largeConstant, 0x1234}}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := machineWithCode(t, testPC, tc.code)
			inst, err := decodeInstruction(m.mem, m.pc)
			if err != nil {
				t.Fatal(err)
			}
			if inst.op != tc.op || inst.store != tc.store || inst.nextPC != testPC+len(tc.code) ||
				!slices.Equal(inst.operands[:inst.count], tc.operands) {
				t.Fatalf("decoded = %+v, want opcode %#x, operands %v, store %#x, next PC %#x",
					inst, tc.op, tc.operands, tc.store, testPC+len(tc.code))
			}
		})
	}
}

func TestDecodeRejectsInvalidEncoding(t *testing.T) {
	for _, tc := range []struct {
		name  string
		code  []byte
		cause error
		want  string
	}{
		{"missing opcode", nil, errMemoryBounds, "fetch opcode"},
		{"missing types", []byte{0xe8}, errMemoryBounds, "operand types"},
		{"missing operand byte", []byte{0xe8, 0x3f, 0xff}, errMemoryBounds, "operand 1"},
		{"missing store byte", []byte{0x14, 1, 2}, errMemoryBounds, "result variable"},
		{"missing branch byte", []byte{0x90, 0}, errMemoryBounds, "jz branch"},
		{"missing long branch byte", []byte{0x90, 0, 0x80}, errMemoryBounds, "jz branch"},
		{"operand after omission", []byte{0xe8, 0xdf}, nil, "follows an omitted operand"},
		{"incorrect operand count", []byte{0xe8, 0xff}, nil, "has 0 operands, want 1"},
		{"JE with one operand", []byte{0xc1, 0x7f, 7}, nil, "has 1 operands, want 2 to 4"},
		{"V5 extended prefix", []byte{0xbe}, nil, "unsupported V3 opcode 0xbe"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			addr := testLength - len(tc.code)
			m := machineWithCode(t, addr, tc.code)
			_, err := decodeInstruction(m.mem, addr)
			if err == nil || !strings.Contains(err.Error(), tc.want) ||
				(tc.cause != nil && !errors.Is(err, tc.cause)) {
				t.Fatalf("decode = %v, want %q (cause %v)", err, tc.want, tc.cause)
			}
		})
	}
}
