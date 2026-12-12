package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ldgnu/minitone/internal/spectrum"
)

// The expanded player is a fixed 11-row block: rule, seven rows of
// cover/info/queue, transport and two spectrum rows.
func TestBigPlayerLayout(t *testing.T) {
	const w, h = 100, 28
	out := Screenshot("bigplayer", w, h, "terminal")
	lines := strings.Split(out, "\n")
	if len(lines) != h {
		t.Fatalf("rendered %d lines, want %d", len(lines), h)
	}
	for i, line := range lines {
		if got := lipgloss.Width(line); got > w {
			t.Fatalf("line %d is %d cells wide", i+1, got)
		}
	}

	// Rows 17-27 are the player; row 28 is the footer.
	if !strings.Contains(lines[16], "now playing") || !strings.Contains(lines[16], "ctrl+b cerrar") {
		t.Fatalf("first player row is not the mode rule: %q", lines[16])
	}

	// The columns: gutter + cover 22 + gap + info 46 + gap + queue 28 + gutter.
	infoAt := strings.Index(lines[17], "Instant Crush")
	if infoAt < 0 {
		t.Fatalf("title missing from the info column:\n%s", lines[17])
	}
	if got := lipgloss.Width(lines[17][:infoAt]); got != 24 {
		t.Fatalf("info column starts at cell %d, want 24 (gutter + cover 22 + gap)", got)
	}
	queueAt := strings.Index(lines[17], "a continuación")
	if queueAt < 0 {
		t.Fatalf("queue header missing:\n%s", lines[17])
	}
	if got := lipgloss.Width(lines[17][:queueAt]); got != 71 {
		t.Fatalf("queue column starts at cell %d, want 71 (24 + info 46 + gap)", got)
	}

	// Six upcoming tracks under the header.
	for _, title := range []string{
		"Get Lucky", "One More Time", "Around the World",
		"Starboy", "Digital Love", "Harder, Better, Faster, St",
	} {
		if !strings.Contains(out, title) {
			t.Fatalf("queue is missing %q", title)
		}
	}

	// Transport row and the two spectrum rows.
	if !strings.Contains(lines[24], "2:17") || !strings.Contains(lines[24], "5:37") {
		t.Fatalf("transport row lost the clock: %q", lines[24])
	}
	if !strings.ContainsAny(lines[25]+lines[26], "▁▂▃▄▅▆▇█") {
		t.Fatalf("no spectrum rows drawn:\n%s\n%s", lines[25], lines[26])
	}
}

// Below 72x20 the player must not grow: it keeps the short bar and says why.
func TestBigPlayerRefusesSmallTerminal(t *testing.T) {
	m := newTestModel(t, 64, 16)
	if cmd := m.openPlayer(); cmd != nil {
		t.Fatal("a small terminal should not start the capture")
	}
	if m.bigPlayer {
		t.Fatal("bigPlayer must stay off below 72x20")
	}
	if !strings.Contains(m.notice.text, "player grande necesita 72×20") {
		t.Fatalf("missing the size notice: %+v", m.notice)
	}

	out := m.View()
	if strings.Contains(out, "now playing") {
		t.Fatalf("small terminal drew the expanded player:\n%s", out)
	}
	for i, line := range strings.Split(out, "\n") {
		if lipgloss.Width(line) > 64 {
			t.Fatalf("line %d overflows at 64 columns", i+1)
		}
	}
}

// The collapsed-after-bigplayer scenario is the visual counterpart of the unit
// test below: the bar is short again and the spectrum is gone.
func TestCollapsedBigPlayerScenario(t *testing.T) {
	out := Screenshot("bigplayer-collapsed", 100, 28, "terminal")
	lines := strings.Split(out, "\n")
	if len(lines) != 28 {
		t.Fatalf("rendered %d lines, want 28", len(lines))
	}
	if strings.Contains(out, "now playing") {
		t.Fatalf("collapsed player still shows the mode rule:\n%s", out)
	}
	if strings.ContainsAny(out, "▁▂▃▄▅▆▇") {
		t.Fatalf("collapsed player left spectrum bars:\n%s", out)
	}
	if !strings.Contains(lines[24], "Instant Crush") {
		t.Fatalf("the fixed bar did not come back: %q", lines[24])
	}
}

// Opening the player starts the audio capture; collapsing it must release the
// stream and drop the last frame, so no frozen bars survive.
func TestBigPlayerSpectrumLifecycle(t *testing.T) {
	m := newTestModel(t, 100, 28)
	var started, stopped int
	ch := make(chan [spectrum.BANDS]float32)
	m.startSpectrum = func() (<-chan [spectrum.BANDS]float32, error) {
		started++
		return ch, nil
	}
	m.stopSpectrum = func() { stopped++ }

	cmd := m.openPlayer()
	if cmd == nil {
		t.Fatal("openPlayer should ask for the audio capture")
	}
	updated, _ := m.Update(cmd())
	m = updated.(Model)
	if started != 1 || m.spec == nil {
		t.Fatalf("capture not started: started=%d spec=%v", started, m.spec)
	}
	if !m.expanded() {
		t.Fatal("100x28 should expand")
	}

	// Pretend a loud frame landed.
	for i := range m.bars {
		m.bars[i] = 0.9
	}
	if !strings.ContainsAny(m.View(), "▁▂▃▄▅▆▇") {
		t.Fatal("the expanded player should draw the frame")
	}

	// Ctrl+B folds it back.
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	m = updated.(Model)
	if m.bigPlayer {
		t.Fatal("ctrl+b did not collapse the player")
	}
	if stopped != 1 || m.spec != nil {
		t.Fatalf("capture not released: stopped=%d spec=%v", stopped, m.spec)
	}
	for i, v := range m.bars {
		if v != 0 {
			t.Fatalf("bar %d kept the last frame (%v)", i, v)
		}
	}
	if strings.ContainsAny(m.View(), "▁▂▃▄▅▆▇") {
		t.Fatal("collapsed player left frozen spectrum bars")
	}
}

// The startup default only expands when the terminal fits, and can be turned
// off in the config.
func TestBigPlayerStartupDefault(t *testing.T) {
	m := New(Deps{Player: newTestPlayer(), Theme: "terminal", BigPlayer: true})
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	m = next.(Model)
	if !m.bigPlayer || !m.expanded() {
		t.Fatalf("100x28 should start expanded: bigPlayer=%v", m.bigPlayer)
	}

	small := New(Deps{Player: newTestPlayer(), Theme: "terminal", BigPlayer: true})
	next, _ = small.Update(tea.WindowSizeMsg{Width: 64, Height: 16})
	small = next.(Model)
	if small.bigPlayer {
		t.Fatal("64x16 must keep the three-row player")
	}

	off := New(Deps{Player: newTestPlayer(), Theme: "terminal", BigPlayer: false})
	next, _ = off.Update(tea.WindowSizeMsg{Width: 100, Height: 28})
	off = next.(Model)
	if off.bigPlayer {
		t.Fatal("big_player=false must keep the three-row player")
	}
}

func BenchmarkBigPlayerView(b *testing.B) {
	m := screenshotModel("bigplayer", 100, 28, "terminal")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m.View()
	}
}
