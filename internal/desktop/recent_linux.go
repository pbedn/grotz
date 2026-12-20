package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode"

	"grotz/internal/guide"
	"grotz/internal/savefile"
	"grotz/internal/story"
	"grotz/internal/storyfile"
)

const recentStoryLimit = 10

type recentStory struct {
	Path      string `json:"path"`
	Resources string `json:"resources,omitempty"`
	Title     string `json:"title,omitempty"`
	Version   string `json:"version,omitempty"`
}

var filenameRelease = regexp.MustCompile(`(?i)[ _-]+r(?:elease)?([0-9]+)(?:[ _-]+s[0-9]{6})?(?:[ _-]+graphics)?$`)

func recentTitleLine(entry recentStory) string {
	title, version := entry.Title, entry.Version
	base := filepath.Base(entry.Path)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if release := filenameRelease.FindStringSubmatchIndex(stem); release != nil {
		if version == "" {
			version = "Release " + stem[release[2]:release[3]]
		}
		stem = stem[:release[0]]
	}
	if title == "" {
		title = cleanRecentTitle(strings.NewReplacer("_", " ", "-", " ").Replace(stem))
		if title == "" {
			title = base
		}
	}
	if version == "" {
		if ext = strings.ToLower(ext); len(ext) == 3 && ext[1] == 'z' && ext[2] >= '1' && ext[2] <= '8' {
			version = "Z-machine V" + ext[2:]
		} else {
			version = "Unknown release"
		}
	}
	return title + " - " + version
}

func cleanRecentTitle(title string) string {
	title = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, title)
	return strings.Join(strings.Fields(title), " ")
}

func (entry recentStory) withStory(header story.Header, title string) recentStory {
	entry.Version = fmt.Sprintf("Release %d", header.Release)
	if header.Release == 0 {
		entry.Version = fmt.Sprintf("Z-machine V%d", header.Version)
	}
	entry.Title = cleanRecentTitle(title)
	return entry
}

// resolveRecentStory publishes the local identity first and then the cached or
// downloaded IFDB title. Only the story identifier is used in the request.
func resolveRecentStory(ctx context.Context, library guide.Library, entry recentStory, publish func(recentStory)) {
	info, err := os.Stat(entry.Path)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	image, title, err := storyfile.OpenForMetadata(entry.Path)
	if err != nil {
		return
	}
	catalog := guide.Lookup(image.Header())
	if title == "" {
		title = catalog.StoryTitle()
	}
	entry = entry.withStory(image.Header(), title)
	source := catalog.Online(image)
	doc, err := library.Cached(source)
	if err != nil {
		publish(entry)
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		doc, _, err = library.Fetch(ctx, source)
	}
	if err == nil && doc.Title != "" {
		entry.Title = doc.Title
		publish(entry)
	}
}

func recentStoriesPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "grotz", "recent-stories.json"), nil
}

func loadRecentStories(path string) ([]recentStory, error) {
	data, err := savefile.Read(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var stories []recentStory
	if err := json.Unmarshal(data, &stories); err != nil {
		return nil, err
	}
	return stories[:min(len(stories), recentStoryLimit)], nil
}

func rememberRecentStory(path string, entry recentStory) ([]recentStory, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	// Lock a separate file so atomic replacement leaves the lock in place.
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	previous, err := loadRecentStories(path)
	if err != nil {
		return nil, err
	}

	stories := []recentStory{entry}
	for _, story := range previous {
		if len(stories) == recentStoryLimit {
			break
		}
		if story.Path != entry.Path {
			stories = append(stories, story)
		}
	}
	data, err := json.MarshalIndent(stories, "", "  ")
	if err != nil {
		return nil, err
	}
	return stories, savefile.Write(path, data)
}
