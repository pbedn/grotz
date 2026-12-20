//go:build gnome && linux && cgo

package desktop

/*
#include "gui.h"
*/
import "C"

import (
	"context"
	"runtime/cgo"
	"strings"

	"grotz/internal/guide"
)

type metadataDialog struct {
	cancel  context.CancelFunc
	results <-chan metadataResult
}

type metadataResult struct {
	document guide.Document
	cacheErr error
	err      error
}

func (d *metadataDialog) close() {
	if d.cancel != nil {
		d.cancel()
	}
	*d = metadataDialog{}
}

//export grotzCloseStoryInformation
func grotzCloseStoryInformation(handle C.uintptr_t) {
	cgo.Handle(handle).Value().(*window).metadataDialog.close()
}

func (w *window) loadStoryMetadata(ui *C.GrotzWindow) {
	source := w.metadataSource
	if !source.Available() {
		showStoryMetadata(ui, guide.Document{}, "No game details available.")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	results := make(chan metadataResult, 1)
	w.metadataDialog = metadataDialog{cancel: cancel, results: results}
	library := w.metadataLibrary
	go func() {
		document, err := library.Cached(source)
		if err == nil {
			results <- metadataResult{document: document}
			return
		}
		document, cacheErr, err := library.Fetch(ctx, source)
		results <- metadataResult{document, cacheErr, err}
	}()
}

func (w *window) pollStoryMetadata(ui *C.GrotzWindow) {
	select {
	case result := <-w.metadataDialog.results:
		w.metadataDialog.close()
		status := ""
		if result.err != nil {
			status = "Could not load game details. " + result.err.Error()
		} else if result.cacheErr != nil {
			status = "Could not cache game details for offline use. " + result.cacheErr.Error()
		}
		showStoryMetadata(ui, result.document, status)
	default:
	}
}

func showStoryMetadata(ui *C.GrotzWindow, document guide.Document, status string) {
	cString(document.Text, func(text *C.char) {
		cString(document.URL, func(url *C.char) {
			cString(strings.ToValidUTF8(status, "�"), func(message *C.char) {
				C.grotz_story_metadata(ui, text, url, message)
			})
		})
	})
}
