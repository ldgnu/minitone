package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/player"
	"github.com/ldgnu/minitone/internal/queue"
	"github.com/ldgnu/minitone/internal/search"
)

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "space":
		return tea.KeyMsg{Type: tea.KeySpace}
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}
	}
	if s == "shift+tab" {
		return tea.KeyMsg{Type: tea.KeyShiftTab}
	}
	if s == "shift+left" {
		return tea.KeyMsg{Type: tea.KeyShiftLeft}
	}
	if s == "shift+right" {
		return tea.KeyMsg{Type: tea.KeyShiftRight}
	}
	if s == "ctrl+right" {
		return tea.KeyMsg{Type: tea.KeyCtrlRight}
	}
	if s == "ctrl+left" {
		return tea.KeyMsg{Type: tea.KeyCtrlLeft}
	}
	if strings.HasPrefix(s, "ctrl+") && len(s) == 6 {
		if t, ok := ctrlKeys[s[5:]]; ok {
			return tea.KeyMsg{Type: t}
		}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// ctrlKeys maps a ctrl+<letter> name to Bubble Tea's key type, so the tests
// exercise exactly what a real terminal produces.
var ctrlKeys = map[string]tea.KeyType{
	"a": tea.KeyCtrlA, "c": tea.KeyCtrlC, "f": tea.KeyCtrlF, "h": tea.KeyCtrlH,
	"j": tea.KeyCtrlJ, "k": tea.KeyCtrlK, "l": tea.KeyCtrlL, "n": tea.KeyCtrlN,
	"o": tea.KeyCtrlO, "p": tea.KeyCtrlP, "r": tea.KeyCtrlR, "s": tea.KeyCtrlS,
	"t": tea.KeyCtrlT, "u": tea.KeyCtrlU, "v": tea.KeyCtrlV, "y": tea.KeyCtrlY,
	"d": tea.KeyCtrlD, "b": tea.KeyCtrlB, "x": tea.KeyCtrlX, "g": tea.KeyCtrlG,
}

// press sends a key and returns the updated model.
func press(t *testing.T, m Model, k string) Model {
	t.Helper()
	next, _ := m.Update(key(k))
	got, ok := next.(Model)
	if !ok {
		t.Fatalf("Update returned %T", next)
	}
	return got
}

func results(m Model, query string, items ...models.Song) Model {
	m.search.query = query
	m.search.term = query
	m.search.bySource = map[string][]models.Song{search.SourceYouTube: items}
	m.search.pending = map[string]bool{}
	m.search.failures = map[string]error{}
	m.search.running = false
	m.focus = FocusList
	m.clampCursors()
	return m
}

func song(title string) models.Song {
	return models.Song{ID: "yt:" + title, Source: models.SourceYouTube, Title: title}
}

// ── the acceptance criterion: q must always close the app ───────────────────

func TestQAlwaysQuits(t *testing.T) {
	cases := []struct {
		name  string
		setup func(Model) Model
		key   string
	}{
		{"empty search", func(m Model) Model { return m }, "q"},
		{"with results", func(m Model) Model {
			return results(m, "lofi", song("a"), song("b"), song("c"))
		}, "q"},
		{"queue tab", func(m Model) Model {
			m = results(m, "lofi", song("a"))
			m.queue.Add(song("a"))
			m.tab = tabQueue
			return m
		}, "q"},
		{"history tab", func(m Model) Model {
			m.tab = tabHistory
			return m
		}, "q"},
		{"library panel", func(m Model) Model {
			m.panel = PanelLibrary
			return m
		}, "q"},
		// The help menu is the exception: q closes the menu, not the app. It
		// has its own test below.
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := c.setup(newTestModel(t, 100, 30))
			_, cmd := m.Update(key(c.key))
			if cmd == nil {
				t.Fatalf("%q did not quit", c.key)
			}
			if msg := cmd(); msg == nil {
				t.Fatal("expected tea.QuitMsg")
			} else if _, ok := msg.(tea.QuitMsg); !ok {
				t.Fatalf("expected QuitMsg, got %T", msg)
			}
		})
	}
}

// Regression: typing "q" into a search term must type a "q", not quit.
func TestQTypesInSearchWhenQueryIsPresent(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.search.query = "lofi"
	m.search.term = "lofi"

	next, cmd := m.Update(key("q"))
	got := next.(Model)
	if cmd != nil {
		if _, isQuit := cmd().(tea.QuitMsg); isQuit {
			t.Fatal("typing q inside a search query must not quit")
		}
	}
	if !strings.HasSuffix(got.search.query, "q") {
		t.Fatalf("query = %q, want it to end in q", got.search.query)
	}
}

func TestCtrlCAlwaysQuits(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.search.query = "lofi"
	_, cmd := m.Update(key("ctrl+c"))
	if cmd == nil {
		t.Fatal("ctrl+c must quit even with a query")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("expected QuitMsg")
	}
}

// ── letters type in search focus ────────────────────────────────────────────

