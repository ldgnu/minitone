package ui

import (
	"strings"
	"testing"

	"github.com/ldgnu/minitone/internal/models"
)

func TestCoverGridScenario(t *testing.T) {
	out := Screenshot("covers", 100, 28, "terminal")
	for _, want := range []string{"Album 1", "Album 6", "▸ Album 1", "9 temas", "14 temas"} {
		if !strings.Contains(out, want) {
			t.Fatalf("cover grid missing %q:\n%s", want, out)
		}
	}
	if !hasBraille(out) {
		t.Fatalf("cover grid has no braille:\n%s", out)
	}
}

// A shelf with no artwork is a text placeholder, not an empty hole, and never
// overflows.
func TestCoverGridWithoutArt(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.tab = tabAlbums
	m.grid = true
	m.apple.groups = AppleGroups{Albums: []models.Song{
		{Source: models.SourceApple, Kind: "album", SourceID: "l.1", Title: "No Art One", TrackCount: 3},
		{Source: models.SourceApple, Kind: "album", SourceID: "l.2", Title: "No Art Two"},
	}}
	out := m.View()
	for _, want := range []string{"No Art One", "No Art Two", "♪"} {
		if !strings.Contains(out, want) {
			t.Fatalf("placeholder grid missing %q:\n%s", want, out)
		}
	}
	for i, line := range strings.Split(out, "\n") {
		if len([]rune(line)) > 100 {
			t.Fatalf("line %d overflows: %q", i+1, line)
		}
	}
}

func TestGridToggleOnlyInCatalogTabs(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.tab = tabAlbums
	m.focus = FocusList
	m.apple.groups = AppleGroups{Albums: []models.Song{{Kind: "album", Title: "One"}}}

	m.runAction(actToggleGrid)
	if !m.grid {
		t.Fatal("the grid command did not enable the cover grid on Albums")
	}
	m.runAction(actToggleGrid)
	if m.grid {
		t.Fatal("the grid command did not return to rows")
	}

	// Leaving the catalogue tabs resets the mode.
	m.runAction(actToggleGrid)
	m.switchTab(tabQueue)
	m.runAction(actToggleGrid)
	if m.grid {
		t.Fatal("the grid is still on outside the catalogue tabs")
	}
}
