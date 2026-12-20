package terminal

import (
	"bytes"
	"fmt"
	"image"
	"io"
	"os"
	"strings"
	"time"
	"unicode"

	"grotz/internal/blorb"
	"grotz/internal/guide"
	"grotz/internal/savefile"
	"grotz/internal/zmachine"
)

const maxScrollbackBytes = 256 << 10

// Modern is a Linux terminal host with scrollback, a status line and line editing.
type Modern struct {
	*Classic
	terminal     *os.File
	keyboard     *os.File
	restore      func()
	title        string
	status       zmachine.Status
	story        string
	guideText    string
	upper        string
	upperRow     int
	upperCol     int
	window       int
	split        int
	scroll       int
	history      []string
	v6           bool
	version      byte
	panels       [8]panel
	pictures     *blorb.Archive
	pictureCache map[uint16]image.Image
	palette      blorb.Palette
	drawings     []drawing
	pending      []rune
	pendingAt    int
	pendingEdit  bool
	terminators  []byte
	terminator   uint16
	inputLimit   int
}

// TryModern attaches the modern display when both ends are terminals.
func TryModern(input io.Reader, output io.Writer, title string, files Files) *Modern {
	in, inputOK := input.(*os.File)
	out, outputOK := output.(*os.File)
	if !inputOK || !outputOK {
		return nil
	}
	info, err := out.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 || os.Getenv("TERM") == "dumb" {
		return nil
	}
	restore, err := makeRaw(in)
	if err != nil {
		return nil
	}
	c := &Modern{Classic: NewClassic(in, out, files), terminal: out, keyboard: in, restore: restore, title: printable(title)}
	if _, err := io.WriteString(out, "\x1b[?1049h\x1b[?25l"); err != nil {
		restore()
		return nil
	}
	return c
}

func (c *Modern) Close() error {
	defer c.restore()
	// Leave the final view visible until the shell redraws on its original screen.
	if err := c.render("", nil, 0); err != nil {
		_, _ = io.WriteString(c.terminal, "\x1b[?25h\x1b[?1049l")
		return err
	}
	_, err := io.WriteString(c.terminal, "\x1b[?25h\x1b[?1049l")
	return err
}

func (c *Modern) WriteText(s string) error {
	if c.v6 && c.window != 0 {
		c.writePanel(s)
		return nil
	}
	if c.window == 1 {
		rows, cols := sizeOf(c.terminal)
		lines := strings.Split(c.upper, "\n")
		for _, r := range s {
			if r == '\n' || c.upperCol >= cols {
				c.upperRow++
				c.upperCol = 0
				if r == '\n' {
					continue
				}
			}
			if c.upperRow >= min(rows, c.split) {
				break
			}
			for len(lines) <= c.upperRow {
				lines = append(lines, "")
			}
			line := []rune(lines[c.upperRow])
			for len(line) <= c.upperCol {
				line = append(line, ' ')
			}
			line[c.upperCol] = r
			c.upperCol++
			lines[c.upperRow] = string(line)
		}
		c.upper = strings.Join(lines, "\n")
	} else {
		c.story = latest(c.story+s, maxScrollbackBytes)
	}
	return nil
}

func (c *Modern) UpdateStatus(status zmachine.Status) error {
	c.status = status
	return nil
}

func (c *Modern) SplitWindow(lines int) error {
	c.split = lines
	if c.version <= 3 {
		c.upper = ""
		c.upperRow, c.upperCol = 0, 0
	}
	return nil
}

func (c *Modern) SetWindow(window int) error {
	c.window = window
	if window == 1 {
		c.upperRow, c.upperCol = 0, 0
	}
	return nil
}

func (c *Modern) ScreenSize() (int, int) {
	rows, cols := sizeOf(c.terminal)
	return max(1, rows-4), max(1, cols-1)
}

func (c *Modern) PlaceCursor(row, column int) error {
	if c.v6 {
		p := &c.panels[c.window]
		p.row, p.column = row, column
		return nil
	}
	if c.window == 1 {
		c.upperRow, c.upperCol = max(0, row-1), max(0, column-1)
	}
	return nil
}

func (c *Modern) EraseWindow(window int) error {
	if window <= 0 {
		c.story, c.scroll = "", 0
	}
	if window != 0 {
		c.upper, c.upperRow, c.upperCol = "", 0, 0
	}
	if c.v6 {
		for i := range c.panels {
			if window < 0 || window == i {
				c.panels[i].lines = nil
				c.panels[i].row, c.panels[i].column = 1, 1
			}
		}
		drawings := c.drawings[:0]
		for _, d := range c.drawings {
			if window >= 0 && d.window != window {
				drawings = append(drawings, d)
			}
		}
		c.drawings = drawings
	}
	return nil
}

