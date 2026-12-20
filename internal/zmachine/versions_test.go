package zmachine

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
	"time"

	"grotz/internal/story"
)

func versionMachine(t *testing.T, version byte, main, routine []byte) *Machine {
	t.Helper()
	data := append(testStoryBytes(), make([]byte, 12)...)
	data[0] = version
	scale := 4
	if version == 6 || version == 8 {
		scale = 8
	}
	binary.BigEndian.PutUint16(data[0x1a:], uint16(len(data)/scale))
	if version == 6 {
		binary.BigEndian.PutUint16(data[6:], testPC/4)
	}
	copy(data[testPC:], main)
	copy(data[testRoutine:], routine)
	img, err := story.Load(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return New(img)
}

func TestLaterPackedRoutineAndDefaults(t *testing.T) {
	for _, tc := range []struct {
		version byte
		packed  uint16
		routine []byte
		want    uint16
	}{
		{4, testRoutine / 4, []byte{1, 0x12, 0x34, 0xab, 1}, 0x1234},
		{5, testRoutine / 4, []byte{1, 0xab, 1}, 0},
		{8, testRoutine / 8, []byte{1, 0xab, 1}, 0},
	} {
		m := versionMachine(t, tc.version, []byte{0x88, byte(tc.packed >> 8), byte(tc.packed), 0, 0xba}, tc.routine)
		if err := m.Run(3); err != nil {
			t.Fatalf("V%d: %v", tc.version, err)
		}
		if !slices.Equal(m.stack, []uint16{tc.want}) {
			t.Fatalf("V%d: returned %v, want %d", tc.version, m.stack, tc.want)
		}
	}
}

func TestDoubleTypeByteForSevenArguments(t *testing.T) {
	program := []byte{0xec, 0x15, 0x55, 1, 0x40, 1, 2, 3, 4, 5, 6, 7, 0, 0xba}
	m := versionMachine(t, 5, program, []byte{7, 0xab, 7})
	if err := m.Run(3); err != nil || !slices.Equal(m.stack, []uint16{7}) {
		t.Fatalf("call_vs2: stack %v, err %v", m.stack, err)
	}
}

type timedTestHost struct {
	scriptedHost
	calls     int
	discarded bool
}

func (h *timedTestHost) ReadLineTimeout(interval time.Duration) (string, error) {
	if interval != 200*time.Millisecond {
		panic("unexpected test interval")
	}
	h.calls++
	if h.calls == 1 {
		return "", ErrInputTimeout
	}
	return h.ReadLine()
}

func (h *timedTestHost) ReadKeyTimeout(time.Duration) (rune, error) { return 0, ErrInputTimeout }
func (h *timedTestHost) DiscardTimedInput()                         { h.discarded = true }

func TestTimedReadCallback(t *testing.T) {
	for _, tc := range []struct {
		callback, code byte
		line           string
		wantCalls      int
	}{
		{0xb1, 13, "look", 2},
		{0xb0, 0, "", 1},
	} {
		code := []byte{0xe4, 0x04, 3, 0, 0, 0, 2, 1, 0x40, 0x10, 0xba}
		m := versionMachine(t, 5, code, []byte{0, tc.callback})
		host := &timedTestHost{scriptedHost: scriptedHost{lines: []string{"LOOK"}}}
		m.SetHost(host)
		m.mem.dynamic[0x300] = 18
		if err := m.Run(2); err != nil {
			t.Fatal(err)
		}
		result, _ := m.mem.wordAt(m.globals)
		length := int(m.mem.dynamic[0x301])
		text := string(m.mem.dynamic[0x302 : 0x302+length])
		if result != uint16(tc.code) || host.calls != tc.wantCalls || text != tc.line ||
			host.discarded != (tc.code == 0) || len(m.frames) != 1 || len(m.stack) != 0 {
			t.Fatalf("result %d, text %q, reads %d, discarded %t, %d frames, stack %v",
				result, text, host.calls, host.discarded, len(m.frames), m.stack)
		}
	}
}

func TestNativeUndoResumesAtStoredResult(t *testing.T) {
	// save_undo -> global 0. Branch over restore_undo if the result is 2.
	program := []byte{0xbe, 9, 0xff, 0x10, 0x41, 0x10, 2, 0xc6, 0xbe, 10, 0xff, 0x11, 0xba}
	m := versionMachine(t, 5, program, nil)
	if err := m.Run(5); err != nil {
		t.Fatal(err)
	}
	if result, _ := m.mem.wordAt(m.globals); result != 2 {
		t.Fatalf("save_undo result %d, want 2 after restore", result)
	}
}

type pictureTestHost struct {
	scriptedHost
	drawn []uint16
}

func (h *pictureTestHost) PictureInfo(number uint16) (uint16, uint16, bool) {
	switch number {
	case 0:
		return 1, 42, true
	case 7:
		return 20, 40, true
	default:
		return 0, 0, false
	}
}

func (h *pictureTestHost) DisplayPicture(number uint16, row, col int, erase bool) error {
	h.drawn = append(h.drawn, number, uint16(row), uint16(col))
	return nil
}

func TestV6StartupAndPictures(t *testing.T) {
	main := []byte{
		1,                                  // V6 starts by calling this routine, which declares one local.
		0xbe, 6, 0x4f, 7, 3, 0, 0xc3, 0xbe, // picture_data 7 0x300
		0xbe, 5, 0x7f, 7, // draw_picture 7
		0xba,
	}
	m := versionMachine(t, 6, main, nil)
	host := &pictureTestHost{}
	m.SetHost(host)
	if err := m.Run(3); err != nil {
		t.Fatal(err)
	}
	height, _ := m.mem.wordAt(0x300)
	width, _ := m.mem.wordAt(0x302)
	if height != 20 || width != 40 || !slices.Equal(host.drawn, []uint16{7, 1, 1}) || m.mem.dynamic[1]&2 == 0 {
		t.Fatalf("picture dimensions %dx%d, drawn %v, flags %#x", width, height, host.drawn, m.mem.dynamic[1])
	}
}

func TestV8FetchAndTextAbove64KiB(t *testing.T) {
	const codeAddr, stringAddr = 0x20000, 0x20020
	data := append(testStoryBytes(), make([]byte, 0x20040-testLength)...)
	data[0] = 8
	binary.BigEndian.PutUint16(data[0x1a:], uint16(len(data)/8))
	call := codeAddr / 8
	text := stringAddr / 8
	copy(data[testPC:], []byte{0x88, byte(call >> 8), byte(call & 255), 0x10, 0xba})
	copy(data[codeAddr:], []byte{0, 0x8d, byte(text >> 8), byte(text & 255), 0xb0})
	copy(data[stringAddr:], ztext(20, 16))
	image, err := story.Load(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	m := New(image)
	host := &scriptedHost{}
	m.SetHost(host)
	if err := m.Run(4); err != nil {
		t.Fatal(err)
	}
	if host.output.String() != "ok" {
		t.Fatalf("V8 output %q, want ok", host.output.String())
	}
}

type auxiliaryTestHost struct {
	scriptedHost
	name     string
	contents []byte
}

func (h *auxiliaryTestHost) SaveAuxiliary(name string, prompt bool, data []byte) error {
	h.name, h.contents = name, slices.Clone(data)
	return nil
}

func (h *auxiliaryTestHost) LoadAuxiliary(name string, prompt bool, limit int) ([]byte, error) {
	return h.contents, nil
}

func TestExtendedAuxiliaryFileOperations(t *testing.T) {
	program := []byte{
		0xbe, 0, 0x11, 3, 0, 3, 3, 0x20, 0, 0x10, // save 0x300, 3, name 0x320, without prompt
		0xbe, 1, 0x11, 3, 0x10, 3, 3, 0x20, 0, 0x11, // load into 0x310
		0xba,
	}
	m := versionMachine(t, 5, program, nil)
	host := &auxiliaryTestHost{}
	m.SetHost(host)
	copy(m.mem.dynamic[0x300:], "abc")
	copy(m.mem.dynamic[0x320:], []byte{4, 'n', 'o', 't', 'e'})
	if err := m.Run(3); err != nil {
		t.Fatal(err)
	}
	saveResult, _ := m.mem.wordAt(m.globals)
	restoreResult, _ := m.mem.wordAt(m.globals + 2)
	if host.name != "NOTE.AUX" || string(m.mem.dynamic[0x310:0x313]) != "abc" ||
		saveResult != 1 || restoreResult != 3 {
		t.Fatalf("auxiliary name %q, saved %d, restored %d bytes", host.name, saveResult, restoreResult)
	}
}
