package ui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// plain strips SGR sequences so a test can assert on what a human sees.
var sgr = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func plain(s string) string { return sgr.ReplaceAllString(s, "") }

func hasBraille(s string) bool {
	for _, r := range s {
		if r >= 0x2800 && r <= 0x28FF {
			return true
		}
	}
	return false
}

// The 100-column welcome body: 21 rows with a hero, three 32×9 bordered panels
// and the resume block, without long stretches of nothing.
func TestWelcomeFullLayout(t *testing.T) {
	const w, h = 100, 28
	m := screenshotModel("welcome", w, h, "terminal")
	m.bigPlayer = false // the full-panel layout needs the 3-row player
	out := m.View()
	lines := strings.Split(out, "\n")
	if len(lines) != h {
		t.Fatalf("rendered %d lines, want %d", len(lines), h)
	}

	// Body rows 5-13 are screen rows 8-16 (indices 7-15).
	top := plain(lines[7])
	if !strings.Contains(top, "empezar") || !strings.Contains(top, "tus fuentes") || !strings.Contains(top, "atajos") {
		t.Fatalf("the three panel titles are missing: %q", top)
	}
	bottom := plain(lines[15])
	if strings.Count(top, "╭") != 3 || strings.Count(top, "╮") != 3 || strings.Count(bottom, "╰") != 3 {
		t.Fatalf("the panel borders do not close:\n%s\n%s", top, bottom)
	}
	// Three boxes of 32 cells separated by one: they start at cells 1, 34, 67.
	var starts []int
	for off := 0; ; {
		j := strings.Index(top[off:], "╭")
		if j < 0 {
			break
		}
		starts = append(starts, lipgloss.Width(top[:off+j]))
		off += j + len("╭")
	}
	if len(starts) != 3 || starts[0] != 1 || starts[1] != 34 || starts[2] != 67 {
		t.Fatalf("panel starts %v, want [1 34 67]", starts)
	}
	if got := strings.Count(plain(lines[8]), "│"); got != 6 {
		t.Fatalf("interior row has %d side borders, want 6", got)
	}

	// No more than two blank body rows in a row.
	run := 0
	for i := 3; i <= 23; i++ {
		if strings.TrimSpace(plain(lines[i])) == "" {
			run++
			if run > 2 {
				t.Fatalf("body has %d blank rows in a row around line %d", run, i+1)
			}
			continue
		}
		run = 0
	}

	// The bottom block is populated from real listening state.
	if !strings.Contains(plain(lines[17]), "seguir escuchando") {
		t.Fatalf("missing the resume heading: %q", plain(lines[17]))
	}
	for _, want := range []string{"Strobe", "Midnight City", "Redbone"} {
		if !strings.Contains(out, want) {
			t.Fatalf("resume list is missing %q", want)
		}
	}
}

// The playing hero at 100 columns: cover on the left, H1 title on body row 3,
// artist, album and source beside it.
func TestWelcomePlayingHero(t *testing.T) {
	const w, h = 100, 28
	out := Screenshot("welcome-playing", w, h, "terminal")
	lines := strings.Split(out, "\n")
	if len(lines) != h {
		t.Fatalf("rendered %d lines, want %d", len(lines), h)
	}

	titleLine := plain(lines[5]) // body row 3
	if !strings.Contains(titleLine, "Midnight City") {
		t.Fatalf("body row 3 is not the H1: %q", titleLine)
	}
	if idx := strings.Index(titleLine, "Midnight City"); lipgloss.Width(titleLine[:idx]) != 23 {
		t.Fatalf("title starts at cell %d, want 24 (gutter + cover 20 + gap)",
			lipgloss.Width(titleLine[:idx])+1)
	}
	if !hasBraille(titleLine) {
		t.Fatalf("W >= 88 should draw the braille cover: %q", titleLine)
	}
	for i, want := range []string{"M83", "Hurry Up, We're Dreaming", "youtube"} {
		if !strings.Contains(plain(lines[6+i]), want) {
			t.Fatalf("hero row %d missing %q: %q", i+4, want, plain(lines[6+i]))
		}
	}
	if !strings.Contains(out, "a continuación") {
		t.Fatal("the queue heading is missing")
	}
}

// Below 88 columns the hero must drop the cover but keep the text.
func TestWelcomePlayingNoCoverNarrow(t *testing.T) {
	out := Screenshot("welcome-playing", 80, 24, "terminal")
	if hasBraille(out) {
		t.Fatalf("W < 88 must not draw a cover:\n%s", out)
	}
	lines := strings.Split(out, "\n")
	if len(lines) < 6 || !strings.Contains(plain(lines[5]), "Midnight City") {
		t.Fatalf("text hero title missing:\n%s", out)
	}
}

// Compact and narrow welcome bodies: no panels, real source state and the next
// action on every size that has a body.
func TestWelcomeCompactAndNarrow(t *testing.T) {
	for _, size := range []struct{ w, h int }{{64, 16}, {40, 14}} {
		out := Screenshot("welcome", size.w, size.h, "terminal")
		if strings.Contains(out, "╭") {
			t.Fatalf("%dx%d must not draw panels:\n%s", size.w, size.h, out)
		}
		for _, want := range []string{"minitone", "escribí"} {
			if !strings.Contains(out, want) {
				t.Fatalf("%dx%d missing %q:\n%s", size.w, size.h, want, out)
			}
		}
		for i, line := range strings.Split(out, "\n") {
			if lipgloss.Width(line) > size.w {
				t.Fatalf("%dx%d: line %d overflows", size.w, size.h, i+1)
			}
		}
	}
}

// With no history and no queue, the bottom becomes the first-run checklist of
// actions instead of blank rows.
func TestWelcomeEmptyResumeIsChecklist(t *testing.T) {
	m := newTestModel(t, 100, 28)
	out := ScreenshotWith(m, 100, 28, "terminal")
	if !strings.Contains(out, "para empezar") {
		t.Fatalf("empty welcome should offer first steps:\n%s", out)
	}
	if !strings.Contains(out, "escanea la biblioteca local") {
		t.Fatalf("the checklist is missing its scan action:\n%s", out)
	}
}

// With the expanded player the body drops to 13 rows; the welcome must degrade
// to the compact layout instead of clipping the panels.
func TestWelcomeDegradesWithBigPlayer(t *testing.T) {
	m := screenshotModel("welcome", 100, 28, "terminal")
	if !m.expanded() {
		t.Fatal("the welcome fixture should start expanded")
	}
	out := m.View()
	if strings.Contains(out, "╭") {
		t.Fatalf("the 13-row body cannot fit the 9-row panels:\n%s", out)
	}
	for i, line := range strings.Split(out, "\n") {
		if lipgloss.Width(line) > 100 {
			t.Fatalf("line %d overflows: %q", i+1, line)
		}
	}
	if !strings.Contains(out, "minitone") || !strings.Contains(out, "escribí") {
		t.Fatalf("degraded welcome lost its identity/actions:\n%s", out)
	}
}
