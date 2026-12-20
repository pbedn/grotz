package terminal

import (
	"bytes"
	"strings"
	"testing"
)

func TestClassicHelpKeepsReadingTheSameStoryCommand(t *testing.T) {
	var output bytes.Buffer
	c := NewClassic(strings.NewReader(" :HELP \nhelp\n"), &output, Files{})
	command, err := c.ReadLine()
	if command != "help\n" || err != nil {
		t.Fatalf("story command = %q, err = %v", command, err)
	}
	if !strings.Contains(output.String(), "Getting Started") || !strings.Contains(output.String(), "INVENTORY") {
		t.Fatalf("missing guide in %q", output.String())
	}
}
