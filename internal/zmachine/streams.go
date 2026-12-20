package zmachine

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
)

// StreamHost provides files selected by the player. A nil stream with a nil
// error indicates that the player declined or the stream is unavailable.
type StreamHost interface {
	OpenTranscript() (io.WriteCloser, error)
	OpenCommandLog() (io.WriteCloser, error)
	OpenCommandReplay() (io.ReadCloser, error)
}

type memoryStream struct {
	base      int
	count     int
	width     int
	formatted []byte
}

type streams struct {
	screenDisabled bool
	transcript     io.WriteCloser
	commandLog     io.WriteCloser
	replay         io.ReadCloser
	replayReader   *bufio.Reader
	memory         []memoryStream
}

func (m *Machine) emit(codes []byte) error {
	if n := len(m.streams.memory); n != 0 {
		stream := &m.streams.memory[n-1]
		payload := make([]byte, 0, len(codes))
		for _, code := range codes {
			if code != 0 {
				payload = append(payload, code)
			}
		}
		if stream.width != 0 {
			if err := m.mem.checkWrite(stream.base+2, len(stream.formatted)+len(payload)); err != nil {
				return err
			}
			stream.formatted = append(stream.formatted, payload...)
			return nil
		}
		addr := stream.base + 2 + stream.count
		if err := m.mem.checkWrite(addr, len(payload)); err != nil {
			return err
		}
		copy(m.mem.dynamic[addr:], payload)
		stream.count += len(payload)
		return nil
	}
	text := m.renderZSCII(codes)
	if m.font != 3 {
		codes = nil
	}
	return m.emitTextWithGraphics(text, codes)
}

func (m *Machine) outputStream(inst instruction, stream, table, width uint16) error {
	formattedWidth := 0
	if int16(stream) == 3 && inst.count == 3 {
		if int16(width) < 0 {
			formattedWidth = -int(int16(width))
		} else {
			window, err := m.v6WindowNumber(width)
			if err != nil {
				return err
			}
			props := m.windows[window].prop
			formattedWidth = max(1, int(props[3])-int(props[6])-int(props[7]))
		}
	}
	if err := m.selectOutput(int16(stream), int(table), inst.count >= 2); err != nil {
		return err
	}
	if formattedWidth != 0 {
		m.streams.memory[len(m.streams.memory)-1].width = formattedWidth
	}
	return nil
}

func (m *Machine) emitText(text string) error {
	return m.emitTextWithGraphics(text, nil)
}

func (m *Machine) emitTextWithGraphics(text string, codes []byte) error {
	header := m.mem.image.Header()
	if header.Version != 6 || m.inInterrupt || m.windows[m.window].prop[9] == 0 {
		return m.displayOutput(text, codes)
	}
	for {
		line, rest, newline := strings.Cut(text, "\n")
		lineCodes, remainingCodes, _ := bytes.Cut(codes, []byte{13})
		if err := m.displayOutput(line, lineCodes); err != nil {
			return err
		}
		if !newline {
			return nil
		}
		advanceFirst := m.options.AdvanceBeforeNewlineInterrupt
		if advanceFirst {
			if err := m.displayOutput("\n", nil); err != nil {
				return err
			}
		}
		window := &m.windows[m.window].prop
		if window[9] != 0 {
			window[9]--
			if window[9] == 0 && window[8] != 0 {
				if _, err := m.runInterrupt(window[8]); err != nil {
					return err
				}
			}
		}
		if !advanceFirst {
			if err := m.displayOutput("\n", nil); err != nil {
				return err
			}
		}
		text, codes = rest, remainingCodes
	}
}

// GraphicsFontHost can draw the original codes in a character graphics run.
// The fallback is suitable for text-only display and transcription.
type GraphicsFontHost interface {
	WriteGraphics(codes []byte, fallback string) error
}

func (m *Machine) displayOutput(text string, codes []byte) error {
	if m.streams.transcript != nil && m.transcribesWindow() {
		if _, err := io.WriteString(m.streams.transcript, text); err != nil {
			return err
		}
	}
	var positioned PositionedTextHost
	if m.host != nil && !m.streams.screenDisabled {
		if _, ok := m.host.(WindowHost); m.window != 0 && !ok && m.mem.image.Header().Version != 6 {
			m.advanceCursor(text)
			return nil
		}
		positioned = m.layoutPositionedText()
		var err error
		if host, ok := m.host.(GraphicsFontHost); ok && codes != nil {
			err = host.WriteGraphics(codes, text)
		} else {
			err = m.host.WriteText(text)
		}
		if err != nil {
			return err
		}
	}
	m.updateTextCursor(positioned, text)
	return nil
}

func (m *Machine) transcribesWindow() bool {
	if m.mem.image.Header().Version == 6 {
		return m.windows[m.window].prop[14]&4 != 0
	}
	return m.window == 0
}

