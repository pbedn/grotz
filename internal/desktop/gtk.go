//go:build gnome && linux && cgo

package desktop

/*
#cgo pkg-config: gtk4 libadwaita-1 pango pangocairo cairo
#include <stdlib.h>
#include "gui.h"
*/
import "C"

import (
	"context"
	_ "embed"
	"fmt"
	"image"
	"image/draw"
	"path/filepath"
	"runtime"
	"runtime/cgo"
	"slices"
	"strings"
	"unsafe"

	"grotz/internal/appinfo"
	"grotz/internal/blorb"
	"grotz/internal/guide"
	"grotz/internal/story"
	"grotz/internal/storyfile"
)

//go:generate glib-compile-resources --sourcedir=../../packaging/flatpak --target=app.gresource app-resources.xml
//go:embed app.gresource
var appResources []byte

type window struct {
	path, resources, save string
	undo                  int
	session               *session
	current               recentStory
	graphics              bool
	cover                 *loadedStory
	pendingOpen           *loadedStory
	details               storyDetails
	metadataSource        guide.Source
	metadataLibrary       guide.Library
	metadataDialog        metadataDialog
	recentPath            string
	recent                []recentStory
	recentContext         context.Context
	recentLabels          map[recentStory]string
	recentUpdates         <-chan recentStory
	recentLookup          recentStory
}

type loadedStory struct {
	path, resources string
	graphics        bool
	game            *story.Image
	archive         *blorb.Archive
	media           storyfile.Presentation
}

func Run(path, resources, save string, undo int) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	recentContext, cancelRecent := context.WithCancel(context.Background())
	defer cancelRecent()
	w := &window{path: path, resources: resources, save: save, undo: undo, graphics: true, metadataLibrary: guide.NewLibrary()}
	w.recentContext = recentContext
	w.recentLabels = make(map[recentStory]string)
	handle := cgo.NewHandle(w)
	defer handle.Delete()
	version := C.CString(appinfo.Version)
	defer C.free(unsafe.Pointer(version))
	code := C.grotz_run(C.uintptr_t(handle), version,
		(*C.uchar)(unsafe.Pointer(&appResources[0])), C.size_t(len(appResources)))
	w.metadataDialog.close()
	w.stop()
	if code == 1 {
		return fmt.Errorf("could not initialize GTK on a graphical display")
	}
	if code != 0 {
		return fmt.Errorf("could not start the GNOME desktop (exit status %d)", code)
	}
	return nil
}

func (w *window) stop() {
	if w.session != nil {
		w.session.cancel()
		<-w.session.done
		w.session = nil
	}
}

func (w *window) unload(ui *C.GrotzWindow) {
	C.grotz_close_story_information(ui)
	w.stop()
	w.current = recentStory{}
	w.cover = nil
	w.pendingOpen = nil
	w.details = storyDetails{}
	w.metadataSource = guide.Source{}
	C.grotz_reset(ui, nil)
}

//export grotzCloseStory
func grotzCloseStory(handle C.uintptr_t, ui *C.GrotzWindow) {
	cgo.Handle(handle).Value().(*window).unload(ui)
}

func (w *window) open(ui *C.GrotzWindow, path, resources string, graphics, confirmReplacement bool) bool {
	if w.pendingOpen != nil {
		return false
	}
	path, err := filepath.Abs(path)
	if err == nil && resources != "" {
		resources, err = filepath.Abs(resources)
	}
	if err != nil {
		showError(ui, err.Error())
		return false
	}
	next := &loadedStory{path: path, resources: resources, graphics: graphics}
	if graphics {
		next.game, next.archive, next.media, err = storyfile.OpenWithPresentation(path, resources)
	} else {
		next.game, err = storyfile.OpenWithoutGraphics(path)
		next.media.Notice = "Graphics are turned off."
	}
	if err != nil {
		showError(ui, err.Error())
		return false
	}
	if confirmReplacement && w.session != nil {
		w.pendingOpen = next
		if C.grotz_confirm_open_story(ui) == 0 {
			w.pendingOpen = nil
		}
		return false
	}
	w.startStory(ui, next)
	return true
}