func TestEveryPrintableGoesToQueryInSearchFocus(t *testing.T) {
	// Every letter, including the ones used as actions in list focus.
	// "q" is excluded only when the box is empty, where it means "quit".
	// Excluded: q (quits on an empty box) and ? (opens help) — both have their
	// own tests below.
	for _, r := range "abcdefghijklmnpstuvwxyzABCPSTUVWXYZ0123456789 ./" {
		m := newTestModel(t, 100, 30)
		got := press(t, m, string(r))
		if got.search.query != string(r) {
			t.Fatalf("key %q produced query %q, want %q", r, got.search.query, r)
		}
	}

	// Once a query exists, "q" and "-" are ordinary characters again.
	m := newTestModel(t, 100, 30)
	m = press(t, m, "l")
	got := press(t, m, "q")
	if got.search.query != "lq" {
		t.Fatalf("q inside a query should type, got %q", got.search.query)
	}

	got = press(t, got, "-")
	if got.search.query != "lq-" {
		t.Fatalf("dash must be typeable inside a query, got %q", got.search.query)
	}
}

// "?" is the portable help key (ctrl+/ is not reported by every terminal), so
// it opens help instead of ending up in the query.
func TestQuestionMarkOpensHelp(t *testing.T) {
	for _, focus := range []Focus{FocusSearch, FocusList} {
		m := newTestModel(t, 100, 30)
		m.focus = focus
		m = press(t, m, "?")
		if m.panel != PanelHelp {
			t.Fatalf("focus %v: ? did not open help (panel=%v)", focus, m.panel)
		}
		if m.search.query != "" {
			t.Fatalf("focus %v: ? was typed into the query: %q", focus, m.search.query)
		}
		// esc closes it and restores the focus.
		m = press(t, m, "esc")
		if m.panel != PanelNone {
			t.Fatalf("esc did not close help")
		}
		if m.focus != focus {
			t.Fatalf("focus restored to %v, want %v", m.focus, focus)
		}
	}
}

func TestHelpToggles(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m = press(t, m, "?")
	if m.panel != PanelHelp {
		t.Fatal("? did not open help")
	}
	m = press(t, m, "?")
	if m.panel != PanelNone {
		t.Fatal("pressing ? again should close help")
	}
}

func TestSpaceIsTypedNotPlayed(t *testing.T) {
	// Otherwise "lofi girl" is impossible to search for.
	m := newTestModel(t, 100, 30)
	for _, r := range "lofi girl" {
		m = press(t, m, string(r))
	}
	if m.search.query != "lofi girl" {
		t.Fatalf("query %q", m.search.query)
	}
}

// Letters in list focus are text now: they focus the filter, insert the rune
// and never touch the selected row. q and g/G are the documented exceptions.
func TestLettersAreTextInListFocus(t *testing.T) {
	for _, key := range []string{"a", "A", "f", "i", "d", "c", "j", "k", "s", "v"} {
		m := results(newTestModel(t, 100, 30), "", song("one"), song("two"))
		m.queue.Add(song("one"))
		queueLen, favsLen := m.queue.Len(), m.favs.Len()
		before := m.tabPos

		m = press(t, m, key)
		if m.focus != FocusSearch {
			t.Errorf("%q did not move the focus to the filter: %v", key, m.focus)
		}
		if !strings.HasSuffix(m.search.query, key) {
			t.Errorf("%q did not type: %q", key, m.search.query)
		}
		if m.queue.Len() != queueLen {
			t.Errorf("%q changed the queue: %d -> %d", key, queueLen, m.queue.Len())
		}
		if m.favs.Len() != favsLen {
			t.Errorf("%q changed favorites: %d -> %d", key, favsLen, m.favs.Len())
		}
		if m.tabPos != before {
			t.Errorf("%q moved the cursor: %d -> %d", key, before, m.tabPos)
		}
		if m.panel != PanelNone {
			t.Errorf("%q opened panel %v", key, m.panel)
		}
	}
}

// The main-list chords do the row actions that used to be single letters.
func TestRowActionChords(t *testing.T) {
	m := results(newTestModel(t, 100, 30), "x", song("one"), song("two"))
	m.tabPos = 1
	m = press(t, m, "ctrl+n")
	if m.queue.Len() != 1 || m.queue.Items()[0].Song.Title != "two" {
		t.Fatalf("ctrl+n queue = %+v", m.queue.Items())
	}

	m = results(newTestModel(t, 100, 30), "x", song("one"))
	m.focus = FocusList
	m = press(t, m, "*")
	if m.favs.Len() != 1 {
		t.Fatalf("* did not favorite: %d", m.favs.Len())
	}

	// Delete on the queue arms the usual confirmation.
	m = results(newTestModel(t, 100, 30), "x", song("one"))
	m.queue.Add(song("one"))
	m.tab = tabQueue
	m.focus = FocusList
	m = press(t, m, "ctrl+d")
	if m.confirm.kind != confirmRemoveQueueItem || m.queue.Len() != 1 {
		t.Fatalf("ctrl+d did not arm the confirmation: %+v len %d", m.confirm, m.queue.Len())
	}
	m = press(t, m, "ctrl+d")
	if m.queue.Len() != 0 {
		t.Fatalf("second ctrl+d did not remove: len %d", m.queue.Len())
	}
}

func TestGridCommandToggle(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.tab = tabAlbums
	m.focus = FocusList
	m.apple.groups = AppleGroups{Albums: []models.Song{{Kind: "album", Title: "One"}}}
	m.runAction(actToggleGrid)
	if !m.grid {
		t.Fatal("the grid command did not enable the grid")
	}
	m.runAction(actToggleGrid)
	if m.grid {
		t.Fatal("the grid command did not return to rows")
	}
}

