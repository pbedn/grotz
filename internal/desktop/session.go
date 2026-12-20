package desktop

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"grotz/internal/blorb"
	"grotz/internal/compatibility"
	"grotz/internal/fon"
	"grotz/internal/savefile"
	"grotz/internal/story"
	"grotz/internal/zmachine"
)

type eventKind int

const (
	storyText eventKind = iota
	statusText
	commandRequest
	saveRequest
	restoreRequest
	gameError
	gameFinished
	keyRequest
	moreRequest
	screenChanged
	clearStory
	discardInput
	bitmapText
)

type event struct {
	kind   eventKind
	text   string
	id     uint64
	keys   uint32
	limit  int
	resume bool
	timed  bool
	failed bool
	frame  *screenFrame
	bitmap *image.Alpha
	prompt image.Rectangle
}

type answer struct {
	id   uint64
	text string
	key  uint16
}

type session struct {
	context   context.Context
	cancel    context.CancelFunc
	events    chan event
	answer    chan answer
	done      chan struct{}
	text      strings.Builder
	save      string
	image     *story.Image
	screen    screen
	requestID uint64
	resume    bool
}

func startSession(image *story.Image, archive *blorb.Archive, font *fon.Font, save string, undo int) *session {
	ctx, cancel := context.WithCancel(context.Background())
	s := &session{
		context: ctx, cancel: cancel, events: make(chan event, 32),
		answer: make(chan answer, 8), done: make(chan struct{}), save: save, image: image,
		screen: makeScreen(image.Header().Version, archive),
	}
	s.screen.font = font
	go func() {
		defer close(s.done)
		m := compatibility.NewMachine(image)
		m.SetHost(s)
		m.EnableUndo(undo)
		err := s.run(m)
		if errors.Is(err, io.EOF) {
			err = nil
		}
		err = errors.Join(err, m.Close())
		if s.context.Err() != nil {
			return
		}
		s.flush()
		if err != nil {
			s.ReportGameError(err)
		}
		s.send(event{kind: gameFinished, failed: err != nil})
	}()
	return s
}

func (s *session) run(m *zmachine.Machine) error {
	for s.context.Err() == nil {
		err := m.Run(4096)
		if !errors.Is(err, zmachine.ErrInstructionLimit) {
			return err
		}
	}
	return s.context.Err()
}

func (s *session) send(e event) error {
	select {
	case s.events <- e:
		return nil
	case <-s.context.Done():
		return s.context.Err()
	}
}

func (s *session) flush() error {
	if s.text.Len() != 0 {
		text := s.text.String()
		s.text.Reset()
		if err := s.send(event{kind: storyText, text: text}); err != nil {
			return err
		}
	}
	if s.screen.changed {
		return s.send(event{kind: screenChanged, frame: s.screen.frame()})
	}
	return nil
}

func (s *session) WriteText(text string) error {
	if s.screen.positioned() || s.screen.window != 0 {
		if err := s.writePanel(text); err != nil {
			return err
		}
		if s.screen.window != 0 {
			return nil
		}
	}
	s.text.WriteString(text)
	if s.text.Len() >= 4096 {
		return s.flush()
	}
	return nil
}

func (s *session) WriteGraphics(codes []byte, fallback string) error {
	font := s.screen.font
	if font == nil {
		return s.WriteText(fallback)
	}

	cells := make([]screenCell, 0, len(codes))
	for _, code := range codes {
		if code == 0 {
			continue
		}
		char, size := utf8.DecodeRuneInString(fallback)
		fallback = fallback[size:]
		cell := screenCell{text: char}
		if code >= 32 && code <= 126 {
			cell.bitmap = font.Glyph(code)
		}
		cells = append(cells, cell)
	}
	if s.screen.positioned() || s.screen.window != 0 {
		if err := s.writeCells(cells); err != nil {
			return err
		}
		if s.screen.window != 0 {
			return nil
		}
		if s.screen.positioned() {
			for _, cell := range cells {
				s.text.WriteRune(cell.text)
			}
			return nil
		}
	}

	for len(cells) > 0 {
		if cells[0].bitmap == nil {
			s.text.WriteRune(cells[0].text)
			cells = cells[1:]
			continue
		}
		if err := s.flush(); err != nil {
			return err
		}
		// Keep spans short enough for the text view to wrap them.
		n := 1
		for n < min(24, len(cells)) && cells[n].bitmap != nil {
			n++
		}
		mask := image.NewAlpha(image.Rect(0, 0, n*font.Width, font.Height))
		var label strings.Builder
		for i, cell := range cells[:n] {
			drawGlyph(mask, cell.bitmap, image.Pt(i*font.Width, 0))
			label.WriteRune(cell.text)
		}
		if err := s.send(event{kind: bitmapText, text: label.String(), bitmap: mask}); err != nil {
			return err
		}
		cells = cells[n:]
	}
	return nil
}

