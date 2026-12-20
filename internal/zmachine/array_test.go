package zmachine

import (
	"errors"
	"slices"
	"testing"
)

func TestArrayInstructionsWrapEffectiveAddresses(t *testing.T) {
	program := []byte{
		0xe1, 0x13, 0xff, 0xfd, 0x82, 0xab, 0xcd, // storew -> 0x0101
		0xe2, 0x03, 0x01, 0x03, 0xff, 0xff, 0x12, 0xef, // storeb -> 0x0102, keep only 0xef
		0xcf, 0x0f, 0x01, 0x03, 0xff, 0xff, 0x10, // loadw 0x0101 -> global 0
		0xd0, 0x0f, 0xff, 0xfe, 0x01, 0x04, 0x11, // loadb 0x0102 -> global 1
		0xcf, 0x1f, 0x04, 0, 0, 0x12, // loadw across the dynamic/static boundary
		0xba,
	}
	m := machineWithCode(t, testPC, program)
	if err := m.Run(6); err != nil {
		t.Fatal(err)
	}
	for i, want := range []uint16{0xabef, 0x00ef, 0x1234} {
		if got, err := m.mem.wordAt(m.globals + 2*i); err != nil || got != want {
			t.Errorf("global %d = %#x (%v), want %#x", i, got, err, want)
		}
	}
}

func TestArrayWordPermissions(t *testing.T) {
	t.Run("static boundary write is atomic", func(t *testing.T) {
		m := machineWithCode(t, testPC, []byte{0xe1, 0x1b, 0x04, 0, 0, 0}) // storew 0x400 0 sp
		m.stack = []uint16{0xbeef}
		if _, err := m.Step(); !errors.Is(err, errReadOnly) {
			t.Fatalf("storew: %v, want read-only error", err)
		}
		if word, err := m.mem.wordAt(testStatic - 1); word != 0x1234 || err != nil ||
			m.pc != testPC || !slices.Equal(m.stack, []uint16{0xbeef}) {
			t.Fatalf("word = %#x (%v), PC %#x, stack %x", word, err, m.pc, m.stack)
		}
	})

	t.Run("word cannot extend past the direct address range", func(t *testing.T) {
		m := machineWithCode(t, testPC, []byte{0xcf, 0x1f, 0xff, 0xff, 0, 0})
		if _, err := m.Step(); !errors.Is(err, errMemoryBounds) {
			t.Fatalf("loadw: %v, want bounds error", err)
		}
		if len(m.stack) != 0 || m.pc != testPC {
			t.Fatalf("failed loadw moved PC or pushed a result: %#x, %v", m.pc, m.stack)
		}
	})
}

func TestArrayHeaderWrites(t *testing.T) {
	t.Run("flags 2 accepts byte and word writes", func(t *testing.T) {
		program := []byte{
			0xe1, 0x53, 0x10, 0, 0x04, 0x13, // storew Flags 2, set both game-controlled bits
			0xe2, 0x57, 0x11, 0, 0x12, // storeb the low byte, clear transcription
			0xba,
		}
		m := machineWithCode(t, testPC, program)
		if err := m.mem.setWord(0x10, 0x0410); err != nil {
			t.Fatal(err)
		}
		if err := m.Run(3); err != nil {
			t.Fatal(err)
		}
		if got, err := m.mem.wordAt(0x10); got != 0x0412 || err != nil {
			t.Fatalf("Flags 2 = %#x (%v), want 0x0412", got, err)
		}
	})

	t.Run("protected byte prevents the whole word write", func(t *testing.T) {
		// 0x11 could accept 3, but the next byte is protected.
		m := machineWithCode(t, testPC, []byte{0xe1, 0x53, 0x11, 0, 3, 0x12})
		if _, err := m.Step(); !errors.Is(err, errReadOnly) {
			t.Fatalf("storew: %v, want protected header error", err)
		}
		if got, err := m.mem.wordAt(0x11); got != 0 || err != nil {
			t.Fatalf("word at 0x11 = %#x (%v), want 0", got, err)
		}
	})
}