func TestQueueMoveCommand(t *testing.T) {
	m := results(newTestModel(t, 100, 30), "x", song("a"))
	m.queue.Add(song("a"))
	m.queue.Add(song("b"))
	m.queue.Add(song("c"))
	m.queue.SetCursor(1)

	before := m.queue.Cursor()
	m.runAction(actMoveUp)
	if m.queue.Cursor() != before-1 {
		t.Fatalf("move-up should move the playing item: %d -> %d", before, m.queue.Cursor())
	}
	m.runAction(actMoveDown)
	if m.queue.Cursor() != before {
		t.Fatalf("move-down should move it back: %d", m.queue.Cursor())
	}
}

// A letter is always text, even one that used to be a shortcut.
func TestTypingFallsBackToSearch(t *testing.T) {
	m := results(newTestModel(t, 100, 30), "lofi", song("a"))
	m.queue.Add(song("a"))

	m = press(t, m, "w")
	if m.focus != FocusSearch || !strings.HasSuffix(m.search.query, "w") {
		t.Fatalf("w: focus %v query %q", m.focus, m.search.query)
	}

	for _, key := range []string{"s", "d", "a", "f"} {
		before := m.search.query
		m = press(t, m, key)
		if m.focus != FocusSearch || m.search.query != before+key {
			t.Fatalf("%q: focus %v query %q", key, m.focus, m.search.query)
		}
	}
}

// ── esc cancels, in order ───────────────────────────────────────────────────

func TestEscapeOrder(t *testing.T) {
	t.Run("dismisses the error first", func(t *testing.T) {
		m := newTestModel(t, 100, 30)
		m.focus = FocusList
		m.notice = errorNotice("boom", "why", "[esc] dismiss")
		m = press(t, m, "esc")
		if m.notice.active() {
			t.Fatal("esc should dismiss the error")
		}
		if m.focus != FocusList {
			t.Fatal("esc must not change focus while an error is shown")
		}
	})

	t.Run("closes the overlay", func(t *testing.T) {
		m := newTestModel(t, 100, 30)
		m.panel = PanelHelp
		m = press(t, m, "esc")
		if m.panel != PanelNone {
			t.Fatalf("panel %v", m.panel)
		}
	})

	t.Run("leaves list focus for the search box", func(t *testing.T) {
		m := results(newTestModel(t, 100, 30), "lofi", song("a"))
		m = press(t, m, "esc")
		if m.focus != FocusSearch {
			t.Fatalf("focus %v", m.focus)
		}
		if m.search.query != "lofi" {
			t.Fatalf("esc should not clear the query yet: %q", m.search.query)
		}
	})

	t.Run("returns from the search to the list without clearing", func(t *testing.T) {
		m := results(newTestModel(t, 100, 30), "lofi", song("a"))
		m = press(t, m, "esc") // to search
		m = press(t, m, "esc") // back to the list
		if m.focus != FocusList {
			t.Fatalf("focus %v, want list", m.focus)
		}
		if m.search.query != "lofi" {
			t.Fatalf("esc cleared the query: %q", m.search.query)
		}
	})
}

// ── panels ──────────────────────────────────────────────────────────────────

func TestQueuePanelKeys(t *testing.T) {
	m := results(newTestModel(t, 100, 30), "x", song("a"), song("b"), song("c"))
	for _, s := range []string{"a", "b", "c"} {
		m.queue.Add(song(s))
	}
	m.queue.SetCursor(1)
	m.tab = tabQueue
	m.focus = FocusList

	m = press(t, m, "down")
	if m.queue.Cursor() != 2 {
		t.Fatalf("down in the queue moves its cursor: %d", m.queue.Cursor())
	}

	m.runAction(actMoveUp)
	if m.queue.Cursor() != 1 {
		t.Fatalf("move-up moves the item and the cursor follows it: %d", m.queue.Cursor())
	}

	m = press(t, m, "ctrl+d")
	if m.queue.Len() != 3 {
		t.Fatalf("first ctrl+d must only arm: len %d", m.queue.Len())
	}
	m = press(t, m, "ctrl+d")
	if m.queue.Len() != 2 {
		t.Fatalf("second ctrl+d should remove: len %d", m.queue.Len())
	}

	m.runAction(actClearQueue)
	if m.queue.Len() != 2 {
		t.Fatalf("the clear command must only arm: len %d", m.queue.Len())
	}
	m = press(t, m, "ctrl+d")
	if m.queue.Len() != 0 {
		t.Fatalf("the confirmation should clear: len %d", m.queue.Len())
	}
}

func TestFavoritesPanelKeys(t *testing.T) {
	m := results(newTestModel(t, 100, 30), "x", song("a"), song("b"))
	m.favs.Add(song("a"))
	m.favs.Add(song("b"))
	m.tab = tabFavorites
	m.focus = FocusList
	// results() left a search term behind; the local filter would hide both
	// favourites, which is not what this key test is about.
	m.search.query = ""
	m.search.term = ""

	m = press(t, m, "ctrl+n")
	if m.queue.Len() != 1 {
		t.Fatalf("ctrl+n should enqueue the selection: %d", m.queue.Len())
	}

	m.runAction(actEnqueueAll)
	if m.queue.Len() != 2 {
		t.Fatalf("enqueue-all should add the rest: %d", m.queue.Len())
	}

	m = press(t, m, "ctrl+d")
	if m.favs.Len() != 1 {
		t.Fatalf("ctrl+d should remove a favorite: %d", m.favs.Len())
	}
}

