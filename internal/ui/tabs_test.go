package ui

import (
	"context"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ldgnu/minitone/internal/models"
)

// The one-pane model is the whole interaction design, so it gets its own tests:
// if these pass, the list you see, the row an action touches and the tab you
// think you are on cannot drift apart.

func appleSong(title, kind string) models.Song {
	return models.Song{
		ID: "apple:" + title, Source: models.SourceApple, SourceID: title,
		Kind: kind, Title: title, Artist: "Daft Punk", Duration: 200,
	}
}

// shelves builds a model with the Apple groups already loaded.
func shelves(t *testing.T) Model {
	t.Helper()
	m := newTestModel(t, 100, 30)
	m.apple.groups = AppleGroups{
		Songs:     []models.Song{appleSong("song one", "song")},
		Albums:    []models.Song{appleSong("album one", "album")},
		Playlists: []models.Song{appleSong("list one", "playlist")},
		Artists:   []models.Song{appleSong("artist one", "artist")},
		Liked:     []models.Song{appleSong("liked one", "song")},
		New:       []models.Song{appleSong("new one", "playlist")},
	}
	return m
}

func TestEachTabShowsItsOwnRows(t *testing.T) {
	m := shelves(t)
	cases := map[tab]string{
		tabSongs:     "song one",
		tabAlbums:    "album one",
		tabPlaylists: "list one",
		tabArtists:   "artist one",
		tabLiked:     "liked one",
		tabNew:       "new one",
	}
	for tb, want := range cases {
		m.tab = tb
		rows := m.tabRows()
		if len(rows) != 1 || rows[0].Title != want {
			t.Fatalf("%v: rows %+v, want %q", tb, rows, want)
		}
	}
}

func TestQueueTabIsThePlayOrder(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.queue.Add(song("a"))
	m.queue.Add(song("b"))
	m.queue.SetCursor(1)
	m.tab = tabQueue

	rows := m.tabRows()
	if len(rows) != 2 || rows[0].Title != "a" || rows[1].Title != "b" {
		t.Fatalf("queue rows %+v", rows)
	}
	// The cursor of the queue tab *is* the play cursor: a second, invisible one
	// would let the list and the player disagree.
	if got := m.tabCursor(); got != 1 {
		t.Fatalf("cursor %d, want the queue cursor", got)
	}
	sel := m.selectedTabSong()
	if sel == nil || sel.Title != "b" {
		t.Fatalf("selected %+v", sel)
	}
}

func TestSwitchingTabResetsTheCursor(t *testing.T) {
	m := shelves(t)
	m.tab = tabSongs
	m.tabPos = 7
	m.focus = FocusList
	m = press(t, m, "3")
	if m.tab != tabAlbums {
		t.Fatalf("digit should switch tab, got %v", m.tab)
	}
	if m.tabPos != 0 {
		t.Fatalf("a new tab starts at the top, cursor %d", m.tabPos)
	}
}

// Typing in the filter must never switch tabs, and a digit in browse mode must
// never become a search term: that is the whole "where does this keystroke go"
// contract.
func TestDigitsAddressTabsOnlyWhileBrowsing(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.focus = FocusSearch
	m = press(t, m, "3")
	if m.tab != tabAll {
		t.Fatalf("a digit in the filter must not switch tabs, got %v", m.tab)
	}
	if m.search.query != "3" {
		t.Fatalf("the digit must be typed, query %q", m.search.query)
	}

	m = shelves(t)
	m.focus = FocusList
	m = press(t, m, "3")
	if m.tab != tabAlbums {
		t.Fatalf("a digit in the list must switch tabs, got %v", m.tab)
	}
}

