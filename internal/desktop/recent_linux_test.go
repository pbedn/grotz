package desktop

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"grotz/internal/guide"
	"grotz/internal/story"
)

func TestRecentStoryTitleLine(t *testing.T) {
	filename := recentStory{Path: "/stories/zork0-r393-s890714-graphics.zblorb"}
	if got := recentTitleLine(filename); got != "zork0 - Release 393" {
		t.Errorf("filename fallback = %q", got)
	}
	header := story.Header{Version: 6, Release: 383}
	if got := recentTitleLine(filename.withStory(header, "Zork Zero")); got != "Zork Zero - Release 383" {
		t.Errorf("header and title = %q", got)
	}
	if got := recentTitleLine(recentStory{Path: "/stories/Glass House.z5"}); got != "Glass House - Z-machine V5" {
		t.Errorf("extension fallback = %q", got)
	}
}

func TestRecentStoryUsesBundledTitleOffline(t *testing.T) {
	dir := fixturesDir(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	entry := recentStory{Path: filepath.Join(dir, "zork0-r393-s890714-graphics.zblorb")}
	if _, err := os.Stat(entry.Path); os.IsNotExist(err) {
		t.Skip("bundled Zork Zero fixture unavailable")
	}
	var title string
	resolveRecentStory(ctx, guide.NewLibrary(), entry, func(details recentStory) {
		title = recentTitleLine(details)
	})
	if title != "Zork Zero: The Revenge of Megaboz - Release 393" {
		t.Errorf("offline title = %q", title)
	}
}

func TestRecentStoriesPersistInMostRecentOrder(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path, err := recentStoriesPath()
	if err != nil || path != filepath.Join(dir, "grotz", "recent-stories.json") {
		t.Fatalf("recent stories path = %q, error = %v", path, err)
	}
	var entries []recentStory
	for i := 0; i <= recentStoryLimit; i++ {
		entry := recentStory{Path: fmt.Sprintf("/stories/story-%d.z5", i)}
		if _, err := rememberRecentStory(path, entry); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, entry)
	}

	reopened := entries[1]
	reopened.Resources = "/stories/graphics.blb"
	if _, err := rememberRecentStory(path, reopened); err != nil {
		t.Fatal(err)
	}
	got, err := loadRecentStories(path)
	if err != nil {
		t.Fatal(err)
	}
	want := entries[2:]
	slices.Reverse(want)
	want = append([]recentStory{reopened}, want...)
	if !slices.Equal(got, want) {
		t.Fatalf("recent stories = %v, want %v", got, want)
	}
}

func TestRecentStoriesKeepConcurrentUpdates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recent-stories.json")
	var writers sync.WaitGroup
	for i := 0; i < recentStoryLimit; i++ {
		writers.Add(1)
		go func(i int) {
			defer writers.Done()
			entry := recentStory{Path: fmt.Sprintf("/stories/story-%d.z5", i)}
			if _, err := rememberRecentStory(path, entry); err != nil {
				t.Error(err)
			}
		}(i)
	}
	writers.Wait()
	got, err := loadRecentStories(path)
	if err != nil || len(got) != recentStoryLimit {
		t.Fatalf("latest list contains %d stories, error = %v", len(got), err)
	}
}