func TestEmptyTabsExplainThemselves(t *testing.T) {
	// An empty list is not an error: the pane says what to do about it, in
	// place, instead of the app refusing to open the tab.
	m := newTestModel(t, 100, 30)
	for _, tc := range []struct {
		key  string
		want string
	}{
		{"ctrl+j", "cola está vacía"},
		{"ctrl+f", "nada por acá"},
		{"ctrl+h", "nada por acá"},
	} {
		m = press(t, m, tc.key)
		out := ScreenshotWith(m, 100, 24, "terminal")
		if !strings.Contains(out, tc.want) {
			t.Fatalf("%s: the empty tab must explain itself, got:\n%s", tc.key, out)
		}
	}
}

// ── playback controls ───────────────────────────────────────────────────────

func TestVolumeAndRepeatAndShuffle(t *testing.T) {
	p := player.New()
	m := New(Deps{Player: p, Theme: "terminal"})
	m.width, m.height = 100, 30

	m = press(t, m, "+")
	if got := p.Volume(); got != 75 {
		t.Fatalf("volume %d", got)
	}
	m = press(t, m, "-")
	m = press(t, m, "-")
	if got := p.Volume(); got != 65 {
		t.Fatalf("volume %d", got)
	}

	if m.queue.Repeat() != queue.RepeatOff {
		t.Fatal("repeat starts off")
	}
	m = press(t, m, "ctrl+r")
	if m.queue.Repeat() != queue.RepeatAll {
		t.Fatalf("repeat %v", m.queue.Repeat())
	}
	m = press(t, m, "ctrl+r")
	if m.queue.Repeat() != queue.RepeatOne {
		t.Fatalf("repeat %v", m.queue.Repeat())
	}
	m = press(t, m, "ctrl+r")
	if m.queue.Repeat() != queue.RepeatOff {
		t.Fatalf("repeat %v", m.queue.Repeat())
	}

	m = press(t, m, "ctrl+u")
	if !m.queue.Shuffle() {
		t.Fatal("ctrl+u should enable shuffle")
	}
}

func TestStopDoesNotAdvanceTheQueue(t *testing.T) {
	m := results(newTestModel(t, 100, 30), "x", song("a"), song("b"))
	m.queue.Add(song("a"))
	m.queue.Add(song("b"))
	m.queue.SetCursor(0)
	before := m.queue.Cursor()

	m.runAction(actStop)

	if m.queue.Cursor() != before {
		t.Fatalf("stop moved the queue cursor: %d -> %d", before, m.queue.Cursor())
	}
	if !strings.Contains(m.notice.text, "stopped") {
		t.Fatalf("notice %q", m.notice.text)
	}
}

func TestThemeCycle(t *testing.T) {
	m := newTestModel(t, 100, 30)
	first := m.themeIdx
	m = press(t, m, "ctrl+t")
	if m.themeIdx == first {
		t.Fatal("ctrl+t should change the theme")
	}
	if !strings.Contains(m.notice.text, "theme") {
		t.Fatalf("notice %q", m.notice.text)
	}
}

func TestVideoModeToggle(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m = press(t, m, "ctrl+v")
	if !m.videoMode {
		t.Fatal("ctrl+v should enable video mode")
	}
	m = press(t, m, "ctrl+v")
	if m.videoMode {
		t.Fatal("ctrl+v should disable video mode again")
	}
}

// ── search flow ─────────────────────────────────────────────────────────────

func TestSearchPrefixes(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m = press(t, m, "/")
	m = press(t, m, "y")
	m = press(t, m, "t")
	m = press(t, m, " ")
	m = press(t, m, "l")
	m = press(t, m, "o")
	m = press(t, m, "f")
	m = press(t, m, "i")

	if m.search.query != "/yt lofi" {
		t.Fatalf("query %q", m.search.query)
	}
	if m.search.source != search.SourceYouTube {
		t.Fatalf("source %q", m.search.source)
	}
	if m.search.term != "lofi" {
		t.Fatalf("term %q", m.search.term)
	}
}

func TestSearchBackspace(t *testing.T) {
	m := newTestModel(t, 100, 30)
	for _, r := range "lofi" {
		m = press(t, m, string(r))
	}
	m = press(t, m, "backspace")
	if m.search.query != "lof" {
		t.Fatalf("query %q", m.search.query)
	}
}

