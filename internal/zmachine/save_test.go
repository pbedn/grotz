package zmachine

import (
	"bytes"
	"slices"
	"testing"
)

type saveTestHost struct {
	scriptedHost
	file []byte
}

func (h *saveTestHost) SaveGame(data []byte) error {
	h.file = slices.Clone(data)
	return nil
}

func (h *saveTestHost) LoadGame() ([]byte, error) {
	return h.file, nil
}

func TestQuetzalRestoresNestedRoutine(t *testing.T) {
	main := []byte{0xe0, 0x3f, 0x02, 0x80, 0x10, 0xba}
	sub := []byte{
		1, 0, 7,
		0xe8, 0x7f, 23,
		0xb5, 0xc3, 0xbe, // save true skips the illegal opcode
		0xb8,
	}
	host := &saveTestHost{}
	m := machineWithCode(t, testPC, routineProgram(main, sub))
	m.SetHost(host)
	if err := m.Run(5); err != nil {
		t.Fatal(err)
	}
	if len(host.file) < 12 || string(host.file[8:12]) != "IFZS" {
		t.Fatal("expected a Quetzal save")
	}
	m = New(m.mem.image)
	pc, err := m.restoreSave(host.file)
	if err != nil {
		t.Fatal(err)
	}
	m.pc = pc
	if len(m.frames) != 2 || m.frame().locals[0] != 7 || !slices.Equal(m.stack, []uint16{23}) {
		t.Fatalf("restored frame %+v, stack %v", m.frame(), m.stack)
	}
	if err := m.Run(2); err != nil {
		t.Fatal(err)
	}
	if got, _ := m.mem.wordAt(m.globals); got != 23 {
		t.Fatalf("restored return result %d, want 23", got)
	}
}

func TestIncompleteSavePreservesMachine(t *testing.T) {
	m := machineWithCode(t, testPC, []byte{0xba})
	before := slices.Clone(m.mem.dynamic)
	data, err := m.marshalSave(testPC)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.restoreSave(data[:len(data)-1]); err == nil || !bytes.Equal(m.mem.dynamic, before) {
		t.Fatalf("truncated restore %v, state changed %t", err, !bytes.Equal(m.mem.dynamic, before))
	}
}
