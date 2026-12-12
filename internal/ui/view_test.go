package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/player"
	"github.com/ldgnu/minitone/internal/search"
)

// The acceptance criterion: the app must work in narrow terminals, so every
// rendered frame has to fit the reported size exactly.
func TestViewNeverOverflows(t *testing.T) {
	sizes := []struct{ w, h int }{
		{40, 12}, {50, 16}, {64, 16}, {76, 18}, {80, 24}, {100, 30}, {120, 40}, {200, 50},
	}
	for _, sc := range Scenarios {
		for _, size := range sizes {
			out := Screenshot(sc, size.w, size.h, "terminal")
			lines := strings.Split(out, "\n")
			for i, line := range lines {
				if got := lipgloss.Width(line); got > size.w {
					t.Fatalf("%s %dx%d: line %d is %d cells wide:\n%q",
						sc, size.w, size.h, i+1, got, line)
				}
			}
			if len(lines) > size.h {
				t.Fatalf("%s %dx%d: rendered %d lines", sc, size.w, size.h, len(lines))
			}
		}
	}
}

// The player bar must be visible in every state — that is the whole point of
// making it persistent.
func TestPlayerBarAlwaysPresent(t *testing.T) {
	for _, sc := range []string{"welcome", "search", "queue", "favorites", "history", "library", "help", "details"} {
		out := Screenshot(sc, 100, 26, "terminal")
		if !strings.Contains(out, "nothing playing") && !strings.Contains(out, "▶") {
			t.Fatalf("%s: no player state line in:\n%s", sc, out)
		}
	}
}

func TestPlayerBarShowsEverything(t *testing.T) {
	// The 3-row bar, independent of the startup default.
	m := screenshotModel("playing", 100, 26, "terminal")
	m.bigPlayer = false
	out := m.View()
	for _, want := range []string{"Midnight City", "M83", "1:42", "4:04", "%", "queue", "opus 320k"} {
		if !strings.Contains(out, want) {
			t.Fatalf("player bar missing %q:\n%s", want, out)
		}
	}
}

func TestPlayerBarCompactKeepsEssentials(t *testing.T) {
	out := Screenshot("playing", 60, 16, "terminal")
	lines := strings.Split(out, "\n")
	if len(lines) == 0 {
		t.Fatal("no output")
	}
	// Compact mode drops the third line but keeps song, position and volume.
	if !strings.Contains(out, "Midnight City") {
		t.Fatalf("compact lost the title:\n%s", out)
	}
	if !strings.Contains(out, "%") {
		t.Fatalf("compact lost the volume:\n%s", out)
	}
	if strings.Contains(out, "youtube\n") {
		t.Fatalf("compact should drop the source column:\n%s", out)
	}
}