func TestSearchStreamsAndMergesSources(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.search.query = "lofi"
	m.search.term = "lofi"

	// Started event.
	m.applySearchEvent(search.Event{Query: "lofi", Started: true})
	if !m.search.running {
		t.Fatal("a started event must mark the search as running")
	}
	if len(m.search.pending) == 0 {
		t.Fatal("every source should start pending")
	}

	// YouTube answers.
	m.applySearchEvent(search.Event{
		Query: "lofi", Source: search.SourceYouTube, Done: true,
		Songs: []models.Song{song("yt one"), song("yt two")},
	})
	if len(m.search.bySource[search.SourceYouTube]) != 2 {
		t.Fatalf("youtube results %+v", m.search.bySource)
	}

	// Radio fails.
	m.applySearchEvent(search.Event{
		Query: "lofi", Source: search.SourceRadio, Done: true, Err: errOffline,
	})
	if _, ok := m.search.failures[search.SourceRadio]; !ok {
		t.Fatal("the failure must be recorded")
	}
	if len(m.search.bySource[search.SourceYouTube]) != 2 {
		t.Fatal("one source failing must not drop the other's results")
	}
	// The notice must be actionable.
	if !m.notice.active() || !m.notice.retryable {
		t.Fatalf("notice %+v", m.notice)
	}

	// Everything answered.
	for _, src := range []string{search.SourceNavidrome, search.SourceApple, search.SourceLibrary, search.SourceFavorites} {
		m.applySearchEvent(search.Event{Query: "lofi", Source: src, Done: true})
	}
	if m.search.running {
		t.Fatal("search should be finished once every source answered")
	}
}

func TestSearchDropsStaleEvents(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.search.query = "lofi"
	m.search.term = "lofi"
	m.applySearchEvent(search.Event{Query: "lofi", Started: true})
	m.applySearchEvent(search.Event{
		Query: "lofi", Source: search.SourceYouTube, Done: true,
		Songs: []models.Song{song("fresh")},
	})

	// An event for an older query must be ignored.
	m.applySearchEvent(search.Event{
		Query: "lof", Source: search.SourceYouTube, Done: true,
		Songs: []models.Song{song("stale")},
	})
	for _, s := range m.search.bySource[search.SourceYouTube] {
		if s.Title == "stale" {
			t.Fatal("a stale search overwrote fresh results")
		}
	}
}

func TestRetryResetsAndReruns(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.search.query = "jazz"
	m.search.term = "jazz"
	m.search.lastQuery = "jazz"
	m.notice = retryNotice("Radio unavailable", errOffline)
	m.search.bySource[search.SourceYouTube] = []models.Song{song("old")}

	// retrySearch without a manager must not panic and must keep the query
	// available for the next attempt.
	m.retrySearch()
	if m.search.lastQuery != "jazz" {
		t.Fatalf("lastQuery %q", m.search.lastQuery)
	}
}

func TestPendingSourcesListedWhileSearching(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.search.pending = map[string]bool{
		search.SourceYouTube: true,
		search.SourceRadio:   true,
	}
	got := m.search.pendingSources()
	if len(got) != 2 {
		t.Fatalf("pending %v", got)
	}
	// Canonical order, not map order.
	if got[0] != search.SourceYouTube || got[1] != search.SourceRadio {
		t.Fatalf("pending order %v", got)
	}
}

// ── narrow terminals ────────────────────────────────────────────────────────

func TestCursorClampedToWindowResize(t *testing.T) {
	m := results(newTestModel(t, 100, 30), "x", song("a"), song("b"), song("c"))
	m.search.cursor = 2
	m.search.group = 0

	// Shrinking the window must not leave a cursor pointing nowhere.
	m.width, m.height = 40, 12
	m.clampCursors()
	if m.search.cursor > len(m.search.groups()[0].Items)-1 {
		t.Fatalf("cursor %d out of range", m.search.cursor)
	}
}

func TestMoveCursorCrossesGroups(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.search.bySource = map[string][]models.Song{
		search.SourceYouTube: {song("a"), song("b")},
		search.SourceRadio:   {song("r1")},
	}
	m.search.pending = map[string]bool{}
	m.clampCursors()

	m.moveCursor(-1) // above the first row stays put
	if m.search.cursor != 0 {
		t.Fatalf("cursor %d", m.search.cursor)
	}

	m.moveCursor(1)
	m.moveCursor(1) // past the end of YouTube → next group
	if m.search.group != 1 || m.search.cursor != 0 {
		t.Fatalf("group %d cursor %d", m.search.group, m.search.cursor)
	}
}

// ── text helpers ────────────────────────────────────────────────────────────

func TestTruncateKeepsWidth(t *testing.T) {
	long := "a very long title that keeps going and going and going"
	for w := 1; w < 40; w++ {
		got := truncate(long, w)
		if lipgloss.Width(got) > w {
			t.Fatalf("truncate(%d) = %q (%d cells)", w, got, lipgloss.Width(got))
		}
	}
	if truncate("short", 20) != "short" {
		t.Fatal("truncate must not touch short strings")
	}
}

func TestFitTwoFits(t *testing.T) {
	for _, w := range []int{10, 20, 40, 80} {
		got := fitTwo("left side", "right", w)
		if lipgloss.Width(got) != w {
			t.Fatalf("fitTwo width %d = %q (%d cells)", w, got, lipgloss.Width(got))
		}
	}
	// Right side always survives.
	got := fitTwo("a very very very long left hand side indeed", "R", 20)
	if !strings.Contains(got, "R") {
		t.Fatalf("right side was dropped: %q", got)
	}
	if lipgloss.Width(got) != 20 {
		t.Fatalf("width %d", lipgloss.Width(got))
	}
}

