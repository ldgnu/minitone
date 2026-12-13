package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/search"
)

const (
	testArtistDance = "1313341475"
	testArtistHard  = "1539078881"
	testZaagstep    = "6810009785"
)

func artistPageFixture() AppleArtistPage {
	return AppleArtistPage{
		Name:   "Dr Donk",
		Genres: []string{"Dance"},
		Songs: []models.Song{
			{Source: models.SourceApple, Kind: "song", SourceID: "s1", Title: "Zaag", Artist: "Dr Donk", Duration: 180},
		},
		Albums: []models.Song{
			{Source: models.SourceApple, Kind: "album", SourceID: testZaagstep, Title: "Zaagstep", Artist: "Dr Donk", TrackCount: 18},
		},
	}
}

func homonymRows() []models.Song {
	return []models.Song{
		{Source: models.SourceApple, Kind: "artist", SourceID: testArtistDance, Title: "Dr Donk", Artist: "Dance"},
		{Source: models.SourceApple, Kind: "artist", SourceID: testArtistHard, Title: "Dr Donk", Artist: "Hardcore"},
	}
}

func TestEnterArtistRowOpensArtistPage(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.tab = tabAll
	m.search.term = "dr donk"
	m.focus = FocusList
	m.appleOK = func() bool { return true }
	m.apple.groups = AppleGroups{Artists: homonymRows()}
	m.tabPos = 0
	m.appleArtist = func(context.Context, string) (AppleArtistPage, error) {
		return artistPageFixture(), nil
	}

	next, cmd := m.Update(key("enter"))
	m = next.(Model)
	if cmd == nil {
		t.Fatal("enter on an artist row returned no page command")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)

	if m.apple.artist == nil || m.apple.artist.SourceID != testArtistDance {
		t.Fatalf("opened artist = %+v", m.apple.artist)
	}
	out := m.View()
	for _, want := range []string{"◂ Dr Donk · Dance · 1 disco", "▸ Temas", "▸ Discos"} {
		if !strings.Contains(out, want) {
			t.Fatalf("artist page missing %q:\n%s", want, out)
		}
	}
}

func TestArtistPageNavigationAndEsc(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.tab = tabAll
	m.search.term = "dr donk"
	m.focus = FocusList
	m.appleOK = func() bool { return true }
	m.apple.artist = &models.Song{
		Source: models.SourceApple, Kind: "artist", SourceID: testArtistDance,
		Title: "Dr Donk", Artist: "Dance",
	}
	m.apple.artistPage = artistPageFixture()
	m.search.bySource = map[string][]models.Song{
		search.SourceApple: {
			{Source: models.SourceApple, Kind: "song", Title: "Result 1"},
			{Source: models.SourceApple, Kind: "song", Title: "Result 2"},
			{Source: models.SourceApple, Kind: "song", Title: "Result 3"},
			{Source: models.SourceApple, Kind: "song", Title: "Result 4"},
		},
	}
	m.apple.returnPos = 3
	m.tabPos = 0
	m.apple.artistPos = 1 // the album row (song index 0, album index 1)
	m.appleTracks = func(context.Context, string, string) ([]models.Song, error) {
		return []models.Song{
			{Source: models.SourceApple, Kind: "song", Title: "One"},
			{Source: models.SourceApple, Kind: "song", Title: "Two"},
		}, nil
	}

	next, cmd := m.Update(key("enter"))
	m = next.(Model)
	if cmd == nil {
		t.Fatal("enter on the album row returned no open command")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if m.apple.open == nil {
		t.Fatal("album did not open from the artist page")
	}

	m = press(t, m, "esc")
	if m.apple.open != nil || m.apple.artist == nil {
		t.Fatal("first esc must return to the artist page")
	}

	m.apple.artistPos = 0 // the top song
	m = press(t, m, "enter")
	if len(m.queue.Songs()) == 0 || m.queue.Current().Song.Title != "Zaag" {
		t.Fatalf("song did not play from the artist page: %+v", m.queue.Songs())
	}

	m = press(t, m, "esc")
	if m.apple.artist != nil {
		t.Fatal("second esc must leave the artist page")
	}
	if m.tabPos != 3 {
		t.Fatalf("cursor = %d, want the results cursor 3", m.tabPos)
	}
	if m.search.term != "dr donk" {
		t.Fatalf("term = %q", m.search.term)
	}
}

func TestCtrlYSearchHomonymsOpensFirst(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.tab = tabAll
	m.search.term = "zaag"
	m.focus = FocusList
	m.tabPos = 0
	m.search.bySource = map[string][]models.Song{
		search.SourceApple: {{Source: models.SourceApple, Kind: "song", Title: "Zaag", Artist: "Dr Donk"}},
	}
	m.appleGroups = func(context.Context, string) (AppleGroups, error) {
		return AppleGroups{Artists: homonymRows()}, nil
	}
	m.appleArtist = func(context.Context, string) (AppleArtistPage, error) {
		return artistPageFixture(), nil
	}

	next, cmd := m.Update(key("ctrl+y"))
	m = next.(Model)
	if cmd == nil {
		t.Fatal("ctrl+y returned no search command")
	}
	next, cmd = m.Update(cmd())
	m = next.(Model)
	if !strings.Contains(m.notice.text, "2 artistas con ese nombre") {
		t.Fatalf("homonym notice = %+v", m.notice)
	}
	if cmd == nil {
		t.Fatal("the first artist was not opened")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if m.apple.artist == nil || m.apple.artist.SourceID != testArtistDance {
		t.Fatalf("opened artist = %+v", m.apple.artist)
	}
}

func TestArtistPageScenario(t *testing.T) {
	out := Screenshot("artist-page", 100, 28, "terminal")
	for _, want := range []string{"◂ Dr Donk · Dance · 2 discos", "▸ Temas", "▸ Discos", "Zaagstep"} {
		if !strings.Contains(out, want) {
			t.Fatalf("artist-page scenario missing %q:\n%s", want, out)
		}
	}
}