func (s *session) UpdateStatus(status zmachine.Status) error {
	if err := s.flush(); err != nil {
		return err
	}
	detail := fmt.Sprintf("Score %d   Moves %d", status.First, status.Second)
	if status.Timed {
		detail = fmt.Sprintf("Time %02d:%02d", status.First, status.Second)
	}
	return s.send(event{kind: statusText, text: status.Location + "   ·   " + detail})
}

func (s *session) request(e event, interval time.Duration) (answer, error) {
	if err := s.flush(); err != nil {
		return answer{}, err
	}
	s.requestID++
	e.id = s.requestID
	e.timed = interval > 0
	if err := s.send(e); err != nil {
		return answer{}, err
	}
	var timeout <-chan time.Time
	if interval > 0 {
		timer := time.NewTimer(interval)
		defer timer.Stop()
		timeout = timer.C
	}
	for {
		select {
		case reply := <-s.answer:
			if reply.id == e.id {
				if e.kind == commandRequest || e.kind == keyRequest {
					for i := range s.screen.panels {
						s.screen.panels[i].placed.linesSinceInput = 0
					}
				}
				return reply, s.context.Err()
			}
		case <-timeout:
			return answer{}, zmachine.ErrInputTimeout
		case <-s.context.Done():
			return answer{}, s.context.Err()
		}
	}
}

func (s *session) ReadLine() (string, error) {
	return s.ReadLineTimeout(0)
}

func (s *session) ReadLineTimeout(interval time.Duration) (string, error) {
	line, _, err := s.ReadCommand(zmachine.LineRequest{Limit: 255}, interval)
	return line, err
}

func (s *session) ReadCommand(request zmachine.LineRequest, interval time.Duration) (string, uint16, error) {
	var keys uint32
	for _, code := range request.Terminators {
		if code == 255 {
			keys = (1 << 26) - 1
			break
		}
		if code >= 129 && code <= 154 {
			keys |= 1 << (code - 129)
		}
	}
	var prompt image.Rectangle
	if s.screen.positioned() {
		prompt = s.screen.commandPrompt()
	}
	reply, err := s.request(event{
		kind: commandRequest, text: request.Initial, limit: request.Limit, keys: keys, resume: s.resume,
		prompt: prompt,
	}, interval)
	s.resume = errors.Is(err, zmachine.ErrInputTimeout)
	if err != nil {
		return "", 0, err
	}
	if strings.TrimSpace(reply.text) == ":undo" && reply.key == 13 {
		return "", 0, zmachine.ErrUndoRequested
	}
	s.text.WriteString(reply.text + "\n")
	return reply.text, reply.key, nil
}

func (s *session) ReadKey() (rune, error) {
	return s.ReadKeyTimeout(0)
}

func (s *session) ReadKeyTimeout(interval time.Duration) (rune, error) {
	reply, err := s.request(event{kind: keyRequest}, interval)
	if err != nil || reply.key != 0 {
		return rune(reply.key), err
	}
	for _, r := range reply.text {
		return r, nil
	}
	return '\n', nil
}

func (s *session) DiscardTimedInput() {
	s.resume = false
	s.send(event{kind: discardInput})
}

func (s *session) savePath(kind eventKind) (string, error) {
	if s.save != "" {
		return s.save, nil
	}
	path, err := savefile.StoryPath(s.image)
	if err != nil {
		return "", err
	}
	if err := savefile.PrepareDirectory(path); err != nil {
		return "", err
	}
	reply, err := s.request(event{kind: kind, text: path}, 0)
	return reply.text, err
}

var errSaveCanceled = errors.New("save canceled")

func (s *session) SaveGame(data []byte) error {
	path, err := s.savePath(saveRequest)
	if err != nil {
		return err
	}
	if path == "" {
		return errSaveCanceled
	}
	return savefile.Write(path, data)
}

func (s *session) LoadGame() ([]byte, error) {
	path, err := s.savePath(restoreRequest)
	if err != nil || path == "" {
		return nil, err
	}
	return savefile.Read(path)
}

func (s *session) ReportGameError(err error) {
	if !errors.Is(err, errSaveCanceled) {
		s.send(event{kind: gameError, text: err.Error()})
	}
}
