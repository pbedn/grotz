package zmachine

import (
	"os"
	"strings"
	"testing"

	"grotz/internal/story"
)

func TestPlayZorkIRelease88(t *testing.T) {
	path := os.Getenv("GROTZ_ZORK1")
	if path == "" {
		t.Skip("set GROTZ_ZORK1 to a local Zork I release 88 / 840726 story")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	image, err := story.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if h := image.Header(); h.Release != 88 || string(h.Serial[:]) != "840726" {
		t.Fatal("fixture is not Zork I release 88 / 840726")
	}
	host := &scriptedHost{lines: []string{"look", "open mailbox", "take leaflet", "inventory", "quit", "yes"}}
	m := New(image)
	m.SetHost(host)
	if err := m.Run(500000); err != nil {
		t.Fatalf("%v\noutput: %s", err, host.output.String())
	}
	if len(host.lines) != 0 {
		t.Fatalf("remaining commands: %v", host.lines)
	}
	output := strings.ToLower(host.output.String())
	for _, fragment := range []string{"west of house", "mailbox", "leaflet", "carrying"} {
		if !strings.Contains(output, fragment) {
			t.Errorf("missing %q in output: %s", fragment, output)
		}
	}
}
