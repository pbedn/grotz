package zmachine

import (
	"crypto/sha256"
	"io"
	"os"
	"testing"

	"grotz/internal/story"
)

func TestLoadZorkIRelease88(t *testing.T) {
	path := os.Getenv("GROTZ_ZORK1")
	if path == "" {
		t.Skip("set GROTZ_ZORK1 to a local Zork I release 88 / 840726 story")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	hash := sha256.New()
	image, err := story.Load(io.TeeReader(file, hash))
	if err != nil {
		t.Fatal(err)
	}
	// Include any disk padding in the fixture fingerprint.
	if _, err := io.Copy(hash, file); err != nil {
		t.Fatal(err)
	}
	t.Logf("fixture SHA-256 %x", hash.Sum(nil))

	// Values independently reported by the mojozork infodump.
	want := story.Header{
		Version: 3, Release: 88, Serial: [6]byte{'8', '4', '0', '7', '2', '6'},
		HighMemory: 0x4e37, InitialPC: 0x4f05, Dictionary: 0x3b21,
		Objects: 0x02b0, Globals: 0x2271, StaticMemory: 0x2e53,
		Abbreviations: 0x01f0, LengthWord: 0x14b8c / 2, Checksum: 0xa129,
	}
	h := image.Header()
	// Flags can differ between platform copies of the same release.
	h.Flags1, h.Flags2 = 0, 0
	if h != want {
		t.Fatalf("header = %+v, want %+v", h, want)
	}
	if image.Len() != 0x14b8c || image.ChecksumStatus() != story.ChecksumMatch {
		t.Fatalf("size = %#x, checksum status = %v", image.Len(), image.ChecksumStatus())
	}
	if _, err := newMemory(image).byteAt(h.InitialPC); err != nil {
		t.Fatalf("read at initial PC %#x: %v", h.InitialPC, err)
	}
}
