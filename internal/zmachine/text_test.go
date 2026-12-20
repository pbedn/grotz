package zmachine

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
	"testing"

	"grotz/internal/story"
)

type scriptedHost struct {
	lines  []string
	output strings.Builder
}

func (h *scriptedHost) ReadLine() (string, error) {
	if len(h.lines) == 0 {
		return "", io.EOF
	}
	line := h.lines[0]
	h.lines = h.lines[1:]
	return line, nil
}

func (h *scriptedHost) WriteText(s string) error {
	h.output.WriteString(s)
	return nil
}

func ztext(z ...byte) []byte {
	var result []byte
	for len(z)%3 != 0 {
		z = append(z, 5)
	}
	for i := 0; i < len(z); i += 3 {
		word := uint16(z[i])<<10 | uint16(z[i+1])<<5 | uint16(z[i+2])
		if i+3 == len(z) {
			word |= 0x8000
		}
		result = binary.BigEndian.AppendUint16(result, word)
	}
	return result
}

func TestPrintInlineAndAbbreviation(t *testing.T) {
	program := append([]byte{0xb2}, ztext(4, 13, 14, 0, 1, 0, 5, 6, 5, 10)...)
	program = append(program, 0xbb, 0xe6, 0x3f, 0xff, 0xfe, 0xba)
	m := machineWithCode(t, testPC, program)
	if err := m.mem.setWord(0x40, 0x0180); err != nil {
		t.Fatal(err)
	}
	copy(m.mem.dynamic[0x300:], ztext(29, 5, 20, 0))
	host := &scriptedHost{}
	m.SetHost(host)
	if err := m.Run(4); err != nil {
		t.Fatal(err)
	}
	if got := host.output.String(); got != "Hi x! é\n-2" {
		t.Fatalf("output %q", got)
	}
}

func dictionaryKey(word []byte) uint32 {
	return uint32(encodeDictionary(word, [3]string{alphabetLower, alphabetUpper, alphabetOther}, 2))
}

func TestReadWritesTextAndParseBuffers(t *testing.T) {
	data := testStoryBytes()
	dict := 0x440
	copy(data[dict:], []byte{1, ',', 4, 0, 2})
	binary.BigEndian.PutUint32(data[dict+5:], dictionaryKey([]byte{','}))
	binary.BigEndian.PutUint32(data[dict+9:], dictionaryKey([]byte("look")))
	data[0x300], data[0x320] = 18, 3
	copy(data[testPC:], []byte{0xe4, 0x0f, 3, 0, 3, 0x20, 0xba})
	image, err := story.Load(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	m := New(image)
	m.SetHost(&scriptedHost{lines: []string{"LOOK, ÉGG"}})
	if err := m.Run(2); err != nil {
		t.Fatal(err)
	}
	if got := m.mem.dynamic[0x301:0x30a]; !bytes.Equal(got, []byte{'l', 'o', 'o', 'k', ',', ' ', 170, 'g', 'g'}) ||
		m.mem.dynamic[0x30a] != 0 {
		t.Fatalf("text buffer %v", got)
	}
	want := []byte{3, 4, 0x49, 4, 1, 4, 0x45, 1, 5, 0, 0, 3, 7}
	if got := m.mem.dynamic[0x321 : 0x321+len(want)]; !bytes.Equal(got, want) {
		t.Fatalf("parse buffer %x, want %x", got, want)
	}
}

func TestAbbreviationCannotExpandAnotherAbbreviation(t *testing.T) {
	m := machineWithCode(t, testPC, append([]byte{0xb2}, ztext(1, 0)...))
	if err := m.mem.setWord(0x40, 0x180); err != nil {
		t.Fatal(err)
	}
	copy(m.mem.dynamic[0x300:], ztext(1, 0))
	if _, err := m.Step(); err == nil || !strings.Contains(err.Error(), "nested abbreviation") {
		t.Fatalf("print error = %v", err)
	}
}
