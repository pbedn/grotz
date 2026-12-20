package zmachine

import (
	"errors"
	"slices"
	"testing"
)

func TestArithmeticResults(t *testing.T) {
	for _, tc := range []struct {
		name string
		code []byte
		want uint16
	}{
		{"signed multiplication", []byte{0xd6, 0x0f, 0xff, 0xfd, 0, 7, 0}, 0xffeb},
		{"multiplication wraps", []byte{0xd6, 0x0f, 0x80, 0x01, 0, 2, 0}, 2},
		{"negative quotient rounds toward zero", []byte{0xd7, 0x0f, 0xff, 0xf9, 0, 3, 0}, 0xfffe},
		{"negative divisor", []byte{0xd7, 0x0f, 0, 7, 0xff, 0xfd, 0}, 0xfffe},
		{"division overflow wraps", []byte{0xd7, 0x0f, 0x80, 0, 0xff, 0xff, 0}, 0x8000},
		{"negative dividend remainder", []byte{0xd8, 0x0f, 0xff, 0xf9, 0, 3, 0}, 0xffff},
		{"negative divisor remainder", []byte{0xd8, 0x0f, 0, 7, 0xff, 0xfd, 0}, 1},
		{"minimum word remainder", []byte{0xd8, 0x0f, 0x80, 0, 0xff, 0xff, 0}, 0},
		{"or", []byte{0xc8, 0x0f, 0x81, 0xa0, 0x10, 0x3f, 0}, 0x91bf},
		{"and", []byte{0xc9, 0x0f, 0x81, 0xa0, 0x80, 0x3f, 0}, 0x8020},
		{"not", []byte{0x8f, 0x81, 0xa0, 0}, 0x7e5f},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := machineWithCode(t, testPC, tc.code)
			if _, err := m.Step(); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(m.stack, []uint16{tc.want}) || m.pc != testPC+len(tc.code) {
				t.Fatalf("stack = %x, PC = %#x, want [%x] and %#x", m.stack, m.pc, tc.want, testPC+len(tc.code))
			}
		})
	}
}

func TestDivisionByZeroPreservesStack(t *testing.T) {
	for _, op := range []byte{0x77, 0x78} { // div and mod, both operands from sp
		m := machineWithCode(t, testPC, []byte{op, 0, 0, 0})
		m.stack = []uint16{0, 7}
		if _, err := m.Step(); !errors.Is(err, errDivisionByZero) {
			t.Fatalf("opcode %#x: %v, want division by zero", op, err)
		}
		if m.pc != testPC || !slices.Equal(m.stack, []uint16{0, 7}) {
			t.Fatalf("opcode %#x: PC %#x, stack %v", op, m.pc, m.stack)
		}
	}
}

func TestTestBranchChecksAllBits(t *testing.T) {
	for _, tc := range []struct {
		flags byte
		want  int
	}{
		{0x06, testPC + 5},
		{0x0c, testPC + 4},
		{0, testPC + 5},
	} {
		m := machineWithCode(t, testPC, []byte{0x07, 0xa7, tc.flags, 0xc3, 0xb4, 0xba})
		if _, err := m.Step(); err != nil || m.pc != tc.want {
			t.Errorf("test flags %#x: PC %#x, err %v, want PC %#x", tc.flags, m.pc, err, tc.want)
		}
	}
}

func TestVariableUpdatesUseSignedWrappedValues(t *testing.T) {
	for _, tc := range []struct {
		name  string
		code  []byte
		start uint16
		want  uint16
		pc    int
	}{
		{"increment wraps in place", []byte{0x95, 0}, 0xffff, 0, testPC + 2},
		{"decrement wraps in place", []byte{0x96, 0}, 0, 0xffff, testPC + 2},
		{"increment check taken", []byte{0x05, 0, 0, 0xc3}, 0, 1, testPC + 5},
		{"decrement check taken", []byte{0x04, 0, 0, 0xc3}, 0, 0xffff, testPC + 5},
		{"increment check compares wrapped negative", []byte{0x05, 0, 0, 0xc3}, 0x7fff, 0x8000, testPC + 4},
		{"decrement check compares wrapped positive", []byte{0x04, 0, 0, 0xc3}, 0x8000, 0x7fff, testPC + 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := machineWithCode(t, testPC, tc.code)
			m.stack = []uint16{tc.start}
			if _, err := m.Step(); err != nil {
				t.Fatal(err)
			}
			if m.pc != tc.pc || !slices.Equal(m.stack, []uint16{tc.want}) {
				t.Fatalf("PC %#x, stack %x, want %#x and [%x]", m.pc, m.stack, tc.pc, tc.want)
			}
		})
	}
}

func TestCheckedUpdateWithInvalidBranchPreservesVariable(t *testing.T) {
	// inc_chk global 0 sp branches out of the story after incrementing.
	m := machineWithCode(t, testPC, []byte{0x25, 0x10, 0, 0xa0, 0})
	m.stack = []uint16{0}
	if err := m.mem.setWord(m.globals, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Step(); !errors.Is(err, errMemoryBounds) {
		t.Fatalf("inc_chk: %v, want bounds error", err)
	}
	if got, err := m.mem.wordAt(m.globals); got != 3 || err != nil ||
		m.pc != testPC || !slices.Equal(m.stack, []uint16{0}) {
		t.Fatalf("global = %d (%v), PC %#x, stack %v", got, err, m.pc, m.stack)
	}
}

func TestCheckedUpdatePrecedesBranchReturn(t *testing.T) {
	main := []byte{0xe0, 0x3f, 0x02, 0x80, 0x10, 0xba} // call -> global 0, quit
	routine := []byte{0, 0x05, 0x10, 0, 0xc0}          // inc_chk global 0 0, return false
	m := machineWithCode(t, testPC, routineProgram(main, routine))
	if err := m.Run(3); err != nil {
		t.Fatal(err)
	}
	if got, err := m.mem.wordAt(m.globals); got != 0 || err != nil {
		t.Fatalf("global = %d (%v), want 0 from return", got, err)
	}
}
