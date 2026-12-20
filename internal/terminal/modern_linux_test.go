package terminal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModernHelpPreservesStoryViewAndHistory(t *testing.T) {
	screen := filepath.Join(t.TempDir(), "terminal")
	output, err := os.Create(screen)
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	c := &Modern{
		Classic:  NewClassic(strings.NewReader(":help\rhelp\r"), output, Files{}),
		terminal: output,
		story:    "Story prompt\n>",
	}
	command, err := c.ReadLine()
	if command != "help" || err != nil {
		t.Fatalf("story command = %q, err = %v", command, err)
	}
	if c.story != "Story prompt\n>help\n" || len(c.history) != 1 || c.history[0] != "help" || c.guideText != "" {
		t.Fatalf("story = %q, history = %q, guide = %q", c.story, c.history, c.guideText)
	}
	screenText, err := os.ReadFile(screen)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(screenText), "Getting Started") || !strings.Contains(string(screenText), "INVENTORY") {
		t.Fatal("terminal did not render the guide")
	}
}
