package zmachine

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"grotz/internal/story"
)

func TestSuppliedStoriesStart(t *testing.T) {
	dir := os.Getenv("GROTZ_STORY_DIR")
	if dir == "" {
		t.Skip("set GROTZ_STORY_DIR to the supplied story fixture directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		switch strings.ToLower(filepath.Ext(entry.Name())) {
		case ".dat", ".z3", ".z4", ".z5", ".z6", ".z8":
			t.Run(entry.Name(), func(t *testing.T) {
				file, err := os.Open(filepath.Join(dir, entry.Name()))
				if err != nil {
					t.Fatal(err)
				}
				defer file.Close()
				image, err := story.Load(file)
				if err != nil {
					t.Fatal(err)
				}
				host := &scriptedHost{}
				m := New(image)
				m.SetHost(host)
				if err := m.Run(1_000_000); !errors.Is(err, io.EOF) {
					t.Fatalf("V%d failed to reach initial input: %v", image.Header().Version, err)
				}
			})
		}
	}
}

func TestLaterStoryScenarios(t *testing.T) {
	dir := os.Getenv("GROTZ_STORY_DIR")
	if dir == "" {
		t.Skip("set GROTZ_STORY_DIR to the supplied story fixture directory")
	}
	for _, tc := range []struct {
		name string
		path string
		keys []string
		want string
	}{
		{"Trinity", "trinity-r12-s860926.z4", []string{" ", "look", "quit", "yes"}, "Flower Walk"},
		{"ZTUU", "ZTUU.z5", []string{"look", "inventory", "quit", "yes"}, "a brass lantern"},
		{"Hitchhiker", "HITCHHIK.DAT", []string{"look", "quit", "", "yes"}, "of a possible 400"},
		{"Beyond Zork", "beyondzork-r57-s871221.z5", []string{"begin", "", "", "", "look", "quit", "yes"}, "Hilltop"},
		{"Zork Zero", "zz.z6", []string{"n", "", "", "look", "quit", "y"}, "Banquet Hall"},
		{"One Room", "oneroom.z8", []string{"look", "quit", "yes"}, "Thanks for playing!"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file, err := os.Open(filepath.Join(dir, tc.path))
			if errors.Is(err, os.ErrNotExist) {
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
			host := &scriptedHost{lines: tc.keys}
			m := New(image)
			m.SetHost(host)
			if err := m.Run(1_000_000); err != nil && !errors.Is(err, io.EOF) {
				t.Fatal(err)
			}
			if host.output.Len() == 0 || !strings.Contains(host.output.String(), tc.want) {
				t.Fatalf("expected story output containing %q", tc.want)
			}
		})
	}
}
