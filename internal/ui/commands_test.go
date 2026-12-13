package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// catalogHas reports whether any command label or key display contains want.
func catalogHas(catalog []command, want string) bool {
	want = strings.ToLower(want)
	for _, c := range catalog {
		if strings.Contains(strings.ToLower(c.label), want) ||
			strings.Contains(strings.ToLower(c.displayKeys()), want) {
			return true
		}
	}
	return false
}

// (a) Every action in the KeyMap has a row in the menu.
func TestCommandCatalogCoversEveryAction(t *testing.T) {
	all := []action{
		actPlay, actPause, actStop, actNext, actPrev,
		actEnqueue, actEnqueueAll, actQueueNext, actQueueLast,
		actGoAlbum, actGoArtist, actFavorite, actDetails, actDelete,
		actClearQueue, actMoveUp, actMoveDown,
		actVolumeUp, actVolumeDown, actMute,
		actSeekFwd, actSeekBack, actSeekFwd30, actSeekBack30,
		actCycleTheme, actCycleRepeat, actToggleShuffle, actToggleVideo, actToggleGrid,
		actQueue, actFavorites, actHistory, actLibrary, actPlaylists,
		actHelp, actHelpKey, actRescan, actApple, actPlayer,
		actSources, actEQ, actQuit,
	}
	seen := map[action]bool{}
	for _, c := range NewKeyMap().commandCatalog() {
		for _, a := range c.actions {
			seen[a] = true
		}
	}
	for _, a := range all {
		if !seen[a] {
			t.Errorf("action %q has no help-menu row", a)
		}
	}
}

// (b) j/k move the selection and enter runs the same action as the key.
func TestHelpMenuEnterRunsTheKeyAction(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.focus = FocusList
	m = press(t, m, "?")
	if m.panel != PanelHelp {
		t.Fatalf("? did not open the menu: %v", m.panel)
	}

	start := m.panelCursor
	m = press(t, m, "j")
	if m.panelCursor == start {
		t.Fatal("j did not move the menu selection")
	}
	m = press(t, m, "k")
	if m.panelCursor != start {
		t.Fatalf("k did not return the selection: %d", m.panelCursor)
	}

	// Walk to the sources command and run it.
	found := false
	for i := 0; i < len(m.helpEntries())+1; i++ {
		if c, ok := m.helpSelectedCommand(); ok && c.primary() == actSources {
			found = true
			break
		}
		m = press(t, m, "j")
	}
	if !found {
		t.Fatal("the sources command is missing from the menu")
	}
	m = press(t, m, "enter")
	if m.panel != PanelSources {
		t.Fatalf("enter on sources left panel %v, want sources", m.panel)
	}

	// The direct key still does the same thing.
	direct := newTestModel(t, 100, 28)
	direct = press(t, direct, "ctrl+g")
	if direct.panel != PanelSources {
		t.Fatalf("ctrl+g opened %v, want sources", direct.panel)
	}
}

// (c) The filter narrows the menu and esc clears it without closing.
func TestHelpMenuFilterAndEscape(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m = press(t, m, "?")
	total := len(m.helpFilteredCommands())

	m = press(t, m, "/")
	if !m.helpEditing {
		t.Fatal("/ did not enter the filter")
	}
	for _, r := range "fuentes" {
		m = press(t, m, string(r))
	}
	if got := len(m.helpFilteredCommands()); got >= total || got == 0 {
		t.Fatalf("filter kept %d of %d commands", got, total)
	}

	m = press(t, m, "enter")
	if m.helpEditing {
		t.Fatal("enter did not apply the filter")
	}
	if m.helpFilter != "fuentes" {
		t.Fatalf("filter after enter = %q", m.helpFilter)
	}

	m = press(t, m, "esc")
	if m.helpFilter != "" || m.helpEditing {
		t.Fatalf("esc did not clear the filter: %q editing=%v", m.helpFilter, m.helpEditing)
	}
	if m.panel != PanelHelp {
		t.Fatalf("esc closed the menu while clearing the filter: %v", m.panel)
	}
}

// (d) esc with no filter closes the menu and restores the previous focus.
func TestHelpMenuEscapeRestoresFocus(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m.focus = FocusList
	m = press(t, m, "?")
	if m.panel != PanelHelp {
		t.Fatalf("? did not open the menu: %v", m.panel)
	}

	m = press(t, m, "esc")
	if m.panel != PanelNone {
		t.Fatalf("esc left panel %v", m.panel)
	}
	if m.focus != FocusList {
		t.Fatalf("esc restored focus %v, want list", m.focus)
	}
}

// q inside the menu is "close", not "quit the app".
func TestQClosesHelpMenu(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m = press(t, m, "?")

	next, cmd := m.Update(key("q"))
	m = next.(Model)
	if m.panel != PanelNone {
		t.Fatalf("q left the menu open: %v", m.panel)
	}
	if cmd != nil {
		if _, ok := cmd().(tea.QuitMsg); ok {
			t.Fatal("q inside the help menu must not quit the app")
		}
	}
}
