package ui

import (
	"strings"
	"testing"

	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/source/library"
)

// The destructive paths ask for the same key a second time, with the inline
// footer copy from the design. Nothing is lost on a single press.

func TestClearQueueConfirmation(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.queue.Add(song("one"))
	m.queue.Add(song("two"))
	m.tab = tabQueue
	m.focus = FocusList

	m.runAction(actClearQueue)
	if m.queue.Len() != 2 {
		t.Fatalf("arming the confirmation cleared the queue: len %d", m.queue.Len())
	}
	if !strings.Contains(m.View(), "! vaciar la cola (2 temas) · ctrl+d de nuevo · esc cancela") {
		t.Fatalf("missing the confirmation footer:\n%s", m.View())
	}

	m = press(t, m, "ctrl+d")
	if m.queue.Len() != 0 {
		t.Fatalf("the second ctrl+d did not clear: len %d", m.queue.Len())
	}
}

func TestRemoveFromQueueConfirmation(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.queue.Add(song("one"))
	m.queue.Add(song("two"))
	m.queue.SetCursor(0)
	m.tab = tabQueue
	m.focus = FocusList

	m = press(t, m, "ctrl+d")
	if m.queue.Len() != 2 {
		t.Fatalf("the first ctrl+d removed the track: len %d", m.queue.Len())
	}
	if !strings.Contains(m.View(), "ctrl+d de nuevo") {
		t.Fatalf("missing the confirmation footer:\n%s", m.View())
	}

	m = press(t, m, "ctrl+d")
	if m.queue.Len() != 1 {
		t.Fatalf("the second ctrl+d did not remove: len %d", m.queue.Len())
	}
}

func TestForgetLibraryConfirmation(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.libraryScanner = library.NewWithDirs(nil)
	m.lib.items = []models.Song{{
		ID: "local:x", Source: models.SourceLocal, Title: "X", FilePath: "/tmp/x.flac",
	}}
	m.lib.level = libTracks
	m.lib.cursor = 0
	m.panel = PanelLibrary
	m.focus = FocusList

	m = press(t, m, "d")
	if len(m.lib.items) != 1 {
		t.Fatalf("the first d forgot the file: %d items", len(m.lib.items))
	}
	if !strings.Contains(m.View(), "olvidar x.flac") {
		t.Fatalf("missing the confirmation footer:\n%s", m.View())
	}

	m = press(t, m, "d")
	if len(m.lib.items) != 0 {
		t.Fatalf("the second d did not forget: %d items", len(m.lib.items))
	}
}

// The confirm screenshot is the state after one X: the copy the plan asks for
// and an unchanged queue (the player still counts 5).
func TestConfirmScenario(t *testing.T) {
	out := Screenshot("confirm", 100, 28, "terminal")
	if !strings.Contains(out, "! vaciar la cola (5 temas) · ctrl+d de nuevo · esc cancela") {
		t.Fatalf("confirm scenario footer:\n%s", out)
	}
	if strings.Contains(out, "queue cleared") {
		t.Fatalf("confirm scenario already executed the clear:\n%s", out)
	}
	if !strings.Contains(out, "queue 5") {
		t.Fatalf("confirm scenario changed the queue size:\n%s", out)
	}
}
