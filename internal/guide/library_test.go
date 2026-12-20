package guide

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"grotz/internal/story"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func testResponse(status int, contentType, body string) *http.Response {
	return &http.Response{
		Status:     http.StatusText(status),
		StatusCode: status,
		Header:     http.Header{"Content-Type": {contentType}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestIFDBFetchAndOfflineCache(t *testing.T) {
	const payload = `{
	  "identification": {"ifids": ["ZCODE-88-840726"]},
	  "bibliographic": {
	    "title":"Zork I", "author":"Marc Blank and Dave Lebling", "firstpublished":"1980",
	    "genre":"Fantasy", "description":"Hidden solution"
	  },
	  "ifdb":{"tuid":"0dbnusxunq7fw5ro", "link":"https://unexpected.example/"}
	}`
	image := testImage(t, "840726", "")
	source := (Guide{}).Online(image)
	calls := 0
	library := NewLibrary()
	library.cacheDir, library.cacheErr = t.TempDir(), nil
	library.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != "https://ifdb.org/viewgame?json&ifid=ZCODE-88-840726" {
			t.Errorf("unexpected request URL %s", req.URL)
		}
		if calls > 1 {
			return nil, errors.New("offline")
		}
		return testResponse(http.StatusOK, "application/json", payload), nil
	})
	if _, err := library.Cached(source); !errors.Is(err, os.ErrNotExist) || calls != 0 {
		t.Fatalf("reading uncached game details: err=%v requests=%d", err, calls)
	}
	doc, cacheErr, err := library.Fetch(context.Background(), source)
	if err != nil || cacheErr != nil {
		t.Fatalf("fetch failed: %v, cache error: %v", err, cacheErr)
	}
	if doc.Title != "Zork I" || !strings.Contains(doc.Text, "First published  1980") || !strings.Contains(doc.Text, "Marc Blank") ||
		strings.Contains(doc.Text, "Hidden solution") || doc.URL != ifdbPage+"?id=0dbnusxunq7fw5ro" {
		t.Fatalf("unexpected metadata: %+v", doc)
	}
	if _, _, err := library.Fetch(context.Background(), source); err == nil {
		t.Fatal("offline refresh unexpectedly succeeded")
	}
	cached, err := library.Cached(source)
	if err != nil || cached != doc || calls != 2 {
		t.Fatalf("offline cache read = %+v, %v, requests=%d", cached, err, calls)
	}
	if _, err := (Source{tuid: "another-tuid"}).parse([]byte(payload)); err == nil {
		t.Fatal("accepted metadata for an unrelated game")
	}
}

func TestIFDBInvalidRefreshKeepsValidCache(t *testing.T) {
	source := Lookup(testImage(t, "840726", "").Header()).Online(nil)
	library := NewLibrary()
	library.cacheDir, library.cacheErr = t.TempDir(), nil
	var response *http.Response
	library.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != ifdbPage+"?json&id=0dbnusxunq7fw5ro" {
			t.Errorf("unexpected request URL %s", req.URL)
		}
		return response, nil
	})
	response = testResponse(http.StatusOK, "application/json", `{"bibliographic":{"title":"Zork I"},"ifdb":{"tuid":"0dbnusxunq7fw5ro"}}`)
	doc, cacheErr, err := library.Fetch(context.Background(), source)
	if err != nil || cacheErr != nil || doc.Title != "Zork I" {
		t.Fatalf("metadata = %+v, fetch error = %v, cache error = %v", doc, err, cacheErr)
	}
	for _, body := range []string{
		"<html>error</html>",
		`{"bibliographic":{"title":"Another game"},"ifdb":{"tuid":"different"}}`,
		strings.Repeat("x", maxDownload+1),
	} {
		response = testResponse(http.StatusOK, "application/json", body)
		if _, _, err := library.Fetch(context.Background(), source); err == nil {
			t.Fatal("accepted invalid metadata")
		}
	}
	cached, err := library.Cached(source)
	if err != nil || cached != doc {
		t.Fatalf("cached metadata = %+v, err = %v", cached, err)
	}
}

func TestZcodeIFID(t *testing.T) {
	for _, tc := range []struct{ serial, branding, want string }{
		{"840726", "UUID://test-story//", "ZCODE-88-840726"},
		{"040205", "", "ZCODE-88-040205-A129"},
		{"991001", "", "ZCODE-88-991001-A129"},
		{"000000", "", "ZCODE-88-000000"},
		{"261210", "UUID://1974a053-7db0-4103-93a1-767c1382c0b7//", "1974A053-7DB0-4103-93A1-767C1382C0B7"},
	} {
		if got := zcodeIFID(testImage(t, tc.serial, tc.branding)); got != tc.want {
			t.Errorf("IFID for %s = %q, want %q", tc.serial, got, tc.want)
		}
	}
}

func testImage(t *testing.T, serial, branding string) *story.Image {
	t.Helper()
	data := make([]byte, 0x600)
	data[0] = 3
	for offset, value := range map[int]uint16{
		2: 88, 4: 0x400, 6: 0x400, 8: 0x380, 0xa: 0x100, 0xc: 0x180,
		0xe: 0x400, 0x18: 0x40, 0x1a: 0x300, 0x1c: 0xa129,
	} {
		binary.BigEndian.PutUint16(data[offset:], value)
	}
	copy(data[0x12:], serial)
	copy(data[0x500:], branding)
	image, err := story.Load(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return image
}
