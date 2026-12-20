package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"grotz/internal/storyfile"
	"grotz/internal/zmachine"
)

func TestZorkDesktopSession(t *testing.T) {
	path := os.Getenv("GROTZ_ZORK1")
	if path == "" {
		t.Skip("set GROTZ_ZORK1 to Zork I release 88")
	}
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	image, archive, err := storyfile.Open(path, "")
	if err != nil {
		t.Fatal(err)
	}
	s := startSession(image, archive, nil, "", 8)
	t.Cleanup(func() {
		s.cancel()
		select {
		case <-s.done:
		case <-time.After(5 * time.Second):
			t.Error("desktop session did not stop after cancellation")
		}
	})

	transcript := &strings.Builder{}
	var pending event
	wait := func(kind eventKind) event {
		t.Helper()
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		for {
			select {
			case e := <-s.events:
				if e.kind == kind {
					pending = e
					return e
				}
				if e.kind == storyText {
					transcript.WriteString(e.text)
				}
				if e.kind == gameError {
					t.Fatal(e.text)
				}
			case <-timer.C:
				t.Fatalf("no desktop event %d; transcript: %s", kind, transcript)
			}
		}
	}
	status := wait(statusText)
	if !strings.Contains(status.text, "West of House") {
		t.Fatalf("unexpected opening status %q", status.text)
	}
	wait(commandRequest)
	s.answer <- answer{id: pending.id, text: "open mailbox", key: 13}
	wait(commandRequest)
	if !strings.Contains(transcript.String(), "reveals a leaflet") {
		t.Fatalf("unexpected mailbox result: %s", transcript)
	}

	s.answer <- answer{id: pending.id, text: "save", key: 13}
	save := wait(saveRequest).text
	if filepath.Dir(filepath.Dir(save)) != filepath.Join(dataHome, "grotz", "saves") || filepath.Base(save) != "game.qzl" {
		t.Fatalf("unexpected default save path %q", save)
	}
	s.answer <- answer{id: pending.id, text: save, key: 13}
	wait(commandRequest)
	data, err := os.ReadFile(save)
	if err != nil || len(data) < 12 || string(data[8:12]) != "IFZS" {
		t.Fatalf("expected a Quetzal save, got %d bytes and %v", len(data), err)
	}

	s.answer <- answer{id: pending.id, text: "take leaflet", key: 13}
	wait(commandRequest)
	if !strings.Contains(transcript.String(), "Taken.") {
		t.Fatalf("leaflet was not taken before restoring: %s", transcript)
	}
	s.answer <- answer{id: pending.id, text: "restore", key: 13}
	if restore := wait(restoreRequest).text; restore != save {
		t.Fatalf("restore suggested %q, want %q", restore, save)
	}
	s.answer <- answer{id: pending.id, text: save, key: 13}
	wait(commandRequest)
	transcript.Reset()
	s.answer <- answer{id: pending.id, text: "look", key: 13}
	wait(commandRequest)
	if !strings.Contains(transcript.String(), "The small mailbox contains:") ||
		!strings.Contains(transcript.String(), "A leaflet") {
		t.Fatalf("restore did not reset the mailbox contents: %s", transcript)
	}

	s.answer <- answer{id: pending.id, text: "save", key: 13}
	wait(saveRequest)
	s.answer <- answer{id: pending.id, text: "", key: 13}
	wait(commandRequest)
	s.answer <- answer{id: pending.id, text: "save", key: 13}
	wait(saveRequest) // Cleanup must also stop a VM waiting on a dialog.
}

func TestZorkDesktopQuitCompletesSession(t *testing.T) {
	path := os.Getenv("GROTZ_ZORK1")
	if path == "" {
		t.Skip("set GROTZ_ZORK1 to Zork I release 88")
	}
	events := playFixture(t, path, "", []string{"quit", "no", "quit", "yes"})
	if len(events) == 0 || events[len(events)-1].kind != gameFinished || events[len(events)-1].failed {
		t.Fatal("declining quit should allow another command, then confirming quit should end the session")
	}
}

func TestTimedCommandResumesAndIgnoresExpiredInput(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	s := &session{context: ctx, events: make(chan event, 2), answer: make(chan answer, 2)}
	request := zmachine.LineRequest{Initial: "l", Limit: 12, Terminators: []byte{129, 133}}
	_, _, err := s.ReadCommand(request, time.Millisecond)
	if !errors.Is(err, zmachine.ErrInputTimeout) {
		t.Fatalf("first command should time out, got %v", err)
	}
	first := <-s.events
	if !first.timed || first.resume || first.text != "l" || first.limit != 12 || first.keys != 1|1<<4 {
		t.Fatalf("incorrect initial command request: %+v", first)
	}

	type result struct {
		text string
		key  uint16
		err  error
	}
	done := make(chan result, 1)
	go func() {
		text, key, err := s.ReadCommand(request, 0)
		done <- result{text, key, err}
	}()
	var resumed event
	select {
	case resumed = <-s.events:
	case <-ctx.Done():
		t.Fatal("resumed command never reached the host")
	}
	if resumed.timed || !resumed.resume || resumed.id == first.id {
		t.Fatalf("incorrect resumed command request: %+v", resumed)
	}
	s.answer <- answer{id: first.id, text: "stale", key: 13}
	s.answer <- answer{id: resumed.id, text: "look", key: 129}
	reply := <-done
	if reply.err != nil || reply.text != "look" || reply.key != 129 {
		t.Fatalf("incorrect command response: %+v", reply)
	}
}
