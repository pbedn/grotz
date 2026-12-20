package terminal

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"grotz/internal/compatibility"
	"grotz/internal/storyfile"
	"grotz/internal/zmachine"
)

type zorkZeroHost struct {
	*Modern
	keys  []rune
	lines []string
}

func (h *zorkZeroHost) ReadKey() (rune, error) {
	if len(h.keys) == 0 {
		return 0, io.EOF
	}
	key := h.keys[0]
	h.keys = h.keys[1:]
	return key, nil
}

func (h *zorkZeroHost) ReadCommand(zmachine.LineRequest, time.Duration) (string, uint16, error) {
	if len(h.lines) == 0 {
		return "", 0, io.EOF
	}
	line := h.lines[0]
	h.lines = h.lines[1:]
	return line, 13, nil
}

func TestZorkZeroGraphics(t *testing.T) {
	dir := os.Getenv("GROTZ_STORY_DIR")
	if dir == "" {
		t.Skip("set GROTZ_STORY_DIR to the supplied story fixture directory")
	}
	t.Run("companion", func(t *testing.T) {
		checkZorkZeroGraphics(t, filepath.Join(dir, "zork0-r393-s890714.z6"), filepath.Join(dir, "ZorkZero.blb"))
	})
	t.Run("bundled", func(t *testing.T) {
		checkZorkZeroGraphics(t, filepath.Join(dir, "zork0-r393-s890714-graphics.zblorb"), "")
	})
}

func checkZorkZeroGraphics(t *testing.T, path, resources string) {
	t.Helper()
	image, archive, err := storyfile.Open(path, resources)
	if errors.Is(err, os.ErrNotExist) {
		t.Skipf("Zork Zero fixture unavailable: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	// Use default terminal dimensions without taking over the test runner's TTY.
	sink, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	host := &zorkZeroHost{
		Modern: &Modern{terminal: sink},
		keys:   []rune{'n', '\n', '\n'},
		lines:  []string{"look"},
	}
	host.UseVersion(image.Header().Version, archive)
	vm := compatibility.NewMachine(image)
	vm.SetHost(host)
	if err := vm.Run(1_000_000); !errors.Is(err, io.EOF) {
		t.Fatalf("expected the next input prompt, got %v", err)
	}
	if len(host.lines) != 0 {
		t.Fatal("story did not read the look command")
	}
	var screen strings.Builder
	host.drawGraphics(&screen, 24, 80)
	if !strings.Contains(screen.String(), "\x1b[38;2;") {
		t.Fatal("expected rendered picture cells from the Blorb archive")
	}
	if !strings.Contains(screen.String(), "Banquet Hall") {
		t.Fatal("expected the Banquet Hall in the rendered status window")
	}
}