func (m *Machine) selectOutput(stream int16, table int, hasTable bool) error {
	switch stream {
	case 0:
	case 1, -1:
		m.streams.screenDisabled = stream < 0
	case 2, -2:
		return m.setTranscript(stream > 0)
	case 3:
		if !hasTable || table < storyHeaderSize {
			return fmt.Errorf("memory stream requires a table in dynamic memory")
		}
		if err := m.mem.checkWrite(table, 2); err != nil {
			return err
		}
		if len(m.streams.memory) == 16 {
			return fmt.Errorf("memory stream nesting exceeds 16 tables")
		}
		m.streams.memory = append(m.streams.memory, memoryStream{base: table})
	case -3:
		if n := len(m.streams.memory); n != 0 {
			entry := m.streams.memory[n-1]
			if entry.width != 0 {
				data, width := formatMemoryStream(entry.formatted, entry.width)
				if err := m.storyWrite(entry.base, data); err != nil {
					return err
				}
				binary.BigEndian.PutUint16(m.mem.dynamic[0x30:], uint16(width))
			} else {
				if err := m.mem.setWord(entry.base, uint16(entry.count)); err != nil {
					return err
				}
				if m.mem.image.Header().Version == 6 {
					binary.BigEndian.PutUint16(m.mem.dynamic[0x30:], uint16(entry.count))
				}
			}
			m.streams.memory = m.streams.memory[:n-1]
		}
	case 4:
		if host, ok := m.host.(StreamHost); ok && m.streams.commandLog == nil {
			file, err := host.OpenCommandLog()
			if err != nil {
				return err
			}
			m.streams.commandLog = file
		}
	case -4:
		return closeStream(&m.streams.commandLog)
	default:
		return fmt.Errorf("invalid output stream %d", stream)
	}
	return nil
}

func formatMemoryStream(text []byte, width int) ([]byte, int) {
	if len(text) == 0 {
		return []byte{0, 0}, 0
	}
	var data []byte
	span := 0
	for _, line := range bytes.Split(text, []byte{13}) {
		for len(line) > width {
			cut := bytes.LastIndexByte(line[:width+1], ' ')
			if cut <= 0 {
				cut = width
			}
			data = binary.BigEndian.AppendUint16(data, uint16(cut))
			data = append(data, line[:cut]...)
			span = max(span, cut)
			line = bytes.TrimLeft(line[cut:], " ")
		}
		if len(line) == 0 {
			line = []byte{' '}
		}
		data = binary.BigEndian.AppendUint16(data, uint16(len(line)))
		data = append(data, line...)
		span = max(span, len(line))
	}
	return append(data, 0, 0), span
}

func (m *Machine) setTranscript(enabled bool) error {
	if !enabled {
		m.mem.dynamic[flags2LowByte] &^= 1
		return closeStream(&m.streams.transcript)
	}
	if host, ok := m.host.(StreamHost); ok && m.streams.transcript == nil {
		file, err := host.OpenTranscript()
		if err != nil {
			m.mem.dynamic[flags2LowByte] &^= 1
			return err
		}
		m.streams.transcript = file
	}
	if m.streams.transcript == nil {
		m.mem.dynamic[flags2LowByte] &^= 1
	} else {
		m.mem.dynamic[flags2LowByte] |= 1
	}
	return nil
}

func (m *Machine) storyWrite(addr int, data []byte) error {
	before := m.mem.dynamic[flags2LowByte]
	if err := m.mem.writeStoryBytes(addr, data); err != nil {
		return err
	}
	after := m.mem.dynamic[flags2LowByte]
	if (before^after)&1 != 0 {
		return m.setTranscript(after&1 != 0)
	}
	return nil
}

func (m *Machine) selectInput(stream uint16) error {
	switch stream {
	case 0:
		m.streams.replayReader = nil
		return closeStream(&m.streams.replay)
	case 1:
		if host, ok := m.host.(StreamHost); ok && m.streams.replay == nil {
			file, err := host.OpenCommandReplay()
			if err != nil {
				return err
			}
			if file != nil {
				m.streams.replay = file
				m.streams.replayReader = bufio.NewReader(file)
			}
		}
		return nil
	default:
		return fmt.Errorf("invalid input stream %d", stream)
	}
}

func (m *Machine) readInput() (string, error) {
	if m.streams.replayReader != nil {
		line, err := m.streams.replayReader.ReadString('\n')
		if err == nil || errors.Is(err, io.EOF) && len(line) > 0 {
			return line, nil
		}
		if !errors.Is(err, io.EOF) {
			return "", err
		}
		if err := m.selectInput(0); err != nil {
			return "", err
		}
	}
	return m.host.ReadLine()
}

func (m *Machine) recordCommand(line string) error {
	if m.streams.commandLog == nil && (m.streams.transcript == nil || !m.transcribesWindow()) {
		return nil
	}
	// The host supplies one logical line and may include a line terminator.
	for len(line) > 0 && (line[len(line)-1] == '\r' || line[len(line)-1] == '\n') {
		line = line[:len(line)-1]
	}
	line += "\n"
	if m.streams.commandLog != nil {
		if _, err := io.WriteString(m.streams.commandLog, line); err != nil {
			return err
		}
	}
	if m.streams.transcript != nil && m.transcribesWindow() {
		_, err := io.WriteString(m.streams.transcript, line)
		return err
	}
	return nil
}

func (m *Machine) resetScreenAndStreams() error {
	if err := errors.Join(m.selectInput(0), closeStream(&m.streams.commandLog)); err != nil {
		return err
	}
	if err := m.executeWindow(opSplitWindow, 0); err != nil {
		return err
	}
	m.streams.screenDisabled = false
	m.streams.memory = nil
	m.window, m.font = 0, 1
	m.resetCursors()
	return nil
}

// Close releases any stream files opened by the host.
func (m *Machine) Close() error {
	return errors.Join(m.selectInput(0), closeStream(&m.streams.commandLog), m.setTranscript(false))
}

func closeStream[T io.Closer](file *T) error {
	if closer := io.Closer(*file); closer != nil {
		var zero T
		*file = zero
		return closer.Close()
	}
	return nil
}
