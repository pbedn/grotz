package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"grotz/internal/storyfile"
)

func TestStoryInformationFromLoadedFixtures(t *testing.T) {
	dir := fixturesDir(t)
	for _, tt := range []struct {
		file, serial, checksum string
		version                byte
		release                uint16
	}{
		{"zork1-r88-s840726.z3", "840726", "A129 (verified)", 3, 88},
		{"zork0-r393-s890714.z6", "890714", "791C (verified)", 6, 393},
	} {
		t.Run(tt.file, func(t *testing.T) {
			path := filepath.Join(dir, tt.file)
			if _, err := os.Stat(path); os.IsNotExist(err) {
				t.Skip("story fixture unavailable")
			}
			game, archive, media, err := storyfile.OpenWithPresentation(path, "")
			if err != nil {
				t.Fatal(err)
			}
			d := describeStory(path, game, archive, media)
			if d.version != tt.version || d.release != tt.release || d.serial != tt.serial ||
				d.checksum != tt.checksum || !filepath.IsAbs(d.path) || filepath.Base(d.path) != tt.file {
				t.Fatalf("unexpected story information %+v", d)
			}
			if d.resources != media.Notice {
				t.Fatalf("resource status %q, want %q", d.resources, media.Notice)
			}
			if archive != nil && archive.PictureCount() != 0 {
				if !strings.Contains(d.graphics, "from Blorb") {
					t.Fatalf("expected the Blorb resource summary, got %q", d.graphics)
				}
			} else if d.graphics != "Text only" {
				t.Fatalf("expected text-only graphics status, got %q", d.graphics)
			}
		})
	}
}
