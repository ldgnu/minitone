package ui

import (
	"strings"
	"testing"
)

func TestCtrlArrowsChangeTrackFromBothFoci(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.queue.Add(song("a"))
	m.queue.Add(song("b"))
	m.queue.SetCursor(0)

	m.focus = FocusSearch
	m = press(t, m, "ctrl+right")
	if m.queue.Cursor() != 1 {
		t.Fatalf("search focus: ctrl+right cursor = %d", m.queue.Cursor())
	}
	m = press(t, m, "ctrl+left")
	if m.queue.Cursor() != 0 {
		t.Fatalf("search focus: ctrl+left cursor = %d", m.queue.Cursor())
	}

	m.focus = FocusList
	m = press(t, m, "ctrl+right")
	if m.queue.Cursor() != 1 {
		t.Fatalf("list focus: ctrl+right cursor = %d", m.queue.Cursor())
	}
}

func TestBareArrowSeekDoesNotChangeTrack(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.queue.Add(song("a"))
	m.queue.Add(song("b"))
	m.queue.SetCursor(0)
	m.focus = FocusList

	m = press(t, m, "right")
	m = press(t, m, "left")
	if m.queue.Cursor() != 0 {
		t.Fatalf("bare arrows changed the track: cursor %d", m.queue.Cursor())
	}
}

func TestCtrlArrowsAreDocumented(t *testing.T) {
	out := Screenshot("search", 100, 28, "terminal")
	if !strings.Contains(out, "ctrl+←→") {
		t.Fatalf("footer does not document ctrl+arrows:\n%s", out)
	}
	catalog := NewKeyMap().commandCatalog()
	for _, want := range []string{"ctrl+→", "ctrl+←"} {
		if !catalogHas(catalog, want) {
			t.Fatalf("help catalogue missing %q", want)
		}
	}
}