func TestFormatAgo(t *testing.T) {
	if got := formatAgo(time.Time{}); got != "" {
		t.Fatalf("zero time %q", got)
	}
	if got := formatAgo(time.Now().Add(-30 * time.Second)); got != "just now" {
		t.Fatalf("recent %q", got)
	}
	if got := formatAgo(time.Now().Add(-3 * time.Hour)); got != "3h ago" {
		t.Fatalf("hours %q", got)
	}
	if got := formatAgo(time.Now().Add(-50 * time.Hour)); got == "" {
		t.Fatal("old entries still get a date")
	}
}

func TestSongMeta(t *testing.T) {
	s := models.Song{Title: "T", Artist: "A", Album: "Al", Duration: 125, Bitrate: 320}
	full := songMeta(s, false)
	for _, want := range []string{"A", "Al", "2:05", "320k"} {
		if !strings.Contains(full, want) {
			t.Fatalf("meta %q missing %q", full, want)
		}
	}
	small := songMeta(s, true)
	if strings.Contains(small, "Al") || strings.Contains(small, "320k") {
		t.Fatalf("compact meta should drop album and bitrate: %q", small)
	}
	if !strings.Contains(small, "2:05") {
		t.Fatalf("compact meta must keep the duration: %q", small)
	}
}

// errOffline is the failure used by the search-error tests.

// Closing a panel with esc must return to the focus you came from. If it
// dropped you into the search box, "n"/"p"/space would silently type.
func TestPanelReturnsFocus(t *testing.T) {
	t.Run("from the results list", func(t *testing.T) {
		m := results(newTestModel(t, 100, 30), "b", song("a"), song("b"))
		m.queue.Add(song("a"))
		m.queue.Add(song("b"))

		m = press(t, m, "ctrl+j")
		if m.tab != tabQueue {
			t.Fatal("ctrl+j must open the queue tab")
		}
		m = press(t, m, "1")
		if m.tab != tabAll {
			t.Fatalf("1 brings the list back, got %v", m.tab)
		}
		// And a transport key still acts without moving the focus.
		m = press(t, m, ">")
		if m.focus != FocusList {
			t.Fatal("> must act, not type")
		}
	})

	t.Run("from the search box", func(t *testing.T) {
		m := newTestModel(t, 100, 30)
		m.queue.Add(song("a"))
		m.focus = FocusSearch

		m = press(t, m, "ctrl+l") // opens the library panel
		if m.panel != PanelLibrary {
			t.Fatalf("panel %v, want library", m.panel)
		}
		m = press(t, m, "esc")
		if m.panel != PanelNone {
			t.Fatalf("esc left panel %v", m.panel)
		}
		if m.focus != FocusSearch {
			t.Fatalf("focus %v, want search", m.focus)
		}
	})

	t.Run("help", func(t *testing.T) {
		m := results(newTestModel(t, 100, 30), "b", song("a"))
		m = press(t, m, "ctrl+/")
		if m.panel != PanelHelp {
			t.Fatal("help did not open")
		}
		m = press(t, m, "esc")
		if m.panel != PanelNone {
			t.Fatal("help did not close")
		}
		if m.focus != FocusList {
			t.Fatalf("focus %v", m.focus)
		}
	})
}

// After choosing something to play, the single-key actions must keep working.
func TestPlayFromQueueTabKeepsFocus(t *testing.T) {
	m := results(newTestModel(t, 100, 30), "b", song("a"), song("b"))
	m.queue.Add(song("a"))
	m.queue.Add(song("b"))
	m.tab = tabQueue
	m.focus = FocusList
	m.queue.SetCursor(1)

	m = press(t, m, "enter")
	if m.focus != FocusList {
		t.Fatalf("focus %v, want list", m.focus)
	}
	if m.tab != tabQueue {
		t.Fatalf("playing from the queue must not change tab: %v", m.tab)
	}
}

// Regression found by driving the real TUI in a pty: after tab → a → ctrl+j →
// esc, the focus came back as "search", so the next `n` typed a letter instead
// of skipping to the next track.
func TestFocusSurvivesEnqueueOpenClose(t *testing.T) {
	m := results(newTestModel(t, 90, 26), "one", song("one"), song("two"))
	m = press(t, m, "down") // step into the list
	if m.focus != FocusList {
		t.Fatalf("down must enter the results list: %v", m.focus)
	}
	m = press(t, m, "ctrl+n")
	if m.queue.Len() != 1 {
		t.Fatalf("queue %d", m.queue.Len())
	}
	if m.focus != FocusList {
		t.Fatalf("focus %v", m.focus)
	}

	m = press(t, m, "ctrl+j")
	if m.tab != tabQueue {
		t.Fatalf("ctrl+j must land on the queue tab, got %v", m.tab)
	}
	m = press(t, m, "1")
	if m.tab != tabAll {
		t.Fatal("1 should bring the list back")
	}
	if m.focus != FocusList {
		t.Fatalf("focus after close = %v, want list", m.focus)
	}

	// The decisive check: transport still advances without changing focus.
	before := m.search.query
	m = press(t, m, ">")
	if m.search.query != before {
		t.Fatalf("> typed %q into the query", m.search.query)
	}
	if m.focus != FocusList {
		t.Fatalf("focus after transport = %v", m.focus)
	}
}

