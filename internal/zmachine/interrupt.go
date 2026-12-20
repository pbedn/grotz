package zmachine

import (
	"errors"
	"fmt"
	"time"
)

// ErrInputTimeout reports that a host's input interval elapsed.
var ErrInputTimeout = errors.New("input timed out")

// TimedInputHost supports cooperative timed input. If line input times out,
// it must retain the partial line until input resumes or is discarded.
type TimedInputHost interface {
	ReadLineTimeout(time.Duration) (string, error)
	ReadKeyTimeout(time.Duration) (rune, error)
	DiscardTimedInput()
}

// LineRequest describes the text already in a story's input buffer and any
// function keys the story currently accepts as command terminators.
type LineRequest struct {
	Initial     string
	Terminators []byte
	Limit       int
}

// LineInputHost can present a prefilled line and receive a terminating key.
type LineInputHost interface {
	ReadCommand(LineRequest, time.Duration) (string, uint16, error)
}

func (m *Machine) hasTimedInput(interval, routine uint16) bool {
	_, ok := m.host.(TimedInputHost)
	return ok && interval != 0 && routine != 0 && m.streams.replayReader == nil
}

func (m *Machine) runInterrupt(routine uint16) (bool, error) {
	pc, depth := m.pc, len(m.frames)
	next, err := m.callRoutine(instruction{nextPC: pc}, routine, nil, false)
	if err != nil {
		return false, err
	}
	saved := m.inInterrupt
	m.pc, m.inInterrupt = next, true
	defer func() { m.pc, m.inInterrupt = pc, saved }()
	for i := 0; len(m.frames) > depth && i < 65536 && !m.halted; i++ {
		if _, err := m.Step(); err != nil {
			return false, err
		}
	}
	if m.halted {
		return true, nil
	}
	if len(m.frames) != depth {
		return false, fmt.Errorf("interrupt did not return to its caller")
	}
	result, err := m.readVariable(0, direct)
	return result != 0, err
}

func (m *Machine) readLineInput(interval, routine uint16, request LineRequest) (string, uint16, error) {
	timed := m.hasTimedInput(interval, routine)
	timer, _ := m.host.(TimedInputHost)
	editor, _ := m.host.(LineInputHost)
	var timeout time.Duration
	if timed {
		timeout = time.Duration(interval) * 100 * time.Millisecond
	}
	for {
		var line string
		var err error
		terminator := uint16(13)
		switch {
		case editor != nil && m.streams.replayReader == nil:
			m.layoutPositionedText()
			line, terminator, err = editor.ReadCommand(request, timeout)
		case timed:
			line, err = timer.ReadLineTimeout(timeout)
		default:
			line, err = m.readInput()
		}
		if !timed || !errors.Is(err, ErrInputTimeout) {
			return line, terminator, err
		}
		stop, err := m.runInterrupt(routine)
		if err != nil || stop {
			timer.DiscardTimedInput()
			return "", 0, err
		}
	}
}

func (m *Machine) readTimedKey(interval, routine uint16) (rune, bool, error) {
	host := m.host.(TimedInputHost)
	for {
		key, err := host.ReadKeyTimeout(time.Duration(interval) * 100 * time.Millisecond)
		if !errors.Is(err, ErrInputTimeout) {
			return key, false, err
		}
		stop, err := m.runInterrupt(routine)
		if err != nil || stop {
			return 0, stop, err
		}
	}
}
