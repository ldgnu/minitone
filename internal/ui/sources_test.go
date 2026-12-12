package ui

import (
	"strings"
	"testing"

	"github.com/ldgnu/minitone/internal/search"
)

// The welcome hides unconfigured sources entirely and offers one door.
func TestWelcomeHidesUnconfiguredSources(t *testing.T) {
	for _, big := range []bool{true, false} {
		m := screenshotModel("welcome", 100, 28, "terminal")
		m.bigPlayer = big
		out := m.View()
		if strings.Contains(out, "✕") {
			t.Fatalf("welcome still shows a ✕ row:\n%s", out)
		}
		if strings.Contains(out, "sin configurar") {
			t.Fatalf("welcome lists an unconfigured source:\n%s", out)
		}
		if !strings.Contains(out, "fuentes · ctrl+g") {
			t.Fatalf("welcome lost the ctrl+g access line:\n%s", out)
		}
		if !strings.Contains(out, "youtube") || !strings.Contains(out, "radio") {
			t.Fatalf("welcome lost the configured sources:\n%s", out)
		}
	}
}

func TestSourcesPanelListsAndEdits(t *testing.T) {
	initial := SourceSettings{
		NavidromeURL: "https://music.example", NavidromeUser: "javi", NavidromePass: "secret",
	}
	var saved SourceSettings
	m := New(Deps{
		Player:      newTestPlayer(),
		Theme:       "terminal",
		Sources:     initial,
		SaveSources: func(s SourceSettings) (string, error) { saved = s; return "ok", nil },
	})
	m.width, m.height = 100, 28
	m.focus = FocusList
	m.sources = []search.Source{{Name: search.SourceNavidrome, Enabled: true}}

	m = press(t, m, "ctrl+g")
	if m.panel != PanelSources {
		t.Fatalf("ctrl+g opened %v, want sources", m.panel)
	}
	out := m.View()
	for _, want := range []string{"navidrome · listo", "local · sin configurar", "navidrome_url", "navidrome_user", "navidrome_pass", "library_paths"} {
		if !strings.Contains(out, want) {
			t.Fatalf("panel missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "secret") {
		t.Fatalf("the password is visible:\n%s", out)
	}
	if !strings.Contains(out, "••••") {
		t.Fatalf("the stored password is not masked:\n%s", out)
	}

	// Edit the URL: enter, type, enter.
	m.panelCursor = 5
	m = press(t, m, "enter")
	if !m.srcEdit.active {
		t.Fatal("enter did not start editing")
	}
	for range []rune(initial.NavidromeURL) {
		m = press(t, m, "backspace")
	}
	for _, k := range []string{"h", "t", "t", "p", ":", "/", "/", "n"} {
		m = press(t, m, k)
	}
	if !strings.Contains(m.View(), "http://n") {
		t.Fatalf("the URL buffer is not visible while editing:\n%s", m.View())
	}
	m = press(t, m, "enter")
	if saved.NavidromeURL != "http://n" {
		t.Fatalf("saved URL = %q", saved.NavidromeURL)
	}

	// Password: typed text is never drawn, and an empty edit keeps the old one.
	m.panelCursor = 7
	m = press(t, m, "enter")
	for _, k := range []string{"n", "e", "w"} {
		m = press(t, m, k)
	}
	out = m.View()
	if strings.Contains(out, "new") || strings.Contains(out, "secret") {
		t.Fatalf("a password was drawn:\n%s", out)
	}
	if !strings.Contains(out, "••••") {
		t.Fatalf("the edit buffer is not masked:\n%s", out)
	}
	m = press(t, m, "enter")
	if saved.NavidromePass != "new" {
		t.Fatalf("saved password = %q", saved.NavidromePass)
	}
	m = press(t, m, "enter") // edit again; commit nothing
	m = press(t, m, "enter")
	if saved.NavidromePass != "new" {
		t.Fatalf("an empty password edit replaced the stored one: %q", saved.NavidromePass)
	}

	// Library paths are a : separated list.
	m.panelCursor = 8
	m = press(t, m, "enter")
	for _, k := range []string{"/", "a", ":", "/", "b"} {
		m = press(t, m, k)
	}
	m = press(t, m, "enter")
	if len(saved.LibraryPaths) != 2 || saved.LibraryPaths[0] != "/a" || saved.LibraryPaths[1] != "/b" {
		t.Fatalf("saved paths = %v", saved.LibraryPaths)
	}

	m = press(t, m, "esc")
	if m.panel != PanelNone {
		t.Fatalf("esc did not close the panel: %v", m.panel)
	}
}

func TestSourcesPanelScreenshot(t *testing.T) {
	out := Screenshot("fuentes", 100, 28, "terminal")
	for _, want := range []string{"navidrome · listo", "local · sin configurar", "apple · no conectado", "••••"} {
		if !strings.Contains(out, want) {
			t.Fatalf("fuentes scenario missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "secret") {
		t.Fatalf("fuentes scenario leaked the password:\n%s", out)
	}
}

func TestSourcesKeyHasNoCollision(t *testing.T) {
	m := newTestModel(t, 100, 28)
	if m.keys.Sources.key != "ctrl+g" {
		t.Fatalf("sources key = %q", m.keys.Sources.key)
	}
	m = press(t, m, "ctrl+g")
	if m.panel != PanelSources {
		t.Fatal("ctrl+g did not open the panel")
	}
	m = press(t, m, "ctrl+g")
	if m.panel != PanelNone {
		t.Fatal("ctrl+g did not toggle the panel closed")
	}
}
