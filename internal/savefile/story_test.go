package savefile

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"testing"

	"grotz/internal/story"
)

func TestStoryPathUsesExecutableIdentity(t *testing.T) {
	data := make([]byte, 0x600)
	data[0] = 3
	for offset, value := range map[int]uint16{
		2: 88, 4: 0x400, 6: 0x400, 8: 0x380, 0xa: 0x100, 0xc: 0x180,
		0xe: 0x400, 0x18: 0x40, 0x1a: 0x300,
	} {
		binary.BigEndian.PutUint16(data[offset:], value)
	}
	copy(data[0x12:], "840726")

	pathFor := func(data []byte) string {
		t.Helper()
		image, err := story.Load(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		path, err := StoryPath(image)
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	first := pathFor(data)
	if filepath.Dir(filepath.Dir(first)) != filepath.Join(dataHome, "grotz", "saves") || filepath.Base(first) != "game.qzl" {
		t.Fatalf("unexpected default path %q", first)
	}
	if padded := pathFor(append(bytes.Clone(data), 0xaa)); padded != first {
		t.Errorf("padding changed the save path to %q", padded)
	}
	data[0x400] ^= 1
	if other := pathFor(data); other == first {
		t.Errorf("two distinct executables share %q", other)
	}
	data[0x400] ^= 1

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "relative")
	fallback := filepath.Join(home, ".local", "share", "grotz", "saves", filepath.Base(filepath.Dir(first)), "game.qzl")
	if got := pathFor(data); got != fallback {
		t.Errorf("relative XDG_DATA_HOME resolved to %q, want %q", got, fallback)
	}
}
