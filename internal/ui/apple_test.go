package ui

import (
	"strings"
	"testing"
)

// The browser is the Apple player. If it disappears while connected, the TUI
// must say so once, not fall silent.
func TestAppleBrowserDeathNotice(t *testing.T) {
	ok := true
	m := New(Deps{
		Player:         newTestPlayer(),
		Theme:          "terminal",
		AppleConnected: func() bool { return ok },
	})
	m.width, m.height = 100, 28
	if !m.appleWasOK {
		t.Fatal("the model did not seed the connected state")
	}

	ok = false
	next, _ := m.onTick()
	m = next.(Model)
	if !strings.Contains(m.notice.text, "el player de Apple se cerró") {
		t.Fatalf("missing the disconnect notice: %+v", m.notice)
	}
	if m.appleWasOK {
		t.Fatal("appleWasOK should follow the source")
	}

	// Still down: do not re-arm the notice after it was dismissed.
	m.notice = notice{}
	next, _ = m.onTick()
	m = next.(Model)
	if m.notice.text != "" {
		t.Fatalf("notice re-armed while already down: %+v", m.notice)
	}
}
