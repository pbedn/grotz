package zmachine

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"grotz/internal/story"
)

func TestVersion3AgainstFrotz(t *testing.T) {
	dir := os.Getenv("GROTZ_STORY_DIR")
	if dir == "" {
		t.Skip("set GROTZ_STORY_DIR to the supplied story fixture directory")
	}
	frotz, err := exec.LookPath("dfrotz")
	if err != nil {
		t.Skip("dfrotz is required for differential testing")
	}
	for _, name := range []string{"zork1-r88-s840726.z3", "zork2.z3", "Zork3.z3", "minizork.z3", "ENCHANTE.DAT"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name)
			file, err := os.Open(path)
			if os.IsNotExist(err) {
				t.Skip("fixture unavailable")
			}
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			image, err := story.Load(file)
			if err != nil {
				t.Fatal(err)
			}
			script := []string{"look", "quit", "yes"}
			if name == "zork1-r88-s840726.z3" {
				script = []string{"look", "open mailbox", "take leaflet", "north", "east",
					"open window", "enter window", "west", "take lamp", "turn on lamp", "inventory", "quit", "yes"}
			}

			host := &scriptedHost{lines: script}
			m := New(image)
			m.SetHost(host)
			if err := m.Run(500000); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, frotz, "-q", "-m", "-p", "-w", "200", path)
			cmd.Stdin = strings.NewReader(strings.Join(script, "\n") + "\n")
			ref, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("dfrotz: %v\n%s", err, ref)
			}

			want := normalizeFrotz(string(ref))
			got := normalizeStoryText(host.output.String())
			if got != want {
				t.Fatalf("Grotz output differs from Frotz\nGrotz: %s\nFrotz: %s", got, want)
			}
		})
	}
}

func normalizeFrotz(output string) string {
	status := regexp.MustCompile(`\s{3,}(Score:|Time:)`)
	var storyLines []string
	for _, line := range strings.Split(output, "\n") {
		if !status.MatchString(line) {
			storyLines = append(storyLines, line)
		}
	}
	return normalizeStoryText(strings.Join(storyLines, " "))
}

func normalizeStoryText(output string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(output, ">", " ")), " ")
}
