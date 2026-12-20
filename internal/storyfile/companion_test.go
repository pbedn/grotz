package storyfile

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"grotz/internal/story"
)

func TestFindCompanion(t *testing.T) {
	header := story.Header{Release: 393, Serial: [6]byte{'8', '9', '0', '7', '1', '4'}, Checksum: 0x791c}
	identity := binary.BigEndian.AppendUint16(nil, header.Release)
	identity = append(identity, header.Serial[:]...)
	identity = binary.BigEndian.AppendUint16(identity, header.Checksum)
	identity = append(identity, 0, 0, 0)
	different := append([]byte(nil), identity...)
	different[9]++

	for _, tc := range []struct {
		name      string
		archives  map[string][]byte
		wantWidth int
	}{
		{"verified different name", map[string][]byte{"ZorkZero.BLB": resourceBlorb(identity, 3)}, 3},
		{"same name without ID", map[string][]byte{"Story.zblorb": resourceBlorb(nil, 4)}, 4},
		{"wrong checksum at same name", map[string][]byte{"Story.blb": resourceBlorb(different, 4)}, 0},
		{"unidentified different name", map[string][]byte{"Other.blb": resourceBlorb(nil, 4)}, 0},
		{"verified companion preferred", map[string][]byte{
			"Story.blb": resourceBlorb(nil, 4), "ZorkZero.blb": resourceBlorb(identity, 3),
		}, 3},
		{"malformed companion skipped", map[string][]byte{"Story.blb": []byte("FORM malformed")}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, data := range tc.archives {
				if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			width := 0
			if archive := findCompanion(filepath.Join(dir, "story.z6"), header, nil); archive != nil {
				picture, _ := archive.Picture(1)
				width = picture.Width
			}
			if width != tc.wantWidth {
				t.Fatalf("picture width = %d, want %d", width, tc.wantWidth)
			}
		})
	}
}

func resourceBlorb(id []byte, width uint32) []byte {
	// The resource index points to a placeholder picture at byte 36.
	file := []byte("FORM\x00\x00\x00\x00IFRSRIdx\x00\x00\x00\x10\x00\x00\x00\x01Pict\x00\x00\x00\x01\x00\x00\x00\x24Rect\x00\x00\x00\x08")
	file = binary.BigEndian.AppendUint32(file, width)
	file = binary.BigEndian.AppendUint32(file, 2)
	if id != nil {
		file = append(file, "IFhd"...)
		file = binary.BigEndian.AppendUint32(file, uint32(len(id)))
		file = append(file, id...)
		if len(id)%2 != 0 {
			file = append(file, 0)
		}
	}
	binary.BigEndian.PutUint32(file[4:8], uint32(len(file)-8))
	return file
}

func TestAmbiguousCompanionRequiresChoice(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "story.z6")
	header := story.Header{Version: 6, Release: 10, Serial: [6]byte{'2', '6', '1', '2', '1', '0'}, Checksum: 123}
	id := binary.BigEndian.AppendUint16(nil, header.Release)
	id = append(id, header.Serial[:]...)
	id = binary.BigEndian.AppendUint16(id, header.Checksum)
	id = append(id, 0, 0, 0)
	for _, name := range []string{"Art-A.blb", "Art-B.blb"} {
		if err := os.WriteFile(filepath.Join(dir, name), resourceBlorb(id, 5), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var report resourceDiscovery
	if archive := findCompanion(path, header, &report); archive != nil || len(report.choices) != 2 {
		t.Fatalf("expected a choice between both verified archives, got %+v", report)
	}
	if err := os.WriteFile(filepath.Join(dir, "story.blb"), resourceBlorb(id, 8), 0600); err != nil {
		t.Fatal(err)
	}
	report = resourceDiscovery{}
	archive := findCompanion(path, header, &report)
	if archive == nil || !report.verified || report.name != "story.blb" || len(report.choices) != 0 {
		t.Fatalf("expected the verified same-name archive, got %+v", report)
	}
}

func TestCompanionExplainsAnUnverifiedOrBrokenFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "game.z5")
	file := filepath.Join(dir, "game.blb")
	header := story.Header{Version: 5}
	if err := os.WriteFile(file, resourceBlorb(nil, 4), 0600); err != nil {
		t.Fatal(err)
	}
	var report resourceDiscovery
	if archive := findCompanion(path, header, &report); archive == nil ||
		!strings.Contains(report.notice(path, header), "by filename") {
		t.Fatalf("expected disclosure of the unverified companion, got %+v", report)
	}
	if err := os.WriteFile(file, []byte("invalid Blorb"), 0600); err != nil {
		t.Fatal(err)
	}
	report = resourceDiscovery{}
	if archive := findCompanion(path, header, &report); archive != nil ||
		!strings.Contains(report.notice(path, header), "Could not load graphics from game.blb") {
		t.Fatalf("expected the broken companion to be reported, got %+v", report)
	}
}
