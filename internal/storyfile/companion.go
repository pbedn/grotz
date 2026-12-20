package storyfile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"grotz/internal/blorb"
	"grotz/internal/story"
)

type companionMismatch struct {
	name string
	id   blorb.StoryID
}

type resourceDiscovery struct {
	name     string
	verified bool
	explicit bool
	bundled  bool
	mismatch companionMismatch
	problem  string
	choices  []string
}

type companions struct {
	archive *blorb.Archive
	names   []string
}

func (group *companions) add(name string, archive *blorb.Archive) {
	if group.archive == nil {
		group.archive = archive
	}
	group.names = append(group.names, name)
}

func findCompanion(path string, header story.Header, report *resourceDiscovery) *blorb.Archive {
	dir := filepath.Dir(path)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if report != nil {
			report.problem = fmt.Sprintf("Could not look for graphics beside the story. %v", err)
		}
		return nil
	}
	stem := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	want := storyID(header)
	var named, verified, fallback companions

	for _, entry := range entries {
		ext := filepath.Ext(entry.Name())
		switch strings.ToLower(ext) {
		case ".blb", ".blorb", ".zlb", ".zblorb":
		default:
			continue
		}
		name := entry.Name()
		sameStem := strings.EqualFold(stem, strings.TrimSuffix(name, ext))
		archive, id, err := readCompanion(filepath.Join(dir, name), want, sameStem)
		if report != nil {
			if sameStem && id != nil && *id != want && report.mismatch.name == "" {
				report.mismatch = companionMismatch{name: name, id: *id}
			}
			if err != nil && (sameStem || id != nil) && report.problem == "" {
				report.problem = fmt.Sprintf("Could not load graphics from %s. %v", name, err)
			}
		}
		if archive == nil {
			continue
		}
		switch {
		case id != nil && sameStem:
			named.add(name, archive)
		case id != nil:
			verified.add(name, archive)
		default:
			fallback.add(name, archive)
		}
	}

	for i, group := range []*companions{&named, &verified, &fallback} {
		switch len(group.names) {
		case 0:
			continue
		case 1:
			if report != nil {
				report.name, report.verified = group.names[0], i < 2
			}
			return group.archive
		default:
			if report != nil {
				report.choices = group.names
			}
			return nil
		}
	}
	return nil
}

func readCompanion(path string, want blorb.StoryID, allowNameMatch bool) (*blorb.Archive, *blorb.StoryID, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()

	id, err := blorb.ReadStoryID(file, info.Size())
	if err != nil {
		return nil, nil, err
	}
	if (id == nil && !allowNameMatch) || (id != nil && *id != want) {
		return nil, id, nil
	}
	archive, err := blorb.Load(file)
	if err != nil {
		return nil, id, err
	}
	if archive.PictureCount() == 0 || (id == nil && len(archive.Executable) != 0) {
		return nil, id, nil
	}
	return archive, id, nil
}

func (r resourceDiscovery) notice(path string, header story.Header) string {
	switch {
	case len(r.choices) != 0:
		return fmt.Sprintf("Several graphics archives match this story. %s", strings.Join(r.choices, ", "))
	case r.mismatch.name != "" && (r.name == "" || r.explicit):
		return r.mismatch.notice(path, header)
	case r.bundled:
		return fmt.Sprintf("Loaded graphics bundled in %s.", r.name)
	case r.verified:
		return fmt.Sprintf("Loaded verified graphics from %s.", r.name)
	case r.name != "" && r.explicit:
		return fmt.Sprintf("Loaded %s. The archive has no story identifier.", r.name)
	case r.name != "":
		return fmt.Sprintf("Loaded %s by filename. The archive has no story identifier.", r.name)
	default:
		return r.problem
	}
}

func (m companionMismatch) notice(path string, header story.Header) string {
	dir := filepath.Dir(path)
	if match := matchingStory(dir, header.Version, m.id); match != "" {
		return fmt.Sprintf("%s is for release %d. Open %s for graphics.", m.name, m.id.Release, match)
	}
	return fmt.Sprintf("%s is for release %d (%s). This story is release %d (%s).",
		m.name, m.id.Release, m.id.Serial[:], header.Release, header.Serial[:])
}

// matchingStory resolves the companion's identifier against nearby story
// files, including those whose filenames don't include a release number.
func matchingStory(dir string, version byte, id blorb.StoryID) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	extension := fmt.Sprintf(".z%d", version)
	for _, entry := range entries {
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != extension && ext != ".dat" {
			continue
		}
		if !entry.Type().IsRegular() {
			continue
		}
		file, err := os.Open(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		image, err := story.Load(file)
		file.Close()
		if err != nil {
			continue
		}
		h := image.Header()
		if h.Version == version && storyID(h) == id {
			return entry.Name()
		}
	}
	return ""
}

func storyID(header story.Header) blorb.StoryID {
	return blorb.StoryID{Release: header.Release, Serial: header.Serial, Checksum: header.Checksum}
}
