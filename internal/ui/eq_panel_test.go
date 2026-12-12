package ui

import (
	"strings"
	"testing"

	"github.com/ldgnu/minitone/internal/eq"
	"github.com/ldgnu/minitone/internal/player"
)

// eqSpy keeps the real controller and records the applied curve.
type eqSpy struct {
	player.Controller
	gains  [10]int
	preamp int
	calls  int
}

func (s *eqSpy) SetEQ(gains [10]int, preamp int) {
	s.gains, s.preamp = gains, preamp
	s.calls++
}

func TestEQPanelSaves(t *testing.T) {
	spy := &eqSpy{Controller: newTestPlayer()}
	var saved eq.Settings
	m := New(Deps{
		Player: spy,
		Theme:  "terminal",
		EQ:     eq.Normalize("flat", nil, 0),
		SaveEQ: func(s eq.Settings) error { saved = s; return nil },
	})
	m.width, m.height = 100, 28
	m.focus = FocusList
	startCalls := spy.calls

	m = press(t, m, "ctrl+e")
	if m.panel != PanelEQ {
		t.Fatalf("ctrl+e opened %v, want eq", m.panel)
	}
	m = press(t, m, "p")
	if m.eqDraft.Preset != "rock" {
		t.Fatalf("p preset = %q, want rock", m.eqDraft.Preset)
	}

	m = press(t, m, "down") // select 32 Hz
	m = press(t, m, "left") // +1 dB -> custom
	if m.eqDraft.Preset != "custom" {
		t.Fatalf("manual change preset = %q, want custom", m.eqDraft.Preset)
	}
	m = press(t, m, "enter")

	if saved.Preset != "custom" || saved.Gains[0] != 5 || saved.Preamp != -3 {
		t.Fatalf("saved = %+v", saved)
	}
	if spy.calls != startCalls+1 || spy.gains[0] != 5 || spy.preamp != -3 {
		t.Fatalf("player curve = %v/%d (calls %d)", spy.gains, spy.preamp, spy.calls)
	}

	m = press(t, m, "esc")
	if m.panel != PanelNone {
		t.Fatalf("esc left panel %v", m.panel)
	}
}

// The horizontal arrows change the gain; the vertical ones move the cursor.
func TestEQPanelArrowRoles(t *testing.T) {
	m := New(Deps{Player: newTestPlayer(), Theme: "terminal", EQ: eq.Normalize("flat", nil, 0)})
	m.width, m.height = 100, 28
	m.focus = FocusList
	m = press(t, m, "ctrl+e")

	m = press(t, m, "right") // preamp down, cursor stays
	if m.eqCursor != 0 || m.eqDraft.Preamp != -1 || m.eqDraft.Gains[0] != 0 {
		t.Fatalf("right: cursor %d preamp %d gain %d", m.eqCursor, m.eqDraft.Preamp, m.eqDraft.Gains[0])
	}
	m = press(t, m, "down") // select 32 Hz, gain stays
	if m.eqCursor != 1 || m.eqDraft.Gains[0] != 0 {
		t.Fatalf("down: cursor %d gain %d", m.eqCursor, m.eqDraft.Gains[0])
	}
	m = press(t, m, "left") // +1 dB, custom
	if m.eqDraft.Gains[0] != 1 || m.eqDraft.Preset != "custom" {
		t.Fatalf("left: gain %d preset %q", m.eqDraft.Gains[0], m.eqDraft.Preset)
	}
	m = press(t, m, "up") // back to preamp, gain unchanged
	if m.eqCursor != 0 || m.eqDraft.Gains[0] != 1 {
		t.Fatalf("up: cursor %d gain %d", m.eqCursor, m.eqDraft.Gains[0])
	}
}

func TestEQPanelFooters(t *testing.T) {
	out := Screenshot("eq", 100, 28, "terminal")
	lines := strings.Split(out, "\n")
	footer := lines[len(lines)-1]
	want := "←→ dB · ↑↓ banda · p preset · " + "enter guardar · esc cerrar"
	if !strings.Contains(footer, want) {
		t.Fatalf("panel footer = %q, want %q", footer, want)
	}
}

// The text hero must use the same source · codec · bitrate string as the big
// player, not just the bitrate.
func TestHeroTextUsesQuality(t *testing.T) {
	hero := Screenshot("welcome-playing", 80, 24, "terminal")
	if !strings.Contains(hero, "youtube · opus 320k") {
		t.Fatalf("hero quality = missing codec:\n%s", hero)
	}
}

func TestEQPanelEscDiscardsDraft(t *testing.T) {
	m := New(Deps{Player: newTestPlayer(), Theme: "terminal", EQ: eq.Normalize("flat", nil, 0)})
	m.width, m.height = 100, 28
	m.focus = FocusList

	m = press(t, m, "ctrl+e")
	m = press(t, m, "p") // rock in the draft
	m = press(t, m, "esc")
	m = press(t, m, "ctrl+e")
	if m.eqDraft.Preset != "flat" {
		t.Fatalf("esc saved/kept the draft: %q", m.eqDraft.Preset)
	}
}

func TestEQPanel40Columns(t *testing.T) {
	out := Screenshot("eq", 40, 14, "terminal")
	for _, want := range []string{"ecualizador", "preamp", "preset: rock"} {
		if !strings.Contains(out, want) {
			t.Fatalf("eq@40 missing %q:\n%s", want, out)
		}
	}
	for i, line := range strings.Split(out, "\n") {
		if len([]rune(line)) > 40 {
			t.Fatalf("line %d overflows: %q", i+1, line)
		}
	}
}

func TestEQPanelToggles(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m = press(t, m, "ctrl+e")
	if m.panel != PanelEQ {
		t.Fatal("ctrl+e did not open the eq")
	}
	m = press(t, m, "ctrl+e")
	if m.panel != PanelNone {
		t.Fatal("ctrl+e did not close the eq")
	}
}