func (c *Modern) EraseLine() error {
	if c.window == 1 {
		lines := strings.Split(c.upper, "\n")
		if c.upperRow < len(lines) {
			lines[c.upperRow] = clip(lines[c.upperRow], c.upperCol)
			c.upper = strings.Join(lines, "\n")
		}
	}
	return nil
}

func (c *Modern) ReadKey() (rune, error) {
	return c.readKey(time.Time{})
}

func (c *Modern) ReadKeyTimeout(interval time.Duration) (rune, error) {
	return c.readKey(time.Now().Add(interval))
}

func (c *Modern) readKey(deadline time.Time) (rune, error) {
	if err := c.render(" ", nil, 0); err != nil {
		return 0, err
	}
	if err := c.awaitInput(deadline); err != nil {
		return 0, err
	}
	r, _, err := c.input.ReadRune()
	if err != nil {
		return 0, err
	}
	if r == 3 || r == 4 {
		return 0, io.EOF
	}
	if r == 27 {
		key, err := c.escapeKey()
		if err != nil {
			return 0, err
		}
		if code := zsciiKey(key); code != 0 {
			return rune(code), nil
		}
	}
	return r, nil
}

func (c *Modern) PlaySound(operands []uint16) error {
	if len(operands) == 0 || operands[0] == 1 || operands[0] == 2 {
		_, err := io.WriteString(c.terminal, "\a")
		return err
	}
	return nil
}

func (c *Modern) ReportGameError(err error) {
	_ = c.WriteText("\n" + printable(err.Error()) + "\n")
}

func (c *Modern) ReadLine() (string, error) {
	return c.readCommand(time.Time{})
}

func (c *Modern) ReadLineTimeout(interval time.Duration) (string, error) {
	return c.readCommand(time.Now().Add(interval))
}

func (c *Modern) ReadCommand(request zmachine.LineRequest, interval time.Duration) (string, uint16, error) {
	var deadline time.Time
	if interval > 0 {
		deadline = time.Now().Add(interval)
	}
	if !c.pendingEdit {
		c.pending = []rune(request.Initial)
		c.pendingAt = len(c.pending)
	}
	c.terminators, c.terminator, c.inputLimit = request.Terminators, 13, request.Limit
	defer func() { c.terminators, c.inputLimit = nil, 0 }()
	line, err := c.readCommand(deadline)
	return line, c.terminator, err
}

func (c *Modern) DiscardTimedInput() {
	c.pending, c.pendingAt = nil, 0
	c.pendingEdit = false
}

func (c *Modern) readCommand(deadline time.Time) (string, error) {
	line, err := c.readEditedLineUntil("> ", true, deadline)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(line) == ":undo" {
		return "", zmachine.ErrUndoRequested
	}
	// The story normally printed its own prompt immediately before input.
	if !strings.HasSuffix(c.story, ">") && !strings.HasSuffix(c.story, "> ") {
		c.story = latest(c.story+"\n> ", maxScrollbackBytes)
	}
	c.story = latest(c.story+line+"\n", maxScrollbackBytes)
	return line, nil
}

func (c *Modern) SaveGame(data []byte) error {
	path, err := c.modernSavePath("Save")
	if err != nil {
		return err
	}
	return savefile.Write(path, data)
}

func (c *Modern) LoadGame() ([]byte, error) {
	path, err := c.modernSavePath("Restore")
	if err != nil {
		return nil, err
	}
	return savefile.Read(path)
}

func (c *Modern) modernSavePath(action string) (string, error) {
	return c.selectSavePath(action, true, func(label string) (string, error) {
		return c.readEditedLine(label, false)
	})
}

func (c *Modern) readEditedLine(label string, remember bool) (string, error) {
	return c.readEditedLineUntil(label, remember, time.Time{})
}

func (c *Modern) awaitInput(deadline time.Time) error {
	if deadline.IsZero() || c.input.Buffered() > 0 {
		return nil
	}
	ready, err := readable(c.keyboard, deadline)
	if err != nil {
		return err
	}
	if !ready {
		return zmachine.ErrInputTimeout
	}
	return nil
}

