// Package storyfile opens a raw story or a Blorb containing Z-code.
package storyfile

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"grotz/internal/blorb"
	"grotz/internal/story"
)

// Open loads a story and its optional graphics resources. An explicit resources
// path overrides bundled graphics and automatic discovery beside a raw story.
func Open(path, resources string) (*story.Image, *blorb.Archive, error) {
	return open(path, resources, nil)
}

// OpenWithResourceNotice opens a story and reports the graphics selection.
func OpenWithResourceNotice(path, resources string) (*story.Image, *blorb.Archive, string, error) {
	var report resourceDiscovery
	game, archive, err := open(path, resources, &report)
	if err != nil {
		return nil, nil, "", err
	}
	message := report.notice(path, game.Header())
	if len(report.choices) != 0 {
		message += " Use -resources to select one."
	}
	return game, archive, message, nil
}

// OpenWithoutGraphics loads only the executable, including from a bundled story.
func OpenWithoutGraphics(path string) (*story.Image, error) {
	game, _, err := loadStory(path, false)
	return game, err
}

// OpenForMetadata reads the executable and any bundled title independently of companions.
func OpenForMetadata(path string) (*story.Image, string, error) {
	game, archive, err := loadStory(path, false)
	if archive != nil {
		return game, archive.StoryTitle, err
	}
	return game, "", err
}

func loadStory(path string, withPictures bool) (*story.Image, *blorb.Archive, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()

	reader := bufio.NewReader(file)
	var executable io.Reader = reader
	var archive *blorb.Archive
	if magic, _ := reader.Peek(4); string(magic) == "FORM" {
		if withPictures {
			archive, err = blorb.Load(reader)
		} else {
			archive, err = blorb.LoadWithoutPictures(reader)
		}
		if err != nil {
			return nil, nil, fmt.Errorf("load %s: %w", path, err)
		}
		if len(archive.Executable) == 0 {
			return nil, nil, fmt.Errorf("%s contains no Z-code story", path)
		}
		executable = bytes.NewReader(archive.Executable)
	}
	image, err := story.Load(executable)
	if err != nil {
		return nil, nil, fmt.Errorf("load %s: %w", path, err)
	}
	return image, archive, nil
}

func open(path, resources string, report *resourceDiscovery) (*story.Image, *blorb.Archive, error) {
	image, archive, err := loadStory(path, true)
	if err != nil {
		return nil, nil, err
	}
	if resources != "" {
		pictures, err := os.Open(resources)
		if err != nil {
			return nil, nil, err
		}
		defer pictures.Close()
		if report != nil {
			report.name, report.explicit = filepath.Base(resources), true
			if info, err := pictures.Stat(); err == nil && info.Mode().IsRegular() {
				if id, err := blorb.ReadStoryID(pictures, info.Size()); err == nil && id != nil {
					if *id == storyID(image.Header()) {
						report.verified = true
					} else {
						report.mismatch = companionMismatch{name: report.name, id: *id}
					}
				}
			}
		}
		archive, err = blorb.Load(pictures)
		if err != nil {
			return nil, nil, fmt.Errorf("load %s: %w", resources, err)
		}
		if report != nil && archive.PictureCount() == 0 {
			report.problem = fmt.Sprintf("%s contains no pictures.", report.name)
			report.name, report.verified = "", false
		}
	} else if archive == nil {
		archive = findCompanion(path, image.Header(), report)
	} else if report != nil && archive.PictureCount() != 0 {
		report.name, report.bundled = filepath.Base(path), true
	}
	return image, archive, nil
}
