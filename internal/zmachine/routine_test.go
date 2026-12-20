package zmachine

import (
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"
)

const testRoutine = 0x500

func routineProgram(main, routine []byte) []byte {
	program := make([]byte, testRoutine-testPC+len(routine))
	copy(program, main)
	copy(program[testRoutine-testPC:], routine)
	return program
}

func TestNestedRoutines(t *testing.T) {
	main := []byte{
		0xe8, 0x7f, 99, // push 99
		0xe0, 0x1f, 0x02, 0x80, 7, 0x10, // call 0x500 with 7 -> global 0
		0xe9, 0x7f, 0x11, // pull global 1
		0xba, // quit
	}
	outer := []byte{
		2, 0x12, 0x34, 0x01, 0x02, // locals default to 0x1234 and 0x0102
		0xe8, 0x7f, 55, // push 55, which is discarded on return
		0xe0, 0x25, 0x02, 0xa0, 1, 9, 10, 1, // call 0x540 with local 1, 9, 10 -> local 1
		0x74, 1, 2, 0, // add local 1 and local 2 -> sp
		0xab, 0, // ret sp
	}
	inner := []byte{
		1, 0, 0, // only the first argument is used
		0x54, 1, 1, 0, // add local 1 and 1 -> sp
		0xb8, // ret_popped
	}
	routines := make([]byte, 0x40+len(inner))
	copy(routines, outer)
	copy(routines[0x40:], inner)
	m := machineWithCode(t, testPC, routineProgram(main, routines))
	if err := m.Run(11); err != nil {
		t.Fatal(err)
	}
	for i, want := range []uint16{0x0102 + 8, 99} {
		got, err := m.mem.wordAt(m.globals + 2*i)
		if got != want || err != nil {
			t.Errorf("global %d = %#x (%v), want %#x", i, got, err, want)
		}
	}
	if len(m.frames) != 1 || len(m.stack) != 0 || m.pc != testPC+len(main) {
		t.Errorf("after quit: %d frames, stack %v, PC %#x", len(m.frames), m.stack, m.pc)
	}
}

func TestRoutineReturns(t *testing.T) {
	for _, tc := range []struct {
		name    string
		routine []byte
		want    uint16
	}{
		{"rfalse", []byte{0, 0xb1}, 0},
		{"rtrue", []byte{0, 0xb0}, 1},
		{"branch returns false", []byte{0, 0x90, 0, 0xc0}, 0},
		{"branch returns true", []byte{0, 0x90, 1, 0x41}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			main := []byte{0xe0, 0x3f, 0x02, 0x80, 0, 0xba} // call -> sp, quit
			m := machineWithCode(t, testPC, routineProgram(main, tc.routine))
			if err := m.Run(3); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(m.stack, []uint16{tc.want}) || len(m.frames) != 1 {
				t.Fatalf("stack = %v, frames = %d, want [%d] in initial frame", m.stack, len(m.frames), tc.want)
			}
		})
	}
}

func TestCallZeroEvaluatesArguments(t *testing.T) {
	program := []byte{
		0xe8, 0x7f, 9, // push 9
		0xe0, 0x6f, 0, 0, 0, // call 0 with sp -> sp
		0xba,
	}
	m := machineWithCode(t, testPC, program)
	if err := m.Run(3); err != nil {
		t.Fatal(err)
	}
	if len(m.frames) != 1 || !slices.Equal(m.stack, []uint16{0}) {
		t.Fatalf("frames = %d, stack = %v, want one frame and [0]", len(m.frames), m.stack)
	}
}

func TestCallPackedAddressAbove64KiB(t *testing.T) {
	program := make([]byte, 0x10002-testPC)
	copy(program, []byte{0xe0, 0x3f, 0x80, 0, 0, 0xba}) // call 0x10000 -> sp, quit
	copy(program[0x10000-testPC:], []byte{0, 0xb0})     // no locals, rtrue
	m := machineWithCode(t, testPC, program)
	if _, err := m.Step(); err != nil || m.pc != 0x10001 {
		t.Fatalf("call PC = %#x, error = %v", m.pc, err)
	}
	if err := m.Run(2); err != nil || !slices.Equal(m.stack, []uint16{1}) {
		t.Fatalf("return and quit: stack = %v, error = %v", m.stack, err)
	}
}

