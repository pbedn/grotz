package guide

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"grotz/internal/savefile"
)

const maxDownload = 512 << 10

type Document struct {
	Title string
	Text  string
	URL   string
}

type Library struct {
	client   *http.Client
	cacheDir string
	cacheErr error
}

func NewLibrary() Library {
	dir, err := os.UserCacheDir()
	return Library{
		client: &http.Client{
			Timeout: 12 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 || req.URL.Scheme != "https" || req.URL.Host != via[0].URL.Host {
					return errors.New("unexpected download redirect")
				}
				return nil
			},
		},
		cacheDir: filepath.Join(dir, "grotz", "guides-v1"),
		cacheErr: err,
	}
}

func (l Library) cachePath(source Source) string {
	return filepath.Join(l.cacheDir, fmt.Sprintf("%x", sha256.Sum256([]byte(source.url))))
}

// Cached reads a previously validated response without contacting IFDB.
func (l Library) Cached(source Source) (Document, error) {
	if !source.Available() {
		return Document{}, os.ErrNotExist
	}
	if l.cacheErr != nil {
		return Document{}, l.cacheErr
	}
	file, err := os.Open(l.cachePath(source))
	if err != nil {
		return Document{}, err
	}
	defer file.Close()
	data, err := readDocument(file)
	if err != nil {
		return Document{}, err
	}
	return source.parse(data)
}

// Fetch downloads a document and replaces its cached copy after validation.
// A cache error is returned separately so the downloaded document can still be read.
func (l Library) Fetch(ctx context.Context, source Source) (doc Document, cacheErr, err error) {
	if !source.Available() {
		return Document{}, nil, errors.New("no online source is available")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source.url, nil)
	if err != nil {
		return Document{}, nil, err
	}
	req.Header.Set("User-Agent", "Grotz")
	resp, err := l.client.Do(req)
	if err != nil {
		return Document{}, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return Document{}, nil, errors.New("IFDB has no listing for this story")
	}
	if resp.StatusCode != http.StatusOK {
		return Document{}, nil, fmt.Errorf("download returned %s", resp.Status)
	}
	data, err := readDocument(resp.Body)
	if err != nil {
		return Document{}, nil, err
	}
	doc, err = source.parse(data)
	if err != nil {
		return Document{}, nil, err
	}
	if l.cacheErr != nil {
		return doc, l.cacheErr, nil
	}
	if err := os.MkdirAll(l.cacheDir, 0o700); err != nil {
		return doc, err, nil
	}
	return doc, savefile.Write(l.cachePath(source), data), nil
}

func readDocument(reader io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxDownload+1))
	if len(data) > maxDownload {
		return nil, errors.New("document exceeds the download size limit")
	}
	return data, err
}

var ifdbTUID = regexp.MustCompile(`^[a-z0-9]{1,32}$`)

func (s Source) parse(data []byte) (Document, error) {
	// Limit the displayed fields to bibliographic facts. Descriptions, reviews,
	// tags and download link titles can contain gameplay spoilers.
	var response struct {
		ErrorCode      string
		Identification struct{ IFIDs []string }
		Bibliographic  struct {
			Title          string
			Author         string
			FirstPublished string
			Genre          string
		}
		IFDB struct{ TUID string }
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return Document{}, errors.New("IFDB did not return valid game details")
	}
	if response.ErrorCode == "notFound" {
		return Document{}, errors.New("IFDB has no listing for this story")
	}
	if response.ErrorCode != "" {
		return Document{}, errors.New("IFDB could not retrieve the listing")
	}
	tuid := response.IFDB.TUID
	if !ifdbTUID.MatchString(tuid) || (s.tuid != "" && s.tuid != tuid) ||
		(s.ifid != "" && !slices.ContainsFunc(response.Identification.IFIDs, func(id string) bool { return strings.EqualFold(id, s.ifid) })) {
		return Document{}, errors.New("IFDB returned a listing that could not be matched to the story")
	}
	b := response.Bibliographic
	title := bibliographicValue(b.Title)
	if title == "" {
		return Document{}, errors.New("the IFDB listing has no title")
	}
	lines := []string{title}
	for _, field := range []struct{ label, value string }{
		{"Author", b.Author},
		{"First published", b.FirstPublished},
		{"Genre", b.Genre},
	} {
		if value := bibliographicValue(field.value); value != "" {
			lines = append(lines, field.label+"  "+value)
		}
	}
	return Document{Title: title, Text: strings.Join(lines, "\n"), URL: ifdbPage + "?id=" + tuid}, nil
}

func bibliographicValue(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}