//export grotzOpenStoryResponse
func grotzOpenStoryResponse(handle C.uintptr_t, ui *C.GrotzWindow, accepted C.int) {
	w := cgo.Handle(handle).Value().(*window)
	next := w.pendingOpen
	w.pendingOpen = nil
	if accepted != 0 && next != nil {
		w.startStory(ui, next)
	}
}

func (w *window) startStory(ui *C.GrotzWindow, next *loadedStory) {
	C.grotz_close_story_information(ui)
	w.stop()
	w.graphics = next.graphics
	w.cover = nil
	w.details = describeStory(next.path, next.game, next.archive, next.media)
	catalog := guide.Lookup(next.game.Header())
	w.metadataSource = catalog.Online(next.game)
	entry := recentStory{Path: next.path, Resources: next.resources}
	titleFromStory := catalog.StoryTitle()
	if next.archive != nil && next.archive.StoryTitle != "" {
		titleFromStory = next.archive.StoryTitle
	}
	entry = entry.withStory(next.game.Header(), titleFromStory)
	w.current = entry
	title := w.recentLabel(entry)
	cString(title, func(text *C.char) { C.grotz_reset(ui, text) })
	media := next.media
	if media.Title != nil {
		w.cover = next
		bounds := media.Title.Bounds()
		pixels := image.NewNRGBA(bounds.Sub(bounds.Min))
		draw.Draw(pixels, pixels.Bounds(), media.Title, bounds.Min, draw.Src)
		C.grotz_title_image(ui, C.int(bounds.Dx()), C.int(bounds.Dy()), (*C.uchar)(unsafe.Pointer(&pixels.Pix[0])))
	} else {
		w.session = startSession(next.game, next.archive, media.Font, w.save, w.undo)
	}
	if media.Notice != "" {
		cString(strings.ToValidUTF8(media.Notice, "�"), func(message *C.char) {
			C.grotz_resource_notice(ui, message, C.int(boolInt(media.ChooseGraphics)))
		})
	}
	if w.recentPath != "" {
		stories, err := rememberRecentStory(w.recentPath, entry)
		if err != nil {
			showError(ui, "Could not save recent stories. "+err.Error())
		}
		if stories != nil {
			w.recent = stories
			w.showRecent(ui)
		}
	}
}

func (w *window) recentLabel(entry recentStory) string {
	title := w.recentLabels[entry]
	if title == "" {
		title = recentTitleLine(entry)
	}
	return strings.ToValidUTF8(title, "�")
}

func (w *window) showRecent(ui *C.GrotzWindow) {
	for entry := range w.recentLabels {
		if !slices.Contains(w.recent, entry) {
			delete(w.recentLabels, entry)
		}
	}
	C.grotz_recent_clear(ui)
	for _, entry := range w.recent {
		cString(w.recentLabel(entry), func(text *C.char) {
			cString(entry.Path, func(path *C.char) {
				C.grotz_recent_add(ui, text, path)
			})
		})
	}
}

func (w *window) pollRecent(ui *C.GrotzWindow) {
	if w.recentUpdates != nil {
		select {
		case details, ok := <-w.recentUpdates:
			if ok {
				if index := slices.Index(w.recent, w.recentLookup); index >= 0 {
					w.recentLabels[w.recentLookup] = recentTitleLine(details)
					cString(w.recentLabel(w.recentLookup), func(text *C.char) {
						C.grotz_recent_title(ui, C.uint32_t(index), text)
						if w.current == w.recentLookup {
							C.grotz_story_title(ui, text)
						}
					})
				}
				return
			}
			w.recentUpdates = nil
		default:
			return
		}
	}

	for _, entry := range w.recent {
		if _, checked := w.recentLabels[entry]; checked {
			continue
		}
		w.recentLabels[entry] = recentTitleLine(entry)
		updates := make(chan recentStory, 2)
		w.recentLookup, w.recentUpdates = entry, updates
		go func(entry recentStory) {
			defer close(updates)
			resolveRecentStory(w.recentContext, w.metadataLibrary, entry, func(details recentStory) {
				updates <- details
			})
		}(entry)
		return
	}
}

