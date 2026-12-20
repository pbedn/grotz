package storyfile

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"grotz/internal/blorb"
	"grotz/internal/fon"
	"grotz/internal/mg1"
	"grotz/internal/story"
)

// Presentation contains optional title artwork and character graphics.
type Presentation struct {
	Title          image.Image
	Font           *fon.Font
	Notice         string
	ChooseGraphics bool
}

// OpenWithPresentation opens a story for a frontend that can use image and
// bitmap font assets. Blorb remains the preferred source of title artwork.
func OpenWithPresentation(path, resources string) (*story.Image, *blorb.Archive, Presentation, error) {
	var media Presentation
	var graphicsOverride, fontOverride string
	switch strings.ToLower(filepath.Ext(resources)) {
	case ".mg1":
		graphicsOverride = resources
		resources = ""
	case ".fon":
		fontOverride = resources
		resources = ""
	}
	var report resourceDiscovery
	game, archive, err := open(path, resources, &report)
	if err != nil {
		return nil, nil, media, err
	}
	header := game.Header()
	if graphicsOverride == "" {
		media.Notice = report.notice(path, header)
		media.ChooseGraphics = len(report.choices) != 0
	}

	if graphicsOverride != "" {
		media.Title, err = readTitleMG1(graphicsOverride)
		if err != nil {
			return nil, nil, media, fmt.Errorf("load %s: %w", graphicsOverride, err)
		}
		media.Notice = fmt.Sprintf("Loaded title artwork from %s.", filepath.Base(graphicsOverride))
	} else {
		// V6 can use a sole numbered picture during play. Its cover
		// therefore needs to be identified by the Blorb frontispiece.
		media.Title = blorbTitle(archive, header.Version != 6)
		if header.Version != 6 && media.Title == nil {
			if file := sibling(path, ".mg1"); file != "" {
				media.Title, err = readTitleMG1(file)
				if err != nil {
					media.Notice = appendNotice(media.Notice, fmt.Sprintf("Could not load %s. %v", filepath.Base(file), err))
				} else {
					media.Notice = appendNotice(media.Notice, fmt.Sprintf("Loaded title artwork from %s.", filepath.Base(file)))
				}
			}
		}
	}
	fontPath := fontOverride
	if fontPath == "" {
		fontPath = sibling(path, ".fon")
	}
	if fontPath != "" {
		media.Font, err = readFont(fontPath)
		if err != nil {
			if fontOverride != "" {
				return nil, nil, media, fmt.Errorf("load %s: %w", fontPath, err)
			}
			media.Notice = appendNotice(media.Notice, fmt.Sprintf("Could not load %s. %v", filepath.Base(fontPath), err))
		} else {
			media.Notice = appendNotice(media.Notice, fmt.Sprintf("Loaded bitmap font from %s.", filepath.Base(fontPath)))
		}
	}
	if media.Notice == "" && archive == nil && header.Version == 6 {
		media.Notice = "No matching graphics archive found. Playing in text mode."
	}

	return game, archive, media, nil
}

func appendNotice(first, second string) string {
	if first == "" {
		return second
	}
	return first + " " + second
}

func blorbTitle(archive *blorb.Archive, allowSolePicture bool) image.Image {
	if archive == nil {
		return nil
	}
	var picture blorb.Picture
	var ok bool
	if archive.Frontispiece != 0 {
		picture, ok = archive.Picture(archive.Frontispiece)
	} else if allowSolePicture && len(archive.Executable) == 0 {
		picture, ok = archive.OnlyPicture()
	}
	if !ok {
		return nil
	}
	pixels, _ := picture.Image()
	return pixels
}

func sibling(path, extension string) string {
	dir := filepath.Dir(path)
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(entry.Name(), stem+extension) {
			return filepath.Join(dir, entry.Name())
		}
	}
	return ""
}

func readTitleMG1(path string) (image.Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return mg1.Picture(file, 1)
}

func readFont(path string) (*fon.Font, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return fon.Load(file, 13)
}
