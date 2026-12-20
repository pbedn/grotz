package zmachine

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"grotz/internal/story"
)

func machineWithCode(t *testing.T, addr int, code []byte) *Machine {
	t.Helper()
	data := testStoryBytes()
	if copy(data[addr:], code) != len(code) {
		t.Fatal("instruction fixture crosses the end of the image")
	}
	image, err := story.Load(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return New(image)
}

func TestRunVersion3Program(t *testing.T) {
	program := []byte{
		0xe8, 0x7f, 7, // push 7
		0xe8, 0x7f, 10, // push 10
		0x75, 0, 0, 0x10, // sub sp sp -> global 0
		0x2d, 0x11, 0x10, // store global 1 from global 0
		0x9e, 0x11, 0, // load global 1 -> sp
		0xd4, 0x8f, 0, 0xff, 0xff, 0, // add sp -1 -> sp
		0xe8, 0x7f, 9, // push 9
		0xe9, 0x7f, 0, // pull sp, replacing the remaining top
		0x9e, 0, 0xff, // load sp -> global 239, leaving the stack intact
		0x0d, 0, 42, // store sp 42, replacing the top
		0xe9, 0x7f, 0x11, // pull global 1
		0xe8, 0x7f, 1, // push 1
		0xb9, // pop
		0xb4, // nop
		0xba, // quit
		0xbe, // illegal in V3, unreachable
	}
	m := machineWithCode(t, testPC, program)
	if m.pc != testPC || len(m.stack) != 0 {
		t.Fatalf("initial PC = %#x, stack = %v", m.pc, m.stack)
	}
	if err := m.Run(15); err != nil {
		t.Fatal(err)
	}
	for addr, want := range map[int]uint16{m.globals: 3, m.globals + 2: 42, m.globals + 478: 9} {
		if got, err := m.mem.wordAt(addr); err != nil || got != want {
			t.Errorf("global at %#x = %d (%v), want %d", addr, got, err, want)
		}
	}
	if m.pc != testPC+len(program)-1 || len(m.stack) != 0 {
		t.Fatalf("final PC = %#x, stack = %v", m.pc, m.stack)
	}
	if halted, err := m.Step(); !halted || err != nil || m.pc != testPC+len(program)-1 {
		t.Fatalf("step after quit = %t, %v, PC %#x", halted, err, m.pc)
	}
}

func TestRunInstructionBudget(t *testing.T) {
	m := machineWithCode(t, testPC, []byte{0xb4, 0xba})
	if err := m.Run(0); !errors.Is(err, ErrInstructionLimit) || m.pc != testPC {
		t.Fatalf("zero-budget run = %v, PC %#x", err, m.pc)
	}
	if err := m.Run(1); !errors.Is(err, ErrInstructionLimit) || m.pc != testPC+1 {
		t.Fatalf("one-instruction run = %v, PC %#x", err, m.pc)
	}
	if err := m.Run(1); err != nil || !m.halted {
		t.Fatalf("resumed run = %v, halted = %t", err, m.halted)
	}
}

func TestStepPreservesPCAndStackOnError(t *testing.T) {
	for _, tc := range []struct {
		name  string
		code  []byte
		stack []uint16
		want  string
	}{
		{"second operand underflows", []byte{0x75, 0, 0, 0x10}, []uint16{7}, "underflow"},
		{"result local does not exist", []byte{0x54, 0, 1, 1}, []uint16{7}, "local variable 1"},
		{"pull has no remaining stack top", []byte{0xe9, 0x7f, 0}, []uint16{9}, "underflow"},
		{"unsupported opcode", []byte{0xec}, []uint16{7}, "unsupported V3 opcode"},
		{"malformed variable number", []byte{0x8e, 0x01, 0x00, 0x10}, nil, "invalid variable number"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := machineWithCode(t, testPC, tc.code)
			m.stack = slices.Clone(tc.stack)
			halted, err := m.Step()
			if halted || err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "PC 0x450") {
				t.Fatalf("Step = %t, %v, want PC and %q error", halted, err, tc.want)
			}
			if m.pc != testPC || !slices.Equal(m.stack, tc.stack) {
				t.Fatalf("state after error: PC %#x, stack %v, want %#x and %v", m.pc, m.stack, testPC, tc.stack)
			}
		})
	}
}

func TestStepFetchesAbove64KiB(t *testing.T) {
	m := machineWithCode(t, testLength-1, []byte{0xba})
	m.pc = testLength - 1
	if halted, err := m.Step(); !halted || err != nil || m.pc != testLength {
		t.Fatalf("Step at end = %t, %v, PC %#x", halted, err, m.pc)
	}
}
