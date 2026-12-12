package apple

import (
	"context"
	"errors"
	"testing"
	"time"

	appleeng "github.com/ldgnu/minitone/internal/engine/apple"
)

// newBare builds a Client with no engine: the poller is what these tests drive
// by hand, so no browser (and no network) is needed.
func newBare() *Client {
	return &Client{stop: make(chan struct{}), first: make(chan struct{})}
}

// TestWaitFirstLatePoll is the --apple-login race: main reads the snapshot right
// after New, while the poller only publishes on its first tick. The zero
// snapshot must not be mistaken for "signed out" once the poll lands.
func TestWaitFirstLatePoll(t *testing.T) {
	c := newBare()

	go func() {
		// The first tick arrives well after New returned, which is exactly
		// the window where the old code gave up.
		time.Sleep(300 * time.Millisecond)
		c.store(appleeng.State{Authed: true, Volume: 42, Now: appleeng.Track{Title: "t"}})
	}()

	if c.Snapshot().Authed {
		t.Fatal("snapshot was authed before the first poll")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if !c.WaitFirst(ctx) {
		t.Fatal("WaitFirst gave up before the first snapshot arrived")
	}
	if s := c.Snapshot(); !s.Authed || s.Volume != 42 || s.Title != "t" {
		t.Fatalf("snapshot after first poll = %+v, want the polled state", s)
	}
}

// TestWaitFirstFirstPollAuthedAgain makes sure a second wait returns
// immediately: the flag is a one-shot latch, not a per-poller handshake.
func TestWaitFirstFirstPollAuthedAgain(t *testing.T) {
	c := newBare()
	c.store(appleeng.State{Authed: true})
	for i := 0; i < 3; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		ok := c.WaitFirst(ctx)
		cancel()
		if !ok {
			t.Fatalf("WaitFirst #%d failed after the first poll had landed", i+1)
		}
	}
}

// TestWaitFirstTimeout covers the other half: a browser that never answers must
// not hang --apple-login, so the wait has to respect its context.
func TestWaitFirstTimeout(t *testing.T) {
	c := newBare()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if c.WaitFirst(ctx) {
		t.Fatal("WaitFirst reported a snapshot that never arrived")
	}
}

// TestWaitFirstClose covers shutdown racing the wait: a closed client reports
// no snapshot instead of blocking until the caller's timeout.
func TestWaitFirstClose(t *testing.T) {
	c := newBare()
	close(c.stop)
	if c.WaitFirst(context.Background()) {
		t.Fatal("WaitFirst reported a snapshot after the client closed")
	}
}

// A transient State() failure is not death; a lost connection is, and it must
// clear the snapshot and notify the owner exactly once.
func TestPollErrorDetectsLostBrowser(t *testing.T) {
	c := newBare()
	calls := 0
	c.OnLost(func() { calls++ })

	if c.handlePollError(errors.New("slow CDP round trip"), false) {
		t.Fatal("a transient error stopped the poller")
	}
	if calls != 0 {
		t.Fatal("a transient error notified the owner")
	}
	if !c.handlePollError(errors.New("websocket closed"), true) {
		t.Fatal("a lost browser did not stop the poller")
	}
	if calls != 1 {
		t.Fatalf("OnLost calls = %d, want 1", calls)
	}
	if s := c.Snapshot(); s.Authed || s.Playing || s.Title != "" {
		t.Fatalf("snapshot still looks alive: %+v", s)
	}
	select {
	case <-c.first:
	default:
		t.Fatal("markLost did not release WaitFirst")
	}
}