//export grotzOpenRecent
func grotzOpenRecent(handle C.uintptr_t, ui *C.GrotzWindow, index C.uint32_t) {
	w := cgo.Handle(handle).Value().(*window)
	if uint64(index) < uint64(len(w.recent)) {
		entry := w.recent[int(index)]
		w.open(ui, entry.Path, entry.Resources, w.graphics, true)
	}
}

func showError(ui *C.GrotzWindow, message string) {
	cString(strings.ToValidUTF8(message, "�"), func(text *C.char) { C.grotz_error(ui, text) })
}

func cString(s string, use func(*C.char)) {
	value := C.CString(s)
	defer C.free(unsafe.Pointer(value))
	use(value)
}

//export grotzActivated
func grotzActivated(handle C.uintptr_t, ui *C.GrotzWindow) {
	w := cgo.Handle(handle).Value().(*window)
	path, err := recentStoriesPath()
	if err == nil {
		w.recentPath = path
		w.recent, err = loadRecentStories(path)
		w.showRecent(ui)
	}
	if err != nil {
		showError(ui, "Could not load recent stories. "+err.Error())
	}
	if w.path != "" {
		w.open(ui, w.path, w.resources, w.graphics, false)
	}
}

//export grotzStartPlaying
func grotzStartPlaying(handle C.uintptr_t) {
	w := cgo.Handle(handle).Value().(*window)
	if story := w.cover; story != nil {
		w.cover = nil
		w.session = startSession(story.game, story.archive, story.media.Font, w.save, w.undo)
	}
}

//export grotzReload
func grotzReload(handle C.uintptr_t, ui *C.GrotzWindow, graphics C.int) C.int {
	w := cgo.Handle(handle).Value().(*window)
	enabled := graphics != 0
	if w.current.Path == "" {
		w.graphics = enabled
		return 1
	}
	return C.int(boolInt(w.open(ui, w.current.Path, w.current.Resources, enabled, false)))
}

//export grotzShowStoryInfo
func grotzShowStoryInfo(handle C.uintptr_t, ui *C.GrotzWindow) {
	w := cgo.Handle(handle).Value().(*window)
	d := w.details
	if d.path == "" {
		return
	}
	path := C.CString(d.path)
	serial := C.CString(d.serial)
	checksum := C.CString(d.checksum)
	graphics := C.CString(d.graphics)
	resources := C.CString(strings.ToValidUTF8(d.resources, "�"))
	title := C.CString(strings.ToValidUTF8(w.current.Title, "�"))
	defer C.free(unsafe.Pointer(path))
	defer C.free(unsafe.Pointer(serial))
	defer C.free(unsafe.Pointer(checksum))
	defer C.free(unsafe.Pointer(graphics))
	defer C.free(unsafe.Pointer(resources))
	defer C.free(unsafe.Pointer(title))
	if C.grotz_story_information(ui, path, C.int(d.version), C.int(d.release), serial, checksum, graphics, resources, title) != 0 {
		w.loadStoryMetadata(ui)
	}
}

//export grotzFileChosen
func grotzFileChosen(handle C.uintptr_t, ui *C.GrotzWindow, choice C.int, id C.uint64_t, path *C.char) {
	w := cgo.Handle(handle).Value().(*window)
	name := C.GoString(path)
	switch choice {
	case C.GROTZ_OPEN:
		if name != "" {
			w.open(ui, name, "", w.graphics, true)
		}
	case C.GROTZ_RESOURCES:
		if name != "" && w.current.Path != "" && w.graphics {
			w.open(ui, w.current.Path, name, true, false)
		}
	default:
		w.reply(answer{id: uint64(id), text: name})
	}
}

