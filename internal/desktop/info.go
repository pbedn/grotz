package desktop

import (
	"fmt"
	"path/filepath"

	"grotz/internal/blorb"
	"grotz/internal/story"
	"grotz/internal/storyfile"
)

// Story details are captured at load time. Showing them never queries the
// running interpreter, even while the story is waiting for input.
type storyDetails struct {
	path, serial, checksum, graphics, resources string
	version                                     byte
	release                                     uint16
}

func describeStory(path string, image *story.Image, archive *blorb.Archive, media storyfile.Presentation) storyDetails {
	header := image.Header()
	if fullPath, err := filepath.Abs(path); err == nil {
		path = fullPath
	}

	serial := string(header.Serial[:])
	for _, b := range header.Serial {
		if b < 32 || b > 126 {
			serial = fmt.Sprintf("% X", header.Serial)
			break
		}
	}
	checksum := "Unavailable"
	switch image.ChecksumStatus() {
	case story.ChecksumMatch:
		checksum = fmt.Sprintf("%04X (verified)", header.Checksum)
	case story.ChecksumMismatch:
		checksum = fmt.Sprintf("%04X (mismatch)", header.Checksum)
	}

	graphics := "Text only"
	switch {
	case archive != nil && archive.PictureCount() == 1:
		graphics = "1 picture from Blorb"
	case archive != nil && archive.PictureCount() > 1:
		graphics = fmt.Sprintf("%d pictures from Blorb", archive.PictureCount())
	case media.Title != nil:
		graphics = "Title artwork"
	}
	if media.Font != nil {
		if graphics == "Text only" {
			graphics = "Bitmap character graphics"
		} else {
			graphics += " and a bitmap font"
		}
	}
	return storyDetails{
		path: path, version: header.Version, release: header.Release,
		serial: serial, checksum: checksum, graphics: graphics, resources: media.Notice,
	}
}