func (c *Modern) readEditedLineUntil(label string, remember bool, deadline time.Time) (string, error) {
	var line []rune
	at, history := 0, len(c.history)
	var storyScroll int
	defer func() {
		if c.guideText != "" {
			c.guideText = ""
			c.scroll = 0
		}
	}()
	if remember {
		line, at = c.pending, c.pendingAt
		c.DiscardTimedInput()
	}
	saved := ""
	for {
		if err := c.render(label, line, at); err != nil {
			return "", err
		}
		if err := c.awaitInput(deadline); err != nil {
			if remember {
				c.pending, c.pendingAt = line, at
				c.pendingEdit = true
			}
			return "", err
		}
		r, _, err := c.input.ReadRune()
		if err != nil {
			return "", err
		}
		switch r {
		case '\r', '\n':
			text := string(line)
			if remember && guide.IsCommand(text) {
				if c.guideText == "" {
					storyScroll = c.scroll
				}
				c.guideText = c.Guide.Text()
				c.scroll = len(c.guideText)
				line, at = nil, 0
				history, saved = len(c.history), ""
				continue
			}
			if remember && text != "" && (len(c.history) == 0 || text != c.history[len(c.history)-1]) {
				c.history = append(c.history, text)
				if len(c.history) > 200 {
					c.history = c.history[1:]
				}
			}
			c.scroll = 0
			return text, nil
		case 3:
			return "", io.EOF
		case 4:
			if len(line) == 0 {
				return "", io.EOF
			}
			if at < len(line) {
				line = append(line[:at], line[at+1:]...)
			}
		case 1:
			at = 0
		case 5:
			at = len(line)
		case 21:
			line, at = line[at:], 0
		case 8, 127:
			if at > 0 {
				line = append(line[:at-1], line[at:]...)
				at--
			}
		case 27:
			key, err := c.escapeKey()
			if err != nil {
				return "", err
			}
			if key == "" && c.guideText != "" {
				c.guideText = ""
				c.scroll = storyScroll
				continue
			}
			if code := zsciiKey(key); code != 0 &&
				(bytes.IndexByte(c.terminators, code) >= 0 || bytes.IndexByte(c.terminators, 255) >= 0) {
				c.terminator = uint16(code)
				c.scroll = 0
				return string(line), nil
			}
			switch key {
			case "A", "B":
				if !remember {
					continue
				}
				if history == len(c.history) {
					saved = string(line)
				}
				if key == "A" {
					history = max(0, history-1)
				} else {
					history = min(len(c.history), history+1)
				}
				if history == len(c.history) {
					line = []rune(saved)
				} else {
					line = []rune(c.history[history])
				}
				at = len(line)
			case "C":
				at = min(len(line), at+1)
			case "D":
				at = max(0, at-1)
			case "H", "1~":
				at = 0
			case "F", "4~":
				at = len(line)
			case "3~":
				if at < len(line) {
					line = append(line[:at], line[at+1:]...)
				}
			case "5~":
				rows, _ := sizeOf(c.terminal)
				c.scroll += max(1, rows-5)
			case "6~":
				rows, _ := sizeOf(c.terminal)
				c.scroll = max(0, c.scroll-max(1, rows-5))
			}
		default:
			limit := 4096
			if remember && c.inputLimit > 0 {
				limit = c.inputLimit
			}
			if unicode.IsPrint(r) && len(line) < limit {
				line = append(line, 0)
				copy(line[at+1:], line[at:])
				line[at] = r
				at++
			}
		}
	}
}

func zsciiKey(key string) byte {
	switch key {
	case "A":
		return 129
	case "B":
		return 130
	case "D":
		return 131
	case "C":
		return 132
	}
	for i, sequence := range [...]string{"P", "Q", "R", "S", "15~", "17~", "18~", "19~", "20~", "21~", "23~", "24~"} {
		if key == sequence {
			return byte(133 + i)
		}
	}
	return 0
}

func (c *Modern) escapeKey() (string, error) {
	deadline := time.Now().Add(100 * time.Millisecond)
	if err := c.awaitInput(deadline); err != nil {
		if err == zmachine.ErrInputTimeout {
			return "", nil
		}
		return "", err
	}
	first, err := c.input.ReadByte()
	if err != nil || (first != '[' && first != 'O') {
		return "", err
	}
	var sequence [8]byte
	for i := range sequence {
		if err := c.awaitInput(deadline); err != nil {
			if err == zmachine.ErrInputTimeout {
				return "", nil
			}
			return "", err
		}
		next, err := c.input.ReadByte()
		if err != nil {
			return "", err
		}
		sequence[i] = next
		if next >= '@' && next <= '~' {
			return string(sequence[:i+1]), nil
		}
	}
	return "", nil
}

