package desktop

import (
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"grotz/internal/storyfile"
)

func fixturesDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("GROTZ_STORY_DIR")
	if dir == "" {
		t.Skip("set GROTZ_STORY_DIR to the supplied story fixture directory")
	}
	return dir
}

func playFixture(t *testing.T, path, resources string, steps []string) []event {
	t.Helper()
	image, archive, media, err := storyfile.OpenWithPresentation(path, resources)
	if err != nil {
		t.Fatal(err)
	}
	s := startSession(image, archive, media.Font, "", 8)
	defer func() {
		s.cancel()
		<-s.done
	}()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	var events []event
	startupOnly := len(steps) == 0
	for {
		select {
		case e := <-s.events:
			switch e.kind {
			case gameError:
				t.Fatal(e.text)
			case gameFinished:
				if startupOnly {
					t.Fatal("story quit before its first input request")
				}
				if len(steps) != 0 {
					t.Fatalf("story quit with %d steps left", len(steps))
				}
				return append(events, e)
			case moreRequest:
				events = append(events, e)
				s.answer <- answer{id: e.id, key: 13}
			case commandRequest, keyRequest:
				events = append(events, e)
				if len(steps) == 0 {
					return events
				}
				key := uint16(13)
				if e.kind == keyRequest && steps[0] != "" {
					key = 0
				}
				s.answer <- answer{id: e.id, text: steps[0], key: key}
				steps = steps[1:]
			default:
				events = append(events, e)
			}
		case <-timer.C:
			t.Fatal("story did not reach input")
		}
	}
}

func TestZorkZeroCommandPromptFitsCanvas(t *testing.T) {
	path := filepath.Join(fixturesDir(t), "zork0-r393-s890714-graphics.zblorb")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Skip("bundled Zork Zero fixture unavailable")
	}
	var bounds image.Rectangle
	for _, e := range playFixture(t, path, "", []string{"n", "", "", "look"}) {
		if e.frame != nil && e.frame.positioned {
			bounds = image.Rect(0, 0, e.frame.width, e.frame.height)
		}
		if e.kind == commandRequest {
			if e.prompt.Empty() || !e.prompt.In(bounds) || e.prompt.Min == (image.Point{}) {
				t.Fatalf("command prompt %v is outside its expected position in %v", e.prompt, bounds)
			}
			return
		}
	}
	t.Fatal("story never requested a command")
}