func (w *window) reply(reply answer) {
	if w.session != nil {
		select {
		case w.session.answer <- reply:
		case <-w.session.done:
		default:
		}
	}
}

//export grotzSubmit
func grotzSubmit(handle C.uintptr_t, id C.uint64_t, value *C.char, key C.uint16_t) {
	w := cgo.Handle(handle).Value().(*window)
	w.reply(answer{id: uint64(id), text: C.GoString(value), key: uint16(key)})
}

func showFrame(ui *C.GrotzWindow, frame *screenFrame) {
	var pixels *C.uchar
	if frame.art != nil {
		pixels = (*C.uchar)(unsafe.Pointer(&frame.art.Pix[0]))
	}
	C.grotz_frame(ui, C.int(frame.width), C.int(frame.height), C.int(frame.cellW), C.int(frame.cellH),
		C.int(boolInt(frame.positioned)), C.int(boolInt(frame.resetArt)), pixels)
	if frame.glyphs != nil {
		C.grotz_glyphs(ui, C.int(frame.width), C.int(frame.height), C.int(frame.glyphWidth),
			(*C.uchar)(unsafe.Pointer(&frame.glyphs.Pix[0])))
	}
	for _, p := range frame.panels {
		cString(p.text, func(text *C.char) {
			C.grotz_panel(ui, C.int(p.rect.Min.X), C.int(p.rect.Min.Y),
				C.int(p.rect.Dx()), C.int(p.rect.Dy()), text)
		})
	}
	C.grotz_show_frame(ui)
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

//export grotzPoll
func grotzPoll(handle C.uintptr_t, ui *C.GrotzWindow) {
	w := cgo.Handle(handle).Value().(*window)
	w.pollStoryMetadata(ui)
	w.pollRecent(ui)
	if w.session == nil {
		return
	}
	for i := 0; i < cap(w.session.events); i++ {
		select {
		case e := <-w.session.events:
			switch e.kind {
			case storyText:
				cString(e.text, func(text *C.char) { C.grotz_append(ui, text, C.int(len(e.text))) })
			case bitmapText:
				cString(e.text, func(label *C.char) {
					bounds := e.bitmap.Bounds()
					C.grotz_bitmap_text(ui, C.int(bounds.Dx()), C.int(bounds.Dy()), (*C.uchar)(unsafe.Pointer(&e.bitmap.Pix[0])), label)
				})
			case statusText:
				cString(e.text, func(text *C.char) { C.grotz_status(ui, text) })
			case commandRequest:
				cString(e.text, func(text *C.char) {
					C.grotz_command(ui, C.uint64_t(e.id), text, C.int(e.limit), C.uint32_t(e.keys), C.int(boolInt(e.resume)),
						C.int(e.prompt.Min.X), C.int(e.prompt.Min.Y), C.int(e.prompt.Dx()), C.int(boolInt(e.timed)))
				})
			case keyRequest, moreRequest:
				C.grotz_key(ui, C.uint64_t(e.id), C.int(boolInt(e.kind == moreRequest)), C.int(boolInt(e.timed)))
			case discardInput:
				C.grotz_discard_input(ui)
			case screenChanged:
				showFrame(ui, e.frame)
			case clearStory:
				C.grotz_clear(ui)
			case saveRequest:
				cString(e.text, func(path *C.char) { C.grotz_choose(ui, C.GROTZ_SAVE, C.uint64_t(e.id), path) })
			case restoreRequest:
				cString(e.text, func(path *C.char) { C.grotz_choose(ui, C.GROTZ_RESTORE, C.uint64_t(e.id), path) })
			case gameError:
				showError(ui, e.text)
			case gameFinished:
				if e.failed {
					C.grotz_finished(ui)
				} else {
					w.unload(ui)
				}
				return
			}
		default:
			return
		}
	}
}