func TestCallReadsRoutineInDynamicMemory(t *testing.T) {
	const target = 0x3f0
	packed := uint16(target / 2)
	main := []byte{0xe0, 0x3f, byte(packed >> 8), byte(packed), 0, 0xba}
	m := machineWithCode(t, testPC, main)
	if err := m.mem.setWord(target, 0x00b0); err != nil { // zero locals, rtrue
		t.Fatal(err)
	}
	if err := m.Run(3); err != nil || !slices.Equal(m.stack, []uint16{1}) {
		t.Fatalf("dynamic call: stack = %v, error = %v", m.stack, err)
	}
}

func TestRoutineErrorsPreserveState(t *testing.T) {
	t.Run("callee cannot pop the caller's stack", func(t *testing.T) {
		main := []byte{0xe8, 0x7f, 99, 0xe0, 0x3f, 0x02, 0x80, 0x10, 0xba}
		m := machineWithCode(t, testPC, routineProgram(main, []byte{0, 0xb8}))
		if err := m.Run(2); !errors.Is(err, ErrInstructionLimit) {
			t.Fatalf("run through call: %v", err)
		}
		if _, err := m.Step(); !errors.Is(err, errStackUnderflow) {
			t.Fatalf("callee ret_popped: %v", err)
		}
		if len(m.frames) != 2 || m.pc != testRoutine+1 || !slices.Equal(m.stack, []uint16{99}) {
			t.Fatalf("error moved PC or changed frames/stack: %#x, %d, %v", m.pc, len(m.frames), m.stack)
		}
	})

	t.Run("failed result write keeps the callee", func(t *testing.T) {
		main := []byte{0xe0, 0x3f, 0x02, 0x80, 1, 0xba} // root has no local 1
		routine := []byte{0, 0xe8, 0x7f, 23, 0xb8}
		m := machineWithCode(t, testPC, routineProgram(main, routine))
		if err := m.Run(2); !errors.Is(err, ErrInstructionLimit) {
			t.Fatalf("run through push: %v", err)
		}
		if _, err := m.Step(); err == nil || !strings.Contains(err.Error(), "store routine result: local variable 1") {
			t.Fatalf("ret_popped: %v", err)
		}
		if len(m.frames) != 2 || m.pc != testRoutine+4 || !slices.Equal(m.stack, []uint16{23}) {
			t.Fatalf("error moved PC or changed frames/stack: %#x, %d, %v", m.pc, len(m.frames), m.stack)
		}
	})

	t.Run("illegal return from root", func(t *testing.T) {
		m := machineWithCode(t, testPC, []byte{0xb0})
		if _, err := m.Step(); err == nil || !strings.Contains(err.Error(), "initial execution frame") {
			t.Fatalf("rtrue at root: %v", err)
		}
		if m.pc != testPC || len(m.frames) != 1 {
			t.Fatalf("illegal return moved PC or changed frames: %#x, %d", m.pc, len(m.frames))
		}
	})
}

func TestCallRejectsInvalidRoutineHeader(t *testing.T) {
	for _, tc := range []struct {
		name   string
		addr   int
		locals byte
		want   string
	}{
		{"outside image", testLength, 0, "address outside story memory"},
		{"too many locals", testRoutine, 16, "declares 16 locals"},
		{"truncated default", testLength - 2, 1, "local 1 default"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program := make([]byte, testLength-testPC)
			copy(program, []byte{0xe0, 0x3f, 0, 0, 0x10})
			binary.BigEndian.PutUint16(program[2:], uint16(tc.addr/2))
			if tc.addr < testLength {
				program[tc.addr-testPC] = tc.locals
			}
			m := machineWithCode(t, testPC, program)
			if _, err := m.Step(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("call: %v, want %q", err, tc.want)
			}
			if m.pc != testPC || len(m.frames) != 1 {
				t.Fatalf("invalid call moved PC or changed frames: %#x, %d", m.pc, len(m.frames))
			}
		})
	}
}