// The player bar is a fixed grid: three rows at 100x28 (the last three before
// the footer) and two on a compact terminal, in every state. That is what keeps
// the body from jumping when playback starts or stops.
func TestPlayerBarKeepsFixedRows(t *testing.T) {
	rows := func(t *testing.T, scenario string, w, h int) []string {
		t.Helper()
		m := screenshotModel(scenario, w, h, "terminal")
		m.bigPlayer = false // this test is about the fixed 3/2-row bar
		lines := strings.Split(m.View(), "\n")
		if len(lines) != h {
			t.Fatalf("%s %dx%d: rendered %d lines", scenario, w, h, len(lines))
		}
		return lines
	}

	// Playing at 100x28: P1 title + clock, P2 progress, P3 volume/queue/source,
	// and only the footer below.
	out := rows(t, "playing", 100, 28)
	p1, p2, p3 := out[24], out[25], out[26]
	if !strings.Contains(p1, "Midnight City") || !strings.Contains(p1, "1:42 / 4:04") {
		t.Fatalf("P1 is not the title line:\n%q", p1)
	}
	// The hero body may repeat the title; inside the player block it must be
	// on one line only, between the state row and the progress bar.
	if strings.Count(strings.Join([]string{p1, p2, p3}, "\n"), "Midnight City") != 1 {
		t.Fatalf("the player title wrapped onto more than one line:\n%s", strings.Join(out, "\n"))
	}
	if !strings.Contains(p2, "█") {
		t.Fatalf("P2 is not the progress bar: %q", p2)
	}
	for _, want := range []string{"%", "queue 4", "youtube"} {
		if !strings.Contains(p3, want) {
			t.Fatalf("P3 missing %q: %q", want, p3)
		}
	}

	// Idle at 100x28: all three player rows still carry content.
	out = rows(t, "welcome", 100, 28)
	if !strings.Contains(out[24], "■ nothing playing") {
		t.Fatalf("idle P1 lost its state: %q", out[24])
	}
	if !strings.Contains(out[26], "escribí para buscar") {
		t.Fatalf("idle P3 is mute: %q", out[26])
	}

	// Compact at 64x16: two player rows, and no source column.
	out = rows(t, "playing", 64, 16)
	p1, p2 = out[13], out[14]
	if !strings.Contains(p1, "Midnight City") || !strings.Contains(p1, "1:42") {
		t.Fatalf("compact P1 is not the title line: %q", p1)
	}
	if !strings.Contains(p2, "%") {
		t.Fatalf("compact P2 lost the volume: %q", p2)
	}
	// The hero body can name the source; the compact player block must not.
	if strings.Contains(p1+"\n"+p2, "youtube") {
		t.Fatalf("compact player must drop the source: %q / %q", p1, p2)
	}
}

func TestCompactThreshold(t *testing.T) {
	m := newTestModel(t, 100, 30)
	if m.compact() {
		t.Fatal("100x30 should not be compact")
	}
	m.width, m.height = 70, 30
	if !m.compact() {
		t.Fatal("width < 76 must be compact")
	}
	m.width, m.height = 100, 12
	if !m.compact() {
		t.Fatal("height < 18 must be compact")
	}
	m.width, m.height = 80, 24
	if m.compact() {
		t.Fatal("80x24 is a normal terminal")
	}
}

// ── helpers ─────────────────────────────────────────────────────────────────

// newTestPlayer returns a player that is never started, so a unit test can
// never spawn an mpv process.
func newTestPlayer() *player.Player { return player.New() }

func newTestModel(t *testing.T, w, h int) Model {
	t.Helper()
	m := New(Deps{
		Player:   newTestPlayer(),
		Theme:    "terminal",
		Debounce: 10,
	})
	m.width, m.height = w, h
	return m
}

func withResults(m Model, query string, items ...models.Song) Model {
	m.search.query = query
	m.search.term = query
	m.search.bySource = map[string][]models.Song{search.SourceYouTube: items}
	m.clampCursors()
	return m
}

var _ = strings.TrimSpace

// A highlighted track deep in a long group must stay visible: the list
// scrolls instead of pushing the selection off screen.
func TestResultsScrollToKeepSelectionVisible(t *testing.T) {
	var items []models.Song
	for i := 0; i < 40; i++ {
		items = append(items, models.Song{
			Source: models.SourceYouTube,
			Title:  "track " + itoa(i),
		})
	}

	for cursor := 0; cursor < len(items); cursor++ {
		m := results(newTestModel(t, 100, 18), "x", items...)
		m.tabPos = cursor

		out := ScreenshotWith(m, 100, 18, "terminal")
		want := "track " + itoa(cursor)
		if !strings.Contains(out, want) {
			t.Fatalf("cursor %d: the highlighted track %q is not visible:\n%s", cursor, want, out)
		}
	}
}

// ScreenshotWith renders an existing model (used for cursor-dependent checks).
func ScreenshotWith(m Model, w, h int, theme string) string {
	m.width, m.height = w, h
	if m.styles.Header.GetForeground() == nil && theme != "" {
		m.themeIdx = ThemeIndex(theme)
		m.styles = NewStyles(themes[m.themeIdx])
	}
	m.clampCursors()
	return m.View()
}
