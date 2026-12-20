package guide

import (
	"strings"
	"testing"

	"grotz/internal/story"
)

func TestLookup(t *testing.T) {
	header := story.Header{Version: 6, Release: 393, Serial: [6]byte{'8', '9', '0', '7', '1', '4'}, Checksum: 0x791c}
	g := Lookup(header)
	if g.Title != "Zork Zero" || !strings.Contains(g.Text(), "MAP") || g.Manual == "" {
		t.Fatalf("unexpected Zork Zero guide: %+v", g)
	}

	for field, change := range map[string]func(*story.Header){
		"version":  func(h *story.Header) { h.Version = 5 },
		"release":  func(h *story.Header) { h.Release++ },
		"serial":   func(h *story.Header) { h.Serial[0] = '9' },
		"checksum": func(h *story.Header) { h.Checksum++ },
	} {
		t.Run(field, func(t *testing.T) {
			unknown := header
			change(&unknown)
			g = Lookup(unknown)
			if g.Title != "Getting Started" || !strings.Contains(g.Text(), "INVENTORY") || g.Extra != "" || g.Manual != "" {
				t.Fatalf("unexpected fallback guide: %+v", g)
			}
		})
	}
}
