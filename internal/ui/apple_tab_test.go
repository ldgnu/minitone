package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/search"
)

func applePlaylist(title, id string, count int) models.Song {
	return models.Song{
		Source: models.SourceApple, Kind: "playlist", SourceID: id,
		Title: title, TrackCount: count,
	}
}

// Tab 5 without a term shows the account's playlists with their size and a
// visible selection mark.
func TestApplePlaylistsTabWithCounts(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.tab = tabPlaylists
	m.apple.groups.Playlists = []models.Song{
		applePlaylist("Cena con amigos", "p.1", 42),
		applePlaylist("Running 2026", "p.2", 18),
	}
	m.focus = FocusList

	out := ScreenshotWith(m, 100, 28, "terminal")
	for _, want := range []string{"Cena con amigos", "42 temas", "Running 2026", "18 temas"} {
		if !strings.Contains(out, want) {
			t.Fatalf("playlists tab missing %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "▸ Cena con amigos") {
		t.Fatalf("the selected playlist is not marked:\n%s", out)
	}
}

// With a term the source returns catalogue hits; the tab draws them as they
// arrive. This is the documented, honest split: no term = my library, term =
// catalogue search.
func TestApplePlaylistsTabWithTerm(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.tab = tabPlaylists
	m.search.term = "daft"
	m.apple.groups.Playlists = []models.Song{
		applePlaylist("Daft Punk catalogue", "pl.catalog", 30),
	}

	rows := m.tabRows()
	if len(rows) != 1 || rows[0].Title != "Daft Punk catalogue" {
		t.Fatalf("rows = %+v, want the catalogue result", rows)
	}
}

// Enter on a playlist opens it through Collection(kind, id); the tracks then
// play/enqueue like any other list.
func TestEnterOpensApplePlaylist(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.tab = tabPlaylists
	m.apple.groups.Playlists = []models.Song{applePlaylist("Cena con amigos", "p.42", 2)}

	var gotKind, gotID string
	m.appleTracks = func(_ context.Context, kind, id string) ([]models.Song, error) {
		gotKind, gotID = kind, id
		return []models.Song{
			{Source: models.SourceApple, Kind: "song", SourceID: "s.1", Title: "One More Time"},
			{Source: models.SourceApple, Kind: "song", SourceID: "s.2", Title: "Get Lucky"},
		}, nil
	}

	next, cmd := m.Update(key("enter"))
	m = next.(Model)
	if cmd == nil {
		t.Fatal("enter on a playlist returned no command")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)

	if gotKind != "playlist" || gotID != "p.42" {
		t.Fatalf("Collection(%q, %q), want playlist/p.42", gotKind, gotID)
	}
	if m.apple.open == nil || m.apple.open.Title != "Cena con amigos" {
		t.Fatalf("collection did not open: %+v", m.apple.open)
	}
	if len(m.apple.tracks) != 2 || m.apple.tracks[0].Title != "One More Time" {
		t.Fatalf("tracks = %+v", m.apple.tracks)
	}
	if !strings.Contains(m.View(), "One More Time") {
		t.Fatalf("opened playlist does not show its tracks:\n%s", m.View())
	}
}

// An empty library is a state with an action, not a blank box.
func TestEmptyApplePlaylistsShowsAction(t *testing.T) {
	m := New(Deps{
		Player:         newTestPlayer(),
		Theme:          "terminal",
		AppleConnected: func() bool { return true },
	})
	m.width, m.height = 100, 28
	m.tab = tabPlaylists

	out := m.View()
	if !strings.Contains(out, "no hay playlists en tu biblioteca") {
		t.Fatalf("missing the empty-library message:\n%s", out)
	}
	if !strings.Contains(out, "ctrl+a") {
		t.Fatalf("the empty state has no action:\n%s", out)
	}
}

// default_source is reapplied on a plain Todo search; otherwise the first
// keystroke would clear the manager restriction set at startup.
func TestDefaultSourceRestrictsSearch(t *testing.T) {
	f := newFakeSearch()
	m := New(Deps{
		Player:        newTestPlayer(),
		Search:        f,
		Theme:         "terminal",
		DefaultSource: "apple",
	})
	m.width, m.height = 100, 28
	m.focus = FocusSearch
	m.search.query = "daft punk"
	m.triggerSearch()

	got := f.restriction()
	if len(got) != 1 || got[0] != search.SourceApple {
		t.Fatalf("restriction = %v, want [%s]", got, search.SourceApple)
	}
	if m.activeSource() != search.SourceApple {
		t.Fatalf("activeSource = %q, want %q", m.activeSource(), search.SourceApple)
	}
	if f.lastQuery() != "daft punk" {
		t.Fatalf("query = %q", f.lastQuery())
	}

	// An explicit prefix still wins over the configured default.
	f2 := newFakeSearch()
	m2 := New(Deps{Player: newTestPlayer(), Search: f2, Theme: "terminal", DefaultSource: "apple"})
	m2.width, m2.height = 100, 28
	m2.search.query = "/youtube lofi"
	m2.triggerSearch()
	if got := f2.restriction(); len(got) != 1 || got[0] != search.SourceYouTube {
		t.Fatalf("prefix restriction = %v, want [%s]", got, search.SourceYouTube)
	}

	// "all" keeps the unrestricted fan-out.
	f3 := newFakeSearch()
	m3 := New(Deps{Player: newTestPlayer(), Search: f3, Theme: "terminal", DefaultSource: "all"})
	m3.width, m3.height = 100, 28
	m3.search.query = "lofi"
	m3.triggerSearch()
	if got := f3.restriction(); len(got) != 0 {
		t.Fatalf("all restriction = %v, want nil", got)
	}
}
