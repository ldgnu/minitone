package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestThemeIndex(t *testing.T) {
	if ThemeIndex("nord") < 0 {
		t.Fatal()
	}
	if themes[ThemeIndex("NORD")].Name != "nord" {
		t.Fatal("case insensitive")
	}
	if themes[ThemeIndex("")].Name != "terminal" {
		t.Fatal("default terminal (system)")
	}
	if themes[ThemeIndex("nope")].Name != "terminal" {
		t.Fatal("unknown default terminal")
	}
}

func TestRenderProgressBar(t *testing.T) {
	s := renderProgressBar(10, 0.5)
	if len([]rune(s)) != 10 {
		t.Fatalf("len %d: %q", len([]rune(s)), s)
	}
	s = renderProgressBar(5, -1)
	if len([]rune(s)) != 5 {
		t.Fatal()
	}
	s = renderProgressBar(5, 2)
	if len([]rune(s)) != 5 {
		t.Fatal()
	}
}

func TestThemeNamesAreStable(t *testing.T) {
	want := []string{
		"terminal", "fallout", "tokyonight", "everforest", "catppuccin",
		"gruvbox", "nord", "kanagawa", "dracula", "monochrome", "amber",
	}
	if len(themes) != len(want) {
		t.Fatalf("themes = %d, want %d", len(themes), len(want))
	}
	for i, name := range want {
		if themes[i].Name != name {
			t.Fatalf("themes[%d] = %q, want %q", i, themes[i].Name, name)
		}
	}
}

func TestThemeNormalization(t *testing.T) {
	// terminal is explicit ANSI-16 now, not a bag of empty roles.
	term := themes[ThemeIndex("terminal")]
	for _, tc := range []struct {
		name string
		got  lipgloss.Color
		want lipgloss.Color
	}{
		{"primary", term.Primary, lipgloss.Color("6")},
		{"dimmed", term.Dimmed, lipgloss.Color("8")},
		{"highlight", term.Highlight, lipgloss.Color("3")},
		{"error", term.Error, lipgloss.Color("1")},
		{"progress", term.Progress, lipgloss.Color("2")},
		{"progress_bg", term.ProgressBg, lipgloss.Color("8")},
	} {
		if tc.got != tc.want {
			t.Fatalf("terminal %s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
	if s := NewStyles(term); s.Selected.GetForeground() == lipgloss.Color("") {
		t.Fatal("terminal still has no selection colour")
	}

	// A theme with only Active gets the documented fallbacks: Primary →
	// Active, Highlight → Primary, Progress → Primary, ProgressBg → Primary
	// (Dimmed is empty here).
	s := NewStyles(Theme{Active: lipgloss.Color("2")})
	for _, tc := range []struct {
		name string
		got  lipgloss.Style
	}{
		{"selected", s.Selected},
		{"cursor", s.CursorMark},
		{"progress", s.ProgressFilled},
		{"knob", s.ProgressKnob},
		{"progress_bg", s.ProgressEmpty},
	} {
		if got := tc.got.GetForeground(); got != lipgloss.Color("2") {
			t.Fatalf("%s = %v, want the Active fallback", tc.name, got)
		}
	}

	// fallout and monochrome are finally different palettes.
	f, mono := themes[ThemeIndex("fallout")], themes[ThemeIndex("monochrome")]
	if f.Primary == mono.Primary || f.Highlight == mono.Highlight {
		t.Fatalf("fallout and monochrome still share a palette: %+v / %+v", f, mono)
	}
	if f.Primary != lipgloss.Color("#00FF41") || mono.Primary != lipgloss.Color("#E6E6E6") {
		t.Fatalf("unexpected palettes: fallout primary %q, monochrome primary %q", f.Primary, mono.Primary)
	}
}

// Every theme must produce the same usable screen: the selection mark and a
// filled progress bar, with no line wider than the terminal.
func TestAllThemesRenderSearch(t *testing.T) {
	for _, th := range themes {
		out := Screenshot("search", 100, 28, th.Name)
		for _, want := range []string{"12 resultados", "▸ 1 A.M Study Music", "█"} {
			if !strings.Contains(out, want) {
				t.Fatalf("%s: search screen missing %q", th.Name, want)
			}
		}
		for i, line := range strings.Split(out, "\n") {
			if lipgloss.Width(line) > 100 {
				t.Fatalf("%s: line %d overflows", th.Name, i+1)
			}
		}
	}
}
