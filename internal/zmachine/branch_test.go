package zmachine

import (
	"errors"
	"slices"
	"testing"
)

func TestBranchTargets(t *testing.T) {
	for _, tc := range []struct {
		name  string
		code  []byte
		start int
		want  int
	}{
		{"short branch on true", []byte{0x90, 0, 0xc3, 0xbe, 0xba}, 0, 4},
		{"short branch on false", []byte{0x90, 7, 0x43, 0xbe, 0xba}, 0, 4},
		{"untaken return branch", []byte{0x90, 7, 0xc0, 0xba}, 0, 3},
		{"two byte forward branch", []byte{0x90, 0, 0x80, 3, 0xbe, 0xba}, 0, 5},
		{"two byte backwards branch", []byte{0xba, 0x90, 0, 0xbf, 0xfd}, 1, 0},
		{"signed less than", []byte{0xc2, 0x1f, 0xff, 0xff, 0, 0xc3, 0xbe, 0xba}, 0, 7},
		{"signed greater than", []byte{0xc3, 0x4f, 0, 0xff, 0xff, 0xc3, 0xbe, 0xba}, 0, 7},
		{"jump backwards", []byte{0xba, 0x8c, 0xff, 0xfe}, 1, 0},
		{"jump offset one is an address", []byte{0x8c, 0, 1}, 0, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := machineWithCode(t, testPC, tc.code)
			m.pc += tc.start
			if halted, err := m.Step(); halted || err != nil || m.pc != testPC+tc.want {
				t.Fatalf("Step = %t, %v, PC %#x, want %#x", halted, err, m.pc, testPC+tc.want)
			}
		})
	}
}

func TestJEConsumesAllOperandsInOrder(t *testing.T) {
	tests := []struct {
		name  string
		stack []uint16
		taken bool
	}{
		{"first comparison matches", []uint16{9, 3, 7}, true},
		{"last comparison matches", []uint16{7, 3, 9}, true},
		{"no comparison matches", []uint16{2, 3, 9}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// je 7 sp sp sp branches over one byte on a match.
			code := []byte{0xc1, 0x6a, 7, 0, 0, 0, 0xc3, 0xb4, 0xba}
			m := machineWithCode(t, testPC, code)
			m.stack = slices.Clone(tc.stack)
			wantPC := testPC + 7
			if tc.taken {
				wantPC++
			}
			if _, err := m.Step(); err != nil || len(m.stack) != 0 || m.pc != wantPC {
				t.Fatalf("JE: PC %#x, stack %v, error %v, want PC %#x and empty stack", m.pc, m.stack, err, wantPC)
			}
		})
	}
}

func TestInvalidBranchTargetPreservesOperand(t *testing.T) {
	// jz sp with a taken long branch of -8192.
	m := machineWithCode(t, testPC, []byte{0xa0, 0, 0xa0, 0})
	m.stack = []uint16{0}
	if _, err := m.Step(); !errors.Is(err, errMemoryBounds) {
		t.Fatalf("branch: %v, want bounds error", err)
	}
	if m.pc != testPC || !slices.Equal(m.stack, []uint16{0}) {
		t.Fatalf("bad branch changed PC or stack: %#x, %v", m.pc, m.stack)
	}
}
