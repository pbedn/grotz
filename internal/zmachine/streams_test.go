package zmachine

import (
	"io"
	"strings"
	"testing"
)

type writeBuffer struct {
	strings.Builder
	closed bool
}

func (b *writeBuffer) Close() error {
	b.closed = true
	return nil
}

type streamTestHost struct {
	scriptedHost
	transcript writeBuffer
	log        writeBuffer
	replay     string
	status     []Status
}

func (h *streamTestHost) OpenTranscript() (io.WriteCloser, error) { return &h.transcript, nil }
func (h *streamTestHost) OpenCommandLog() (io.WriteCloser, error) { return &h.log, nil }
func (h *streamTestHost) OpenCommandReplay() (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(h.replay)), nil
}
func (h *streamTestHost) UpdateStatus(s Status) error {
	h.status = append(h.status, s)
	return nil
}

func TestNestedMemoryOutput(t *testing.T) {
	program := []byte{
		0xf3, 0x7f, 2, // transcript on
		0xf3, 0x4f, 3, 3, 0, // memory table 0x300
		0xe5, 0x7f, 'a',
		0xf3, 0x4f, 3, 3, 0x10,
		0xe5, 0x7f, 'b',
		0xbb,
		0xf3, 0x3f, 0xff, 0xfd,
		0xe5, 0x7f, 'c',
		0xf3, 0x3f, 0xff, 0xfd,
		0xe5, 0x7f, 'd',
		0xba,
	}
	m := machineWithCode(t, testPC, program)
	host := &streamTestHost{}
	m.SetHost(host)
	if err := m.Run(11); err != nil {
		t.Fatal(err)
	}
	for addr, want := range map[int]string{0x300: "ac", 0x310: "b\r"} {
		n, err := m.mem.wordAt(addr)
		if err != nil || n != 2 || string(m.mem.dynamic[addr+2:addr+4]) != want {
			t.Fatalf("stream table %#x has %d bytes, %q (%v)", addr, n, m.mem.dynamic[addr+2:addr+4], err)
		}
	}
	if host.output.String() != "d" || host.transcript.String() != "d" {
		t.Fatalf("screen %q, transcript %q", host.output.String(), host.transcript.String())
	}
	if err := m.Close(); err != nil || !host.transcript.closed || m.mem.dynamic[flags2LowByte]&1 != 0 {
		t.Fatalf("close transcript: %v, closed = %t", err, host.transcript.closed)
	}
}

func TestInputStreamFallsBackToHost(t *testing.T) {
	m := machineWithCode(t, testPC, []byte{0xba})
	host := &streamTestHost{replay: "look\n", scriptedHost: scriptedHost{lines: []string{"quit"}}}
	m.SetHost(host)
	if err := m.selectInput(1); err != nil {
		t.Fatal(err)
	}
	if err := m.selectOutput(4, 0, false); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"look\n", "quit"} {
		line, err := m.readInput()
		if err != nil || line != want {
			t.Fatalf("read line %q (%v), want %q", line, err, want)
		}
		if err := m.recordCommand(line); err != nil {
			t.Fatal(err)
		}
	}
	if got := host.log.String(); got != "look\nquit\n" {
		t.Fatalf("command log %q", got)
	}
}

func TestNewlineInterruptOrder(t *testing.T) {
	for _, tt := range []struct {
		name    string
		options Options
		want    string
	}{
		{name: "standard", want: "a!\nb"},
		{name: "advance first", options: Options{AdvanceBeforeNewlineInterrupt: true}, want: "a\n!b"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			story := versionMachine(t, 6, []byte{0, 0xba}, []byte{0, 0xe5, 0x7f, '!', 0xb1}).mem.image
			m := NewWithOptions(story, tt.options)
			host := &scriptedHost{}
			m.SetHost(host)
			m.windows[0].prop[8] = testRoutine / 4
			m.windows[0].prop[9] = 1
			if err := m.emit([]byte{'a', 13, 'b'}); err != nil {
				t.Fatal(err)
			}
			if got := host.output.String(); got != tt.want {
				t.Fatalf("output %q, want %q", got, tt.want)
			}
		})
	}
}
