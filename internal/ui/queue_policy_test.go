package ui

import (
	"testing"

	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/store"
)

func collectionOf(titles ...string) []models.Song {
	out := make([]models.Song, 0, len(titles))
	for _, title := range titles {
		out = append(out, models.Song{ID: "yt:" + title, Source: models.SourceYouTube, Title: title})
	}
	return out
}

func queueTitles(q interface{ Items() []models.QueueItem }) []string {
	items := q.Items()
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Song.Title)
	}
	return out
}

func assertQueue(t *testing.T, m Model, want ...string) {
	t.Helper()
	got := queueTitles(m.queue)
	if len(got) != len(want) {
		t.Fatalf("queue = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("queue = %v, want %v", got, want)
		}
	}
}

// enter inside a minitone playlist replaces the queue, never mixes.
func TestEnterPlaylistReplacesQueue(t *testing.T) {
	tracks := collectionOf("t1", "t2", "t3")
	m := newTestModel(t, 100, 30)
	m.playls.Upsert(store.Playlist{ID: "p1", Name: "Mix", Tracks: tracks})
	m.queue.Add(song("old"))
	m.queue.Add(song("older"))
	m.tab = tabPlaylists
	m.focus = FocusList
	m.panel = PanelPlaylists
	m.plLevel = 1
	m.plIndex = 0
	m.panelCursor = 1

	m = press(t, m, "enter")
	assertQueue(t, m, "t1", "t2", "t3")
	if m.queue.Cursor() != 1 {
		t.Fatalf("cursor = %d, want 1", m.queue.Cursor())
	}
}

// enter on an Apple album replaces the queue with its tracks.
func TestEnterAlbumReplacesQueue(t *testing.T) {
	tracks := collectionOf("a1", "a2", "a3")
	m := newTestModel(t, 100, 30)
	m.tab = tabAlbums
	m.focus = FocusList
	m.apple.open = &models.Song{Kind: "album", Title: "Record", TrackCount: 3}
	m.apple.tracks = tracks
	m.tabPos = 2
	m.queue.Add(song("old"))

	m = press(t, m, "enter")
	assertQueue(t, m, "a1", "a2", "a3")
	if m.queue.Cursor() != 2 {
		t.Fatalf("cursor = %d, want 2", m.queue.Cursor())
	}
}

// A one-track collection adds without clearing what was queued.
func TestEnterSingleAddsWithoutClearing(t *testing.T) {
	one := collectionOf("only")
	m := newTestModel(t, 100, 30)
	m.queue.Add(song("old"))

	m.playCollection(one[0], one, 0)
	assertQueue(t, m, "old", "only")
	if m.queue.Cursor() != 1 {
		t.Fatalf("cursor = %d, want 1", m.queue.Cursor())
	}
}

// A loose search result is added (unique) instead of replacing anything.
func TestLooseResultAddsWithoutDuplicating(t *testing.T) {
	m := results(newTestModel(t, 100, 30), "x", song("a"))

	m = press(t, m, "enter")
	m = press(t, m, "enter")
	assertQueue(t, m, "a")
}