func TestEnterOnAnAlbumLoadsItsTracks(t *testing.T) {
	m := shelves(t)
	m.tab = tabAlbums
	m.focus = FocusList
	m.tabPos = 0
	var askedKind, askedID string
	m.appleTracks = func(ctx context.Context, kind, id string) ([]models.Song, error) {
		askedKind, askedID = kind, id
		return []models.Song{appleSong("track one", "song")}, nil
	}

	next, cmd := m.Update(key("enter"))
	m = next.(Model)
	if cmd == nil {
		t.Fatal("enter on an album must ask the engine for its tracks")
	}
	// Run the command the way Bubble Tea would and feed the answer back.
	msg, ok := cmd().(appleTracksMsg)
	if !ok {
		t.Fatalf("cmd returned %T", msg)
	}
	if askedKind != "album" || askedID != "album one" {
		t.Fatalf("asked for %s %s", askedKind, askedID)
	}
	applied, _ := m.Update(msg)
	m = applied.(Model)

	if m.apple.open == nil || m.apple.open.Title != "album one" {
		t.Fatalf("the collection should be open, got %+v", m.apple.open)
	}
	rows := m.tabRows()
	if len(rows) != 1 || rows[0].Title != "track one" {
		t.Fatalf("the list should be the album's tracks, got %+v", rows)
	}
	if m.tabPos != 0 {
		t.Fatalf("the opened collection starts at the top, cursor %d", m.tabPos)
	}
}

func TestEscClosesTheCollectionBeforeTheTab(t *testing.T) {
	album := appleSong("album one", "album")
	m := shelves(t)
	m.tab = tabAlbums
	m.focus = FocusList
	m.apple.open = &album
	m.apple.tracks = []models.Song{appleSong("track one", "song")}

	m = press(t, m, "esc")
	if m.apple.open != nil {
		t.Fatal("esc must close the collection first")
	}
	if m.tab != tabAlbums {
		t.Fatalf("esc must not also change tab, got %v", m.tab)
	}
}

// A stale answer must never overwrite the tab the user is looking at now.
func TestStaleShelfAnswerIsDropped(t *testing.T) {
	m := shelves(t)
	m.apple.request = 2
	msg := appleGroupsMsg{request: 1, groups: AppleGroups{
		Songs: []models.Song{appleSong("stale", "song")},
	}}
	applied, _ := m.Update(msg)
	m = applied.(Model)
	if got := m.tabRows(); len(got) == 1 && got[0].Title == "stale" {
		t.Fatal("an answer for an abandoned request overwrote the shelves")
	}
}

// Transport is punctuation now; a letter is search text.
func TestTransportPunctuationWorksFromTheList(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.queue.Add(song("a"))
	m.queue.Add(song("b"))
	m.focus = FocusList

	m = press(t, m, ">")
	if m.search.query != "" {
		t.Fatalf("> typed into the filter: %q", m.search.query)
	}
	if cur := m.queue.Cursor(); cur == 0 {
		t.Fatalf("> should step to the next track, cursor %d", cur)
	}
	m = press(t, m, "<")
	if cur := m.queue.Cursor(); cur != 0 {
		t.Fatalf("< should step back, cursor %d", cur)
	}

	m = press(t, m, "b")
	if m.search.query != "b" {
		t.Fatalf("b should type, query %q", m.search.query)
	}
	if cur := m.queue.Cursor(); cur != 0 {
		t.Fatalf("b moved the queue cursor to %d", cur)
	}
}

func TestNarrowTabBarShowsPosition(t *testing.T) {
	m := shelves(t)
	m.tab = tabLiked
	out := ScreenshotWith(m, 40, 16, "terminal")
	if !contains(out, "Liked") || !contains(out, "/10") {
		t.Fatalf("the narrow bar must say where you are:\n%s", out)
	}
}

func contains(haystack, needle string) bool {
	return len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0
}

func indexOf(h, n string) int {
	for i := 0; i+len(n) <= len(h); i++ {
		if h[i:i+len(n)] == n {
			return i
		}
	}
	return -1
}

var _ tea.Msg = appleGroupsMsg{}
