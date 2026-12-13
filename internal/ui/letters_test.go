package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// q and g/G are the two documented letter exceptions in the main list.
func TestQAndGGStillWorkInTheList(t *testing.T) {
	m := results(newTestModel(t, 100, 30), "", song("a"), song("b"), song("c"))
	m.queue.Add(song("a"))
	m.queue.Add(song("b"))
	m.queue.Add(song("c"))
	m.tab = tabQueue
	m.focus = FocusList

	_, cmd := m.Update(key("q"))
	if cmd == nil {
		t.Fatal("q did not quit from the list")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("q returned %T, want tea.QuitMsg", cmd())
	}

	m.queue.SetCursor(0)
	m = press(t, m, "G")
	if m.queue.Cursor() != 2 {
		t.Fatalf("G: cursor %d, want 2", m.queue.Cursor())
	}
	m = press(t, m, "g")
	if m.queue.Cursor() != 0 {
		t.Fatalf("g: cursor %d, want 0", m.queue.Cursor())
	}
}

// The commands that lost their letter are still in the menu, with no key shown.
func TestKeylessCommandsStayInTheMenu(t *testing.T) {
	want := map[action]bool{
		actStop:       true,
		actEnqueueAll: true,
		actQueueNext:  true,
		actQueueLast:  true,
		actDetails:    true,
		actClearQueue: true,
		actMoveUp:     true,
		actMoveDown:   true,
		actToggleGrid: true,
	}
	seen := map[action]bool{}
	for _, c := range NewKeyMap().commandCatalog() {
		a := c.primary()
		if !want[a] {
			continue
		}
		seen[a] = true
		if c.key != "" || c.displayKeys() != "" {
			t.Errorf("%q should be keyless, key=%q display=%q", a, c.key, c.displayKeys())
		}
	}
	for a := range want {
		if !seen[a] {
			t.Errorf("%q is missing from the menu catalogue", a)
		}
	}
}

// The new main-list keys are exactly the ones the action bar promises.
func TestActionBarPromisesOnlyRealKeys(t *testing.T) {
	m := results(newTestModel(t, 100, 30), "x", song("one"))
	k := m.keys

	got := map[string]bool{}
	for _, h := range m.actionHints() {
		got[h.key] = true
	}
	for _, key := range []string{k.Enter.key, k.EnqueueChord.key, k.FavoriteMark.key, k.HelpKey.key} {
		if !got[key] {
			t.Errorf("action bar is missing %q: %v", key, got)
		}
	}
	for _, key := range []string{k.Enqueue.key, k.Favorite.key, "j", "k"} {
		if got[key] {
			t.Errorf("action bar still promises the removed key %q", key)
		}
	}
}