func (c *Modern) render(label string, line []rune, cursor int) error {
	rows, cols := sizeOf(c.terminal)
	if rows < 5 || cols < 8 {
		_, err := fmt.Fprintf(c.terminal, "\x1b[H\x1b[J%s", clip(label+string(line), cols-1))
		return err
	}
	cols--
	var out strings.Builder
	out.WriteString("\x1b[?25l\x1b[H\x1b[J\x1b[1;36m")
	out.WriteString(clip(c.title, cols))
	out.WriteString("\x1b[0m\r\n")
	summary := ""
	if c.status.Location != "" {
		if c.status.Timed {
			summary = fmt.Sprintf("Time %02d:%02d", c.status.First, c.status.Second)
		} else {
			summary = fmt.Sprintf("Score %d  Moves %d", c.status.First, c.status.Second)
		}
	}
	status := clip(c.status.Location, max(0, cols-len(summary)-2))
	if summary != "" {
		status += "  " + summary
	}
	if c.guideText != "" {
		status = "Story Guide   Page Up / Page Down to scroll   Esc to close"
	}
	out.WriteString("\x1b[2m" + clip(status, cols) + "\x1b[0m\r\n")

	upperRows := 0
	reading := c.guideText
	if reading == "" {
		upperRows = min(c.split, rows-5)
		reading = c.story
	}
	if upperRows > 0 {
		upper := wrapLines(c.upper, cols)
		for i := 0; i < upperRows; i++ {
			if i < len(upper) {
				out.WriteString(upper[i])
			}
			out.WriteString("\r\n")
		}
	}
	available := rows - upperRows - 4
	lines := wrapLines(reading, cols)
	c.scroll = min(c.scroll, max(0, len(lines)-available))
	end := len(lines) - c.scroll
	start := max(0, end-available)
	for _, text := range lines[start:end] {
		out.WriteString(text)
		out.WriteString("\r\n")
	}
	if c.guideText == "" {
		c.drawGraphics(&out, rows, cols)
	}
	if label != "" {
		fmt.Fprintf(&out, "\x1b[%d;1H\x1b[2m%s\x1b[0m\x1b[%d;1H", rows-1, strings.Repeat("─", cols), rows)
		label = clip(label, max(1, cols/2))
		width := max(1, cols-len([]rune(label)))
		left := max(0, cursor-width+1)
		out.WriteString(label + clip(string(line[left:]), width))
		fmt.Fprintf(&out, "\x1b[%d;%dH\x1b[?25h", rows, len([]rune(label))+cursor-left+1)
	}
	_, err := io.WriteString(c.terminal, out.String())
	return err
}

func wrapLines(s string, width int) []string {
	var output []string
	for _, line := range strings.Split(s, "\n") {
		runes := []rune(line)
		for len(runes) > width {
			cut := width
			for i := cut; i > 0; i-- {
				if runes[i] == ' ' && i >= width/2 {
					cut = i
					break
				}
			}
			output = append(output, string(runes[:cut]))
			runes = runes[cut:]
			if len(runes) != 0 && runes[0] == ' ' {
				runes = runes[1:]
			}
		}
		output = append(output, string(runes))
	}
	return output
}

func latest(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	s = s[len(s)-limit:]
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[i+1:]
	}
	return s
}

func clip(s string, width int) string {
	runes := []rune(s)
	return string(runes[:min(len(runes), width)])
}

func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

func (c *Modern) auxiliaryPath(name string, prompt bool) (string, error) {
	if !prompt {
		return name, nil
	}
	line, err := c.readEditedLine("Data file ["+name+"] ", false)
	if err != nil {
		return "", err
	}
	if line = strings.TrimSpace(line); line == "" {
		return name, nil
	}
	return line, nil
}

func (c *Modern) SaveAuxiliary(name string, prompt bool, data []byte) error {
	path, err := c.auxiliaryPath(name, prompt)
	if err != nil {
		return err
	}
	return savefile.Write(path, data)
}

func (c *Modern) LoadAuxiliary(name string, prompt bool, limit int) ([]byte, error) {
	path, err := c.auxiliaryPath(name, prompt)
	if err != nil {
		return nil, err
	}
	return readAuxiliary(path, limit)
}
