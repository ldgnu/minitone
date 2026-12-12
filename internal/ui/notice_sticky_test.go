package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ldgnu/minitone/internal/source/library"
)

// An error must survive the tick that reaps informational notices: the user
// loses the explanation (and the retry action) otherwise.
func TestErrorNoticeDoesNotExpireOnTick(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.notice = retryNotice("Radio unavailable", errOffline)
	m.notice.at = time.Now().Add(-time.Hour)

	next, _ := m.Update(tickMsg(time.Now()))
	m = next.(Model)
	if !m.notice.active() {
		t.Fatal("a sticky error must survive the tick")
	}

	// The informational notices keep expiring, as before.
	m.notice = infoNotice("queued", "", "")
	m.notice.at = time.Now().Add(-time.Hour)
	next, _ = m.Update(tickMsg(time.Now()))
	m = next.(Model)
	if m.notice.active() {
		t.Fatalf("an informational notice should expire: %+v", m.notice)
	}
}

func TestEscDismissesStickyError(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.focus = FocusList
	m.notice = retryNotice("Radio unavailable", errOffline)

	m = press(t, m, "esc")
	if m.notice.active() {
		t.Fatalf("esc must dismiss the error: %+v", m.notice)
	}
	if m.focus != FocusList {
		t.Fatalf("esc must not move the focus while dismissing: %v", m.focus)
	}
}

func TestRetrySearchesTheLastQuery(t *testing.T) {
	f := newFakeSearch()
	m := newTestModel(t, 100, 30)
	m.sm = f
	m.search.lastQuery = "lofi"
	m.notice = retryNotice("Radio unavailable", errOffline)

	m = press(t, m, "r")
	if got := f.lastQuery(); got != "lofi" {
		t.Fatalf("retry searched %q, want lofi", got)
	}
	if !strings.Contains(m.notice.text, "reintentando") {
		t.Fatalf("notice = %+v", m.notice)
	}
	if !m.search.running {
		t.Fatal("a retry must mark the search as running")
	}
}

func TestRetryConnectsApple(t *testing.T) {
	m := newTestModel(t, 100, 30)
	calls := 0
	m.appleConnect = func(status func(string)) error {
		calls++
		return nil
	}
	m.notice = appleConnectNotice("ctrl+a to sign in")

	next, cmd := m.Update(key("r"))
	m = next.(Model)
	if cmd == nil {
		t.Fatal("r on an Apple notice must return the connect command")
	}
	if calls != 0 {
		t.Fatalf("connect ran before the command: %d", calls)
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if calls != 1 {
		t.Fatalf("connect calls = %d, want 1", calls)
	}
	if !strings.Contains(m.notice.text, "connected") {
		t.Fatalf("notice after connect = %+v", m.notice)
	}
}

func TestRetryRescansTheLibrary(t *testing.T) {
	m := newTestModel(t, 100, 30)
	m.libraryScanner = library.NewWithDirs(nil)
	m.notice = scanRetryNotice(errors.New("permission denied"))

	m = press(t, m, "r")
	if !strings.Contains(m.notice.text, "scanning") {
		t.Fatalf("r must start a scan, notice = %+v", m.notice)
	}
}
