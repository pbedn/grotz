package storyfile

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBeyondZorkPresentation(t *testing.T) {
	dir := os.Getenv("GROTZ_STORY_DIR")
	if dir == "" {
		t.Skip("set GROTZ_STORY_DIR to the supplied story fixture directory")
	}
	paths, err := filepath.Glob(filepath.Join(dir, "Beyond Zork*", "Beyondzo.dat"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Skip("Beyond Zork asset directory unavailable")
	}
	path := paths[0]
	_, archive, pngMedia, err := OpenWithPresentation(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if archive == nil || pngMedia.Title == nil || pngMedia.Title.Bounds() != image.Rect(0, 0, 320, 200) {
		t.Fatalf("automatic Blorb title unavailable: %v", pngMedia.Title)
	}
	if pngMedia.Font == nil || pngMedia.Font.Height != 13 || pngMedia.Font.Glyph('!') == nil {
		t.Fatalf("automatic FON missing the 13-pixel font or arrow glyph")
	}
	mg1 := sibling(path, ".mg1")
	if mg1 == "" {
		t.Fatal("MG1 fixture unavailable")
	}
	_, _, mcgaMedia, err := OpenWithPresentation(path, mg1)
	if err != nil {
		t.Fatal(err)
	}
	mcga, ok := mcgaMedia.Title.(*image.Paletted)
	if !ok || mcga.Bounds() != pngMedia.Title.Bounds() {
		t.Fatalf("explicit MG1 title has wrong format or dimensions: %T", mcgaMedia.Title)
	}
	// The Atari-derived Blorb export uses a different palette. Verify both
	// layouts by finding the dominant Blorb color for each MCGA index.
	var counts [16]map[[3]uint32]int
	for i := range counts {
		counts[i] = make(map[[3]uint32]int)
	}
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			r, g, b, _ := pngMedia.Title.At(x, y).RGBA()
			counts[mcga.ColorIndexAt(x, y)][[3]uint32{r, g, b}]++
		}
	}
	matchingLayout := 0
	for _, colors := range counts {
		dominant := 0
		for _, count := range colors {
			dominant = max(dominant, count)
		}
		matchingLayout += dominant
	}
	if matchingLayout < 63000 {
		t.Fatalf("only %d of 64000 MG1 pixels match the Blorb layout", matchingLayout)
	}

	fallbackDir := t.TempDir()
	rawStory := copyPresentationFixture(t, path, fallbackDir)
	copyPresentationFixture(t, mg1, fallbackDir)
	_, _, fallback, err := OpenWithPresentation(rawStory, "")
	if _, ok := fallback.Title.(*image.Paletted); err != nil || !ok {
		t.Fatalf("MG1 title was not picked automatically: title %T, error %v", fallback.Title, err)
	}
}

func copyPresentationFixture(t *testing.T, from, dir string) string {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(dir, filepath.Base(from))
	if err := os.WriteFile(to, data, 0600); err != nil {
		t.Fatal(err)
	}
	return to
}

func TestZorkZeroCompanionRelease(t *testing.T) {
	dir := os.Getenv("GROTZ_STORY_DIR")
	if dir == "" {
		t.Skip("set GROTZ_STORY_DIR to the supplied story fixture directory")
	}
	const matchingName = "zork0-r393-s890714.z6"
	matching := filepath.Join(dir, matchingName)
	wrongRelease := filepath.Join(dir, "ZorkZero.z6")
	pictures := filepath.Join(dir, "ZorkZero.blb")
	for _, path := range []string{matching, wrongRelease, pictures} {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			t.Skipf("fixture %s unavailable", path)
		}
	}
	isolated := t.TempDir()
	matching = copyPresentationFixture(t, matching, isolated)
	wrongRelease = copyPresentationFixture(t, wrongRelease, isolated)
	pictures = copyPresentationFixture(t, pictures, isolated)

	image, archive, media, err := OpenWithPresentation(wrongRelease, "")
	if err != nil {
		t.Fatal(err)
	}
	if image.Header().Release != 383 || archive != nil {
		t.Fatal("the mismatched archive must not replace the release 383 story or its resources")
	}
	if !strings.Contains(media.Notice, "ZorkZero.blb is for release 393") ||
		!strings.Contains(media.Notice, matchingName) {
		t.Fatalf("mismatch notice did not identify the matching story: %q", media.Notice)
	}
	_, archive, forced, err := OpenWithPresentation(wrongRelease, pictures)
	if err != nil || archive == nil || forced.Notice != media.Notice {
		t.Fatalf("explicit archive should still open with a mismatch notice: %q, %v", forced.Notice, err)
	}

	_, archive, media, err = OpenWithPresentation(matching, "")
	if err != nil || archive == nil || archive.PictureCount() == 0 || !strings.Contains(media.Notice, "Loaded verified graphics from ZorkZero.blb") {
		t.Fatalf("matching release did not open with pictures: %q, %v", media.Notice, err)
	}
}
