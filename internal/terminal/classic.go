package terminal

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"grotz/internal/guide"
	"grotz/internal/story"
	"grotz/internal/zmachine"
)

type Files struct {
	Transcript string
	CommandLog string
	Replay     string
	Save       string
}

// Classic streams story text and accepts one command per line.
type Classic struct {
	input       *bufio.Reader
	output      io.Writer
	Files       Files
	Diagnostics io.Writer
	Guide       guide.Guide
	SaveStory   *story.Image
}

func NewClassic(input io.Reader, output io.Writer, files Files) *Classic {
	return &Classic{input: bufio.NewReader(input), output: output, Files: files, Guide: guide.Lookup(story.Header{})}
}

func (c *Classic) ReadLine() (string, error) {
	for {
		line, err := c.input.ReadString('\n')
		if len(line) != 0 && errors.Is(err, io.EOF) {
			err = nil
		}
		if err != nil {
			return line, err
		}
		switch {
		case guide.IsCommand(line):
			if _, err := fmt.Fprintf(c.output, "\n%s\n\n> ", c.Guide.Text()); err != nil {
				return "", err
			}
		case strings.TrimSpace(line) == ":undo":
			return "", zmachine.ErrUndoRequested
		default:
			return line, nil
		}
	}
}

func (c *Classic) WriteText(s string) error {
	_, err := io.WriteString(c.output, s)
	return err
}

func (c *Classic) ReadKey() (rune, error) {
	r, _, err := c.input.ReadRune()
	return r, err
}

func (c *Classic) OpenTranscript() (io.WriteCloser, error) {
	return appendFile(c.Files.Transcript)
}

func (c *Classic) OpenCommandLog() (io.WriteCloser, error) {
	return appendFile(c.Files.CommandLog)
}

func (c *Classic) OpenCommandReplay() (io.ReadCloser, error) {
	if c.Files.Replay == "" {
		return nil, nil
	}
	file, err := os.Open(c.Files.Replay)
	if err != nil {
		return nil, err
	}
	return file, nil
}

func appendFile(path string) (io.WriteCloser, error) {
	if path == "" {
		return nil, nil
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	return file, nil
}

// WithStatus adds a status line to a separate writer.
type WithStatus struct {
	*Classic
	Writer io.Writer
}

func (c WithStatus) UpdateStatus(status zmachine.Status) error {
	var summary string
	if status.Timed {
		summary = fmt.Sprintf("Time %02d:%02d", status.First, status.Second)
	} else {
		summary = fmt.Sprintf("Score %d  Moves %d", status.First, status.Second)
	}
	_, err := fmt.Fprintf(c.Writer, "%s  %s\n", status.Location, summary)
	return err
}
