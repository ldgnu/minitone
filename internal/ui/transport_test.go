package ui

import (
	"strings"
	"testing"

	"github.com/ldgnu/minitone/internal/player"
)

// seekSpy keeps the real controller and records the relative seeks.
type seekSpy struct {
	player.Controller
	seeks []float64
}

func (s *seekSpy) Seek(sec float64) { s.seeks = append(s.seeks, sec) }

func TestTransportPunctuationAliases(t *testing.T) {
	m := newTestModel(t, 100, 28)
	for _, title := range []string{"a", "b", "c"} {
		m.queue.Add(song(title))
	}
	m.queue.SetCursor(0)
	m.focus = FocusList

	m = press(t, m, ">")
	if got := m.queue.Cursor(); got != 1 {
		t.Fatalf("> cursor = %d, want 1", got)
	}
	m = press(t, m, ".")
	if got := m.queue.Cursor(); got != 2 {
		t.Fatalf(". cursor = %d, want 2", got)
	}
	m = press(t, m, "<")
	if got := m.queue.Cursor(); got != 1 {
		t.Fatalf("< cursor = %d, want 1", got)
	}
	m = press(t, m, ",")
	if got := m.queue.Cursor(); got != 0 {
		t.Fatalf(", cursor = %d, want 0", got)
	}
}

func TestTransportMuteBackslash(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.focus = FocusList
	before := m.player.Volume()

	m = press(t, m, "\\")
	mid := m.player.Volume()
	if mid == before {
		t.Fatalf("\\ did not change the volume (still %d)", mid)
	}
	m = press(t, m, "\\")
	if got := m.player.Volume(); got != before {
		t.Fatalf("\\ did not restore the volume: %d -> %d", before, got)
	}
}

func TestTransportShiftArrowsSeek30(t *testing.T) {
	spy := &seekSpy{Controller: newTestPlayer()}
	m := New(Deps{Player: spy, Theme: "terminal"})
	m.width, m.height = 100, 28
	m.focus = FocusList

	m = press(t, m, "shift+left")
	m = press(t, m, "shift+right")
	if len(spy.seeks) != 2 || spy.seeks[0] != -30 || spy.seeks[1] != 30 {
		t.Fatalf("seeks = %v, want [-30 30]", spy.seeks)
	}
}

func TestTransportCtrlXTogglesBigPlayer(t *testing.T) {
	m := New(Deps{Player: newTestPlayer(), Theme: "terminal"})
	m.width, m.height = 100, 28
	m.focus = FocusList

	m = press(t, m, "ctrl+x")
	if !m.bigPlayer {
		t.Fatal("ctrl+x did not open the big player")
	}
	m = press(t, m, "ctrl+x")
	if m.bigPlayer {
		t.Fatal("ctrl+x did not close the big player")
	}
}

// The punctuation aliases must not steal characters from the filter: with the
// caret in the search box they are text, even though a queue is loaded.
func TestPunctuationTypesWhileFiltering(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.queue.Add(song("a"))
	m.queue.Add(song("b"))
	m.queue.SetCursor(0)
	m.focus = FocusSearch
	m.search.query = "foo"

	for _, k := range []string{".", ",", ">", "<", "\\"} {
		next, _ := m.Update(key(k))
		m = next.(Model)
		if got := m.queue.Cursor(); got != 0 {
			t.Fatalf("%q moved the queue cursor to %d while typing", k, got)
		}
	}
	if want := "foo.,><\\"; m.search.query != want {
		t.Fatalf("query = %q, want %q", m.search.query, want)
	}
}

func TestTransportKeysAreDocumented(t *testing.T) {
	// The list footer is the contextual action bar now; the transport keys are
	// documented in the help modal, which must keep every one of them.
	search := Screenshot("search", 100, 28, "terminal")
	for _, want := range []string{"enter reproducir", "ctrl+n encolar", "* favorito"} {
		if !strings.Contains(search, want) {
			t.Fatalf("list action bar missing %q:\n%s", want, search)
		}
	}
	// The menu scrolls: check the catalogue, not only the first page.
	catalog := NewKeyMap().commandCatalog()
	for _, want := range []string{"siguiente", "anterior", "seek ±30s", "ctrl+x", "mute"} {
		if !catalogHas(catalog, want) {
			t.Fatalf("help menu catalogue missing %q", want)
		}
	}
}
