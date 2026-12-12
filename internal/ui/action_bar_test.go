package ui

import (
	"strings"
	"testing"

	"github.com/ldgnu/minitone/internal/models"
)

func hintLabels(hints []hint) []string {
	out := make([]string, 0, len(hints))
	for _, h := range hints {
		out = append(out, h.label)
	}
	return out
}

func assertHints(t *testing.T, hints []hint, want ...string) {
	t.Helper()
	got := hintLabels(hints)
	if len(got) != len(want) {
		t.Fatalf("hints = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("hints = %v, want %v", got, want)
		}
	}
}

func TestActionBarFollowsSelectedRow(t *testing.T) {
	songModel := results(newTestModel(t, 100, 28), "lofi", song("one"))
	assertHints(t, songModel.actionHints(),
		"reproducir", "encolar", "favorito", "ayuda")

	album := newTestModel(t, 100, 28)
	album.tab = tabAlbums
	album.focus = FocusList
	album.apple.groups = AppleGroups{Albums: []models.Song{{Kind: "album", Title: "Discovery"}}}
	assertHints(t, album.actionHints(), "abrir", "encolar todo", "disco", "ayuda")

	playlist := newTestModel(t, 100, 28)
	playlist.tab = tabPlaylists
	playlist.focus = FocusList
	playlist.apple.groups = AppleGroups{Playlists: []models.Song{{Kind: "playlist", Title: "Favorites"}}}
	assertHints(t, playlist.actionHints(), "abrir", "encolar", "vaciar", "ayuda")

	artist := newTestModel(t, 100, 28)
	artist.tab = tabArtists
	artist.focus = FocusList
	artist.apple.groups = AppleGroups{Artists: []models.Song{{Kind: "artist", Title: "M83"}}}
	assertHints(t, artist.actionHints(), "buscar", "artista", "ayuda")

	queue := newTestModel(t, 100, 28)
	queue.tab = tabQueue
	queue.queue.Add(song("one"))
	queue.focus = FocusList
	assertHints(t, queue.actionHints(), "reproducir", "quitar", "mover", "ayuda")
}

func TestActionBarFallsBackWithoutSelection(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.focus = FocusList
	if hints := m.actionHints(); hints != nil {
		t.Fatalf("an empty list should fall back to navigation hints, got %v", hintLabels(hints))
	}
}

// The footer is the rendering of the action bar, so a full-width search shows
// the three song actions with help at the end.
func TestFooterShowsSongActions(t *testing.T) {
	out := Screenshot("search", 100, 28, "terminal")
	footer := lastLine(out)
	for _, want := range []string{"enter reproducir", "a encolar", "f favorito", "? ayuda"} {
		if !strings.Contains(footer, want) {
			t.Fatalf("footer missing %q: %q", want, footer)
		}
	}
}
