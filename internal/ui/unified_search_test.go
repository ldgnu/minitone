package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/search"
)

func appleGroupsFixture() AppleGroups {
	return AppleGroups{
		Albums: []models.Song{
			{Source: models.SourceApple, Kind: "album", Title: "Record One"},
			{Source: models.SourceApple, Kind: "album", Title: "Record Two"},
		},
		Artists: []models.Song{
			{Source: models.SourceApple, Kind: "artist", Title: "M83"},
		},
		Playlists: []models.Song{
			{Source: models.SourceApple, Kind: "playlist", Title: "Late night"},
		},
	}
}

func TestTodoSectionsOrder(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.tab = tabAll
	m.search.term = "lofi"
	m.appleOK = func() bool { return true }
	m.apple.groups = appleGroupsFixture()
	m.search.bySource = map[string][]models.Song{
		search.SourceApple:   {{Source: models.SourceApple, Kind: "song", Title: "Midnight City"}},
		search.SourceYouTube: {{Source: models.SourceYouTube, Title: "lofi beats"}},
	}

	var names []string
	for _, sec := range m.todoSections() {
		names = append(names, sec.name)
	}
	want := []string{"Discos", "Artistas", "Playlists", "Canciones", "YouTube"}
	if strings.Join(names, "|") != strings.Join(want, "|") {
		t.Fatalf("sections = %v, want %v", names, want)
	}
	if len(m.tabRowsUnfiltered()) != 6 {
		t.Fatalf("flat rows = %d, want 6", len(m.tabRowsUnfiltered()))
	}
}

func TestEnterAlbumOpensInPlaceAndEscReturnsCursor(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.tab = tabAll
	m.search.query = "lofi"
	m.search.term = "lofi"
	m.focus = FocusList
	m.appleOK = func() bool { return true }
	albums := appleGroupsFixture().Albums
	albums = append(albums, models.Song{Source: models.SourceApple, Kind: "album", Title: "Record Three"})
	m.apple.groups = AppleGroups{Albums: albums}
	m.tabPos = 2

	tracks := []models.Song{
		{Source: models.SourceApple, Kind: "song", Title: "Intro"},
		{Source: models.SourceApple, Kind: "song", Title: "Midnight City"},
	}
	m.appleTracks = func(context.Context, string, string) ([]models.Song, error) {
		return tracks, nil
	}

	next, cmd := m.Update(key("enter"))
	m = next.(Model)
	if cmd == nil {
		t.Fatal("enter on an album returned no open command")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if m.apple.open == nil || m.apple.open.Title != "Record Three" {
		t.Fatalf("album did not open: %+v", m.apple.open)
	}
	if len(m.apple.tracks) != 2 {
		t.Fatalf("tracks = %d", len(m.apple.tracks))
	}

	m = press(t, m, "esc")
	if m.apple.open != nil {
		t.Fatal("esc did not close the album")
	}
	if m.tabPos != 2 {
		t.Fatalf("cursor = %d, want the results cursor 2", m.tabPos)
	}
	if m.search.term != "lofi" {
		t.Fatalf("term = %q", m.search.term)
	}
}

func TestArtistRowGoesToArtistTab(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.tab = tabAll
	m.search.query = "m83"
	m.search.term = "m83"
	m.focus = FocusList
	m.appleOK = func() bool { return true }
	m.apple.groups = AppleGroups{
		Artists: []models.Song{{Source: models.SourceApple, Kind: "artist", Title: "M83"}},
	}
	m.tabPos = 0

	m = press(t, m, "enter")
	if m.tab != tabArtists {
		t.Fatalf("tab = %v, want Artists", m.tab)
	}
	if m.search.query != "M83" || m.search.term != "M83" {
		t.Fatalf("filter = %q / %q", m.search.query, m.search.term)
	}
}

func TestTodoCounterIncludesGroupedRows(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.tab = tabAll
	m.search.term = "lofi"
	m.appleOK = func() bool { return true }
	m.apple.groups = appleGroupsFixture()
	m.search.bySource = map[string][]models.Song{
		search.SourceApple: {
			{Source: models.SourceApple, Kind: "song", Title: "A"},
			{Source: models.SourceApple, Kind: "song", Title: "B"},
		},
		search.SourceYouTube: {
			{Source: models.SourceYouTube, Title: "C"},
			{Source: models.SourceYouTube, Title: "D"},
			{Source: models.SourceYouTube, Title: "E"},
		},
	}
	got := plain(m.searchCounter())
	if !strings.Contains(got, "9 resultados · 2 fuentes") {
		t.Fatalf("counter = %q", got)
	}
}
