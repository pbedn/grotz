package savefile

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"grotz/internal/story"
)

// StoryPath returns the default save path for the original story bytes.
func StoryPath(image *story.Image) (string, error) {
	if image == nil {
		return "", fmt.Errorf("no story loaded for the default save path")
	}
	root := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(root) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("locate user save directory: %w", err)
		}
		root = filepath.Join(home, ".local", "share")
	}

	// Identify the executable rather than the filename, container or header
	// alone so copies share saves and distinct builds stay separate.
	hash := sha256.New()
	if _, err := io.Copy(hash, io.NewSectionReader(image, 0, int64(image.Len()))); err != nil {
		return "", fmt.Errorf("identify story for saving: %w", err)
	}
	header := image.Header()
	serial := header.Serial
	for i, ch := range serial {
		if !(ch >= '0' && ch <= '9' || ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z') {
			serial[i] = '_'
		}
	}
	directory := fmt.Sprintf("z%d-r%d-s%s-%x", header.Version, header.Release, serial, hash.Sum(nil)[:12])
	return filepath.Join(root, "grotz", "saves", directory, "game.qzl"), nil
}

// PrepareDirectory creates the parent of a default save path on first use.
func PrepareDirectory(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create story save directory: %w", err)
	}
	return nil
}
