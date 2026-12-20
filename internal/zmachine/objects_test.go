package zmachine

import (
	"slices"
	"testing"
)

func TestObjectTreeAndProperties(t *testing.T) {
	program := []byte{
		0x0b, 2, 31, // set_attr 2 31
		0x92, 1, 0, 0xc3, 0xbe, // get_child 1 -> sp and skip one byte
		0x0e, 3, 2, // insert_obj 3 2
		0x93, 3, 0, // get_parent 3 -> sp
		0x91, 2, 0, 0xc3, 0xbe, // get_sibling 2 -> sp and skip one byte
		0x99, 3, // remove_obj 3
		0xe3, 0x53, 2, 8, 0x12, 0x34, // put_prop 2 8 0x1234
		0x11, 2, 8, 0, // get_prop 2 8 -> sp
		0x13, 2, 8, 0, // get_next_prop 2 8 -> sp
		0x12, 2, 4, 0, // get_prop_addr 2 4 -> sp
		0xa4, 0, 0, // get_prop_len sp -> sp
		0x11, 2, 5, 0, // get_prop 2 5 uses default
		0x9a, 2, // print_obj 2
		0xba,
	}
	m := machineWithCode(t, testPC, program)
	host := &streamTestHost{}
	m.SetHost(host)
	for i, links := range [][3]byte{{0, 0, 2}, {1, 4, 0}, {0, 0, 0}, {1, 0, 0}} {
		entry, err := m.objectEntry(uint16(i + 1))
		if err != nil {
			t.Fatal(err)
		}
		copy(m.mem.dynamic[entry+objectParent:], links[:])
	}
	entry, _ := m.objectEntry(2)
	if err := m.mem.setWord(entry+objectProperties, 0x300); err != nil {
		t.Fatal(err)
	}
	if err := m.mem.setWord(m.mem.image.Header().Objects+8, 0xabcd); err != nil {
		t.Fatal(err)
	}
	copy(m.mem.dynamic[0x300:], append([]byte{1}, append(ztext(7, 20, 29), 0x28, 0, 0, 4, 5, 0)...))
	if err := m.Run(14); err != nil {
		t.Fatal(err)
	}
	if want := []uint16{2, 2, 4, 0x1234, 4, 1, 0xabcd}; !slices.Equal(m.stack, want) {
		t.Fatalf("stack = %x, want %x", m.stack, want)
	}
	if m.mem.dynamic[entry+3] != 1 || m.mem.dynamic[entry+objectChild] != 0 || host.output.String() != "box" {
		t.Fatalf("object entry %x, name %q", m.mem.dynamic[entry:entry+9], host.output.String())
	}
}

func TestInsertRejectsCycle(t *testing.T) {
	m := machineWithCode(t, testPC, []byte{0x0e, 1, 2})
	parent, _ := m.objectEntry(1)
	child, _ := m.objectEntry(2)
	m.mem.dynamic[parent+objectChild] = 2
	m.mem.dynamic[child+objectParent] = 1
	before := slices.Clone(m.mem.dynamic)
	if _, err := m.Step(); err == nil || !slices.Equal(before, m.mem.dynamic) {
		t.Fatalf("cycle error %v, memory changed = %t", err, !slices.Equal(before, m.mem.dynamic))
	}
}