func TestDesktopSuppliedStoriesStart(t *testing.T) {
	dir := fixturesDir(t)
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		switch strings.ToLower(filepath.Ext(entry.Name())) {
		case ".dat", ".z3", ".z4", ".z5", ".z6", ".z8", ".zblorb":
			name, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			t.Run(name, func(t *testing.T) {
				playFixture(t, path, "", nil)
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDesktopLaterStoryGameplay(t *testing.T) {
	dir := fixturesDir(t)
	for _, tc := range []struct {
		story, companion, want string
		steps                  []string
	}{
		{"trinity-r12-s860926.z4", "", "Flower Walk", []string{" ", "look"}},
		{"beyondzork-r57-s871221.z5", "", "Hilltop", []string{"begin", "", "", "", "look"}},
		{"zork0-r393-s890714.z6", "ZorkZero.blb", "Banquet Hall", []string{"n", "", "", "look"}},
		{"zork0-r393-s890714-graphics.zblorb", "", "Banquet Hall", []string{"n", "", "", "look"}},
		{"oneroom.z8", "", "Thanks for playing!", []string{"look", "quit", "yes"}},
	} {
		t.Run(tc.story, func(t *testing.T) {
			path := filepath.Join(dir, tc.story)
			for _, name := range []string{tc.story, tc.companion} {
				if name != "" {
					if _, err := os.Stat(filepath.Join(dir, name)); os.IsNotExist(err) {
						t.Skipf("fixture %s unavailable", name)
					}
				}
			}
			var output strings.Builder
			var picture, positionedText, composedProse bool
			resources := ""
			if tc.companion != "" {
				resources = filepath.Join(dir, tc.companion)
			}
			for _, e := range playFixture(t, path, resources, tc.steps) {
				if e.kind == storyText {
					output.WriteString(e.text)
				}
				if e.frame != nil {
					var proseInsideFrame bool
					for _, panel := range e.frame.panels {
						if e.frame.positioned && panel.rect.Min.X > 0 &&
							panel.rect.Max.X < e.frame.width && strings.Contains(panel.text, "hall is filled to capacity") {
							proseInsideFrame = true
						}
						if e.frame.width > 0 && strings.Contains(panel.text, tc.want) {
							positionedText = true
						}
						output.WriteString(panel.text)
					}
					if e.frame.art != nil {
						for i := 3; i < len(e.frame.art.Pix); i += 4 {
							if e.frame.art.Pix[i] != 0 {
								picture = true
								composedProse = composedProse || proseInsideFrame
								break
							}
						}
					}
				}
			}
			if !strings.Contains(output.String(), tc.want) {
				t.Fatalf("missing %q in story output: %s", tc.want, output.String())
			}
			if (tc.companion != "" || filepath.Ext(tc.story) == ".zblorb") && (!picture || !positionedText || !composedProse) {
				t.Fatalf("expected status and prose within the artwork frame, got artwork=%v status=%v prose=%v",
					picture, positionedText, composedProse)
			}
		})
	}
}

func TestBeyondZorkBitmapGraphics(t *testing.T) {
	dir := fixturesDir(t)
	matches, err := filepath.Glob(filepath.Join(dir, "Beyond Zork*", "Beyondzo.dat"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) == 0 {
		t.Skip("Beyond Zork sidecar fixtures unavailable")
	}
	path := matches[0]
	_, _, media, err := storyfile.OpenWithPresentation(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if media.Font == nil {
		t.Fatal("Beyond Zork did not load its bitmap font")
	}

	events := playFixture(t, path, "", []string{"begin", "", "", "", "look", "north", "look"})
	var output strings.Builder
	var drawn bool
	for _, e := range events {
		output.WriteString(e.text)
		bitmap := e.bitmap
		if e.frame != nil && e.frame.glyphs != nil {
			bitmap = e.frame.glyphs
		}
		if e.frame != nil {
			for _, panel := range e.frame.panels {
				output.WriteString(panel.text)
			}
		}
		if bitmap != nil {
			for _, alpha := range bitmap.Pix {
				if alpha != 0 {
					drawn = true
					break
				}
			}
		}
	}
	if !drawn || !strings.Contains(output.String(), "Hilltop") {
		t.Fatal("Beyond Zork should reach Hilltop and render in-game bitmap pixels")
	}
}

func TestZorkZeroShowsIllustratedOpeningBeforeScrolling(t *testing.T) {
	dir := fixturesDir(t)
	for _, tc := range []struct {
		story, companion string
	}{
		{"zork0-r393-s890714.z6", "ZorkZero.blb"},
		{"zork0-r393-s890714-graphics.zblorb", ""},
	} {
		t.Run(tc.story, func(t *testing.T) {
			var resources string
			for _, name := range []string{tc.story, tc.companion} {
				if name != "" {
					if _, err := os.Stat(filepath.Join(dir, name)); os.IsNotExist(err) {
						t.Skipf("fixture %s unavailable", name)
					}
				}
			}
			if tc.companion != "" {
				resources = filepath.Join(dir, tc.companion)
			}
			var frame *screenFrame
			for _, e := range playFixture(t, filepath.Join(dir, tc.story), resources, nil) {
				if e.frame != nil {
					frame = e.frame
				}
				if e.kind != moreRequest {
					continue
				}
				if frame == nil || frame.art == nil {
					t.Fatal("expected an illustrated page before the first scroll")
				}
				for _, panel := range frame.panels {
					if strings.HasPrefix(panel.text, "nother frantic day") {
						point := panel.rect.Min.Sub(image.Pt(20, -4))
						if frame.art.NRGBAAt(point.X, point.Y).A == 0 {
							t.Fatal("the first line must begin next to its illustrated initial")
						}
						return
					}
				}
				t.Fatal("the opening line disappeared before the page could be read")
			}
			t.Fatal("the opening page scrolled away without a continuation prompt")
		})
	}
}
