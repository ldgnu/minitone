package ui

import (
	"fmt"
	"testing"
)

// ctrl+k is the third way into the help modal, next to ? and ctrl+/.
func TestCtrlKOpensHelp(t *testing.T) {
	m := newTestModel(t, 100, 28)
	m = press(t, m, "ctrl+k")
	if m.panel != PanelHelp {
		t.Fatalf("ctrl+k left the panel at %v", m.panel)
	}
	// All three names exist and resolve to the same place.
	if m.keys.HelpAlt.key == "" || m.keys.Help.key == "" || m.keys.HelpKey.key == "" {
		t.Fatalf("missing help bindings: %+v", m.keys)
	}
}

// g/G jump to the first and last row of the active tab, including the queue.
func TestJumpToStartAndEnd(t *testing.T) {
	m := newTestModel(t, 100, 28)
	for i := 0; i < 5; i++ {
		m.queue.Add(song(fmt.Sprintf("track %d", i)))
	}
	m.tab = tabQueue
	m.focus = FocusList
	m.queue.SetCursor(2)

	m = press(t, m, "G")
	if got := m.queue.Cursor(); got != 4 {
		t.Fatalf("G: cursor %d, want 4", got)
	}
	m = press(t, m, "g")
	if got := m.queue.Cursor(); got != 0 {
		t.Fatalf("g: cursor %d, want 0", got)
	}

	search := results(newTestModel(t, 100, 28), "x", song("a"), song("b"), song("c"))
	search.tabPos = 1
	search = press(t, search, "G")
	if search.tabPos != 2 {
		t.Fatalf("G on the list: cursor %d, want 2", search.tabPos)
	}
	search = press(t, search, "g")
	if search.tabPos != 0 {
		t.Fatalf("g on the list: cursor %d, want 0", search.tabPos)
	}
}