func TestLettersFocusSearchEvenWithoutSelection(t *testing.T) {
	for _, key := range []string{"a", "A", "f", "i", "d", "c"} {
		m := results(newTestModel(t, 100, 30), "", nil...) // no results at all
		m.search.term = ""
		m.focus = FocusList
		m = press(t, m, key)
		if m.focus != FocusSearch || !strings.HasSuffix(m.search.query, key) {
			t.Errorf("%q: focus %v query %q", key, m.focus, m.search.query)
		}
	}
}

// Tab is the focus switch; the digits still walk the tabs.
func TestTabTogglesFocusAndDigitsKeepTabs(t *testing.T) {
	m := results(newTestModel(t, 100, 30), "one", song("a"), song("b"))
	if m.tab != tabAll || m.focus != FocusList {
		t.Fatalf("fresh state: tab %v focus %v", m.tab, m.focus)
	}

	m = press(t, m, "tab")
	if m.focus != FocusSearch || m.tab != tabAll {
		t.Fatalf("tab: focus %v tab %v", m.focus, m.tab)
	}
	m = press(t, m, "tab")
	if m.focus != FocusList || m.tab != tabAll {
		t.Fatalf("tab back: focus %v tab %v", m.focus, m.tab)
	}
	m = press(t, m, "shift+tab")
	if m.focus != FocusSearch {
		t.Fatalf("shift+tab: focus %v", m.focus)
	}

	// Digits are still the tab shortcuts.
	m.focus = FocusList
	m = press(t, m, "8")
	if m.tab != tabQueue {
		t.Fatalf("8 should open the queue tab, got %v", m.tab)
	}
	m = press(t, m, "1")
	if m.tab != tabAll {
		t.Fatalf("1 should go back to Todos, got %v", m.tab)
	}
}

// Typing from the list moves the focus to the filter and keeps the character;
// once there, every printable key (including shortcut letters) is text.
func TestTypingFromListFocusesTheFilter(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.focus = FocusList

	m = press(t, m, "l")
	if m.focus != FocusSearch || m.search.query != "l" {
		t.Fatalf("after l: focus %v query %q", m.focus, m.search.query)
	}
	for _, key := range []string{"o", "f", "i"} {
		m = press(t, m, key)
	}
	if m.search.query != "lofi" {
		t.Fatalf("typed query = %q", m.search.query)
	}
	if m.favs.Len() != 0 {
		t.Fatalf("f toggled a favourite instead of typing: %d", m.favs.Len())
	}
}

func TestEscMovesBetweenFilterAndListWithoutClearing(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.search.query = "lofi"
	m.search.term = "lofi"
	m.focus = FocusSearch

	m = press(t, m, "esc")
	if m.focus != FocusList {
		t.Fatalf("esc from filter: focus %v, want list", m.focus)
	}
	if m.search.query != "lofi" || m.search.term != "lofi" {
		t.Fatalf("esc cleared the query: %q / %q", m.search.query, m.search.term)
	}

	m = press(t, m, "esc")
	if m.focus != FocusSearch {
		t.Fatalf("esc from list: focus %v, want filter", m.focus)
	}
}

func TestFooterReflectsFocus(t *testing.T) {
	m := results(newTestModel(t, 100, 28), "lofi", song("a"))

	m.focus = FocusList
	footer := lastLine(m.View())
	if !strings.Contains(footer, "enter reproducir") {
		t.Fatalf("list footer = %q", footer)
	}

	m.focus = FocusSearch
	footer = lastLine(m.View())
	for _, want := range []string{"tab lista", "esc lista"} {
		if !strings.Contains(footer, want) {
			t.Fatalf("filter footer missing %q: %q", want, footer)
		}
	}
}

func lastLine(s string) string {
	lines := strings.Split(s, "\n")
	return lines[len(lines)-1]
}

// Regression from driving the real app: pressing n at the end of the queue did
// nothing at all, because the "end of queue" notice was assigned to a copy.
func TestNextAtEndExplainsItself(t *testing.T) {
	// autoplay off: the end is the end, and the message says why.
	m := results(newTestModel(t, 100, 30), "x", song("a"))
	m.queue.Add(song("a"))
	m.queue.SetCursor(0)
	m.autoplay = false
	m = press(t, m, ">")
	if !strings.Contains(m.notice.text, "no quedan temas") ||
		!strings.Contains(m.notice.detail, "autoplay") {
		t.Fatalf("off notice = %+v", m.notice)
	}

	// autoplay on but no source can answer: still an end of queue.
	m2 := results(newTestModel(t, 100, 30), "x", song("a"))
	m2.queue.Add(song("a"))
	m2.queue.SetCursor(0)
	m2.autoplay = true
	m2 = press(t, m2, ">")
	if !strings.Contains(m2.notice.text, "no quedan temas") {
		t.Fatalf("on notice = %+v", m2.notice)
	}

	// autoplay on with a source: it is loading instead of stopping.
	m3 := results(newTestModel(t, 100, 30), "x", song("a"))
	m3.queue.Add(song("a"))
	m3.queue.SetCursor(0)
	m3.autoplay = true
	m3.autoplayTracks = func(context.Context, models.SourceType, string, int) ([]models.Song, error) {
		return []models.Song{song("b")}, nil
	}
	m3 = press(t, m3, ">")
	if !strings.Contains(m3.notice.text, "cargando más temas") {
		t.Fatalf("loading notice = %+v", m3.notice)
	}
}

