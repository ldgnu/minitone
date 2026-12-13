package ui

import (
	"strings"
	"testing"

	"github.com/ldgnu/minitone/internal/models"
)

func jumpModel(t *testing.T, items ...models.Song) Model {
	t.Helper()
	m := results(newTestModel(t, 100, 28), "x", items...)
	m.focus = FocusList
	m.appleOK = func() bool { return true }
	return m
}

// D on a song with an album changes to the Albums tab with the filter set.
func TestJumpToAlbumFromSelection(t *testing.T) {
	m := jumpModel(t, models.Song{
		Title: "Midnight City", Artist: "M83",
		Album: "Hurry Up, We're Dreaming", Source: models.SourceYouTube,
	})
	m.tabPos = 0
	m.search.source = "YouTube"
	m = press(t, m, "ctrl+o")

	if m.tab != tabAlbums {
		t.Fatalf("tab = %v, want Albums", m.tab)
	}
	if m.search.query != "Hurry Up, We're Dreaming" || m.search.term != m.search.query {
		t.Fatalf("filter = %q / %q", m.search.query, m.search.term)
	}
	if m.search.source != "" {
		t.Fatalf("the /source prefix survived the jump: %q", m.search.source)
	}
}

// R falls back to the playing track when the selected row has no artist.
func TestJumpToArtistFromNowPlaying(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.focus = FocusList
	m.appleOK = func() bool { return true }
	m.lastSong = models.Song{ID: "yt:midnight", Title: "Midnight City", Artist: "M83", Source: models.SourceYouTube}

	m = press(t, m, "ctrl+y")
	if m.tab != tabArtists {
		t.Fatalf("tab = %v, want Artists", m.tab)
	}
	if m.search.term != "M83" || m.search.query != "M83" {
		t.Fatalf("filter = %q / %q", m.search.query, m.search.term)
	}
}

// A radio row has neither album nor artist: no tab change, a short notice.
func TestJumpFromRadioWarns(t *testing.T) {
	m := jumpModel(t, models.Song{Source: models.SourceRadio, Title: "Jazz Radio Berlin"})
	m.tabPos = 0

	m = press(t, m, "ctrl+o")
	if m.tab != tabAll {
		t.Fatalf("D changed tab to %v without an album", m.tab)
	}
	if !strings.Contains(m.notice.text, "no tiene álbum") {
		t.Fatalf("notice = %+v, want the missing-album message", m.notice)
	}

	m = press(t, m, "ctrl+y")
	if m.tab != tabAll {
		t.Fatalf("R changed tab to %v without an artist", m.tab)
	}
	if !strings.Contains(m.notice.text, "no tiene artista") {
		t.Fatalf("notice = %+v, want the missing-artist message", m.notice)
	}
}

// N inserts after the playing track; E appends at the end. Both use minitone's
// queue, so the gesture is identical for Apple and the other sources.
func TestQueueNextAndLastKeys(t *testing.T) {
	m := jumpModel(t, song("b"), song("c"))
	m.queue.Add(song("a"))
	m.queue.SetCursor(0)
	m.tabPos = 0

	m.runAction(actQueueNext)
	items := m.queue.Items()
	if len(items) != 2 || items[1].Song.Title != "b" {
		t.Fatalf("after queue-next: %+v", items)
	}
	if !strings.Contains(m.notice.text, "a continuación") {
		t.Fatalf("notice = %+v", m.notice)
	}

	m.tabPos = 1
	m.runAction(actQueueLast)
	items = m.queue.Items()
	if len(items) != 3 || items[2].Song.Title != "c" {
		t.Fatalf("after queue-last: %+v", items)
	}
	if !strings.Contains(m.notice.text, "al final") {
		t.Fatalf("notice = %+v", m.notice)
	}
}

// The footer and the help modal document the new keys.
func TestJumpKeysAreDocumented(t *testing.T) {
	album := Screenshot("jump-album", 100, 28, "terminal")
	if !strings.Contains(album, "ctrl+o disco") {
		t.Fatalf("album action bar missing ctrl+o disco:\n%s", album)
	}
	artist := Screenshot("jump-artist", 100, 28, "terminal")
	if !strings.Contains(artist, "ctrl+y artista") {
		t.Fatalf("artist action bar missing ctrl+y artista:\n%s", artist)
	}

	// The help menu scrolls, so assert against its catalogue rather than the
	// first visible page.
	catalog := NewKeyMap().commandCatalog()
	for _, want := range []string{"disco", "artista", "siguiente", "al final"} {
		if !catalogHas(catalog, want) {
			t.Fatalf("help menu catalogue missing %q", want)
		}
	}
}