func TestPrevAtStartReplaysAndRestarts(t *testing.T) {
	// p on the very first track used to do nothing visible.
	m := results(newTestModel(t, 100, 30), "x", song("a"), song("b"))
	m.queue.Add(song("a"))
	m.queue.Add(song("b"))
	m.queue.SetCursor(0)

	m = press(t, m, "<")
	if m.playToken == 0 {
		t.Fatal("p at the start of the queue should still act (replay / restart)")
	}

	// Deep into a track, p restarts it instead of skipping back.
	m2 := results(newTestModel(t, 100, 30), "x", song("a"), song("b"))
	m2.player.SetPreview("a", "", "", "youtube", 30, 300, 50)
	m2.queue.Add(song("a"))
	m2.queue.Add(song("b"))
	m2.queue.SetCursor(1)

	tokenBefore := m2.playToken
	m2 = press(t, m2, "<")
	if m2.playToken != tokenBefore {
		t.Fatal("p deep into a track must restart it, not change tracks")
	}
	if !strings.Contains(m2.notice.text, "restarted") {
		t.Fatalf("notice %q", m2.notice.text)
	}
}

func TestSpaceWithNothingLoadedStartsTheQueue(t *testing.T) {
	m := results(newTestModel(t, 100, 30), "x", song("a"), song("b"))
	m.queue.Add(song("a"))
	m.queue.Add(song("b"))

	// focus=list so space is the pause/play key, not a typed space
	m = press(t, m, "space")
	if m.playToken == 0 {
		t.Fatal("space with nothing loaded should start the queue")
	}
}

func TestSpaceWithEmptyQueueExplainsItself(t *testing.T) {
	m := results(newTestModel(t, 100, 30), "x", song("a"))
	m.queue.Clear()
	m = press(t, m, "space")
	if !strings.Contains(m.notice.text, "nothing to play") {
		t.Fatalf("notice %q", m.notice.text)
	}
}

// A /source-restricted query must not wait forever: only the restricted
// sources are pending, so the spinner ends when that source answers.
func TestRestrictedQueryOnlyWaitsForItsSource(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.sources = []search.Source{
		{Name: search.SourceYouTube, Enabled: true},
		{Name: search.SourceRadio, Enabled: true},
		{Name: search.SourceLibrary, Enabled: true},
	}

	// Type "/local wav"
	for _, r := range "/local wav" {
		m = press(t, m, string(r))
	}

	if len(m.search.pending) != 1 {
		t.Fatalf("pending = %v, want only Library", m.search.pending)
	}
	if !m.search.pending[search.SourceLibrary] {
		t.Fatalf("pending = %v, want Library", m.search.pending)
	}

	// Library answers -> the search is done.
	m.applySearchEvent(search.Event{Query: "wav", Source: search.SourceLibrary, Done: true,
		Songs: []models.Song{{Source: models.SourceLocal, Title: "one.wav"}}})
	if m.search.running {
		t.Fatal("a single-source query must finish when that source answers")
	}
	if len(m.search.pendingSources()) != 0 {
		t.Fatalf("still pending: %v", m.search.pendingSources())
	}
}

// The selector restriction has the same effect as the /prefix.
func TestSelectorRestrictionWaitsForOneSource(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.sources = []search.Source{
		{Name: search.SourceYouTube, Enabled: true},
		{Name: search.SourceLibrary, Enabled: true},
	}
	m.search.restrict = "local"

	if got := m.activeSourceNames(); len(got) != 1 || got[0] != search.SourceLibrary {
		t.Fatalf("activeSourceNames = %v", got)
	}
}

// Regression: the query handed to the sources must be the TERM, not the raw
// text. Sending "/local wav" made every source search for that literal string,
// and the results were then dropped as a mismatched query — so a prefixed
// search always came back empty.
func TestPrefixedSearchSendsTheTerm(t *testing.T) {
	sm := newFakeSearch()
	m := New(Deps{Search: sm, Theme: "terminal"})
	m.width, m.height = 100, 30
	m.sources = []search.Source{
		{Name: search.SourceYouTube, Enabled: true},
		{Name: search.SourceLibrary, Enabled: true},
	}

	for _, r := range "/local wav" {
		m = press(t, m, string(r))
	}

	if got := sm.lastQuery(); got != "wav" {
		t.Fatalf("the source received %q, want %q", got, "wav")
	}
	if got := sm.restriction(); len(got) != 1 || got[0] != "Library" {
		t.Fatalf("restriction = %v, want [Library]", got)
	}
	if m.search.term != "wav" {
		t.Fatalf("term = %q", m.search.term)
	}
	if m.search.lastQuery != "wav" {
		t.Fatalf("lastQuery = %q (retry would search the wrong text)", m.search.lastQuery)
	}
}

func TestPlainSearchHasNoRestriction(t *testing.T) {
	sm := newFakeSearch()
	m := New(Deps{Search: sm, Theme: "terminal"})
	m.width, m.height = 100, 30

	for _, r := range "lofi" {
		m = press(t, m, string(r))
	}
	if got := sm.lastQuery(); got != "lofi" {
		t.Fatalf("query %q", got)
	}
	if got := sm.restriction(); len(got) != 0 {
		t.Fatalf("restriction = %v, want none", got)
	}
}
