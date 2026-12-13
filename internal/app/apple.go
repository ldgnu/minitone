package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/player"
	"github.com/ldgnu/minitone/internal/source/apple"
)

// appleConnectTimeout bounds how long a search waits for the hidden browser.
//
// The first Apple use has to start Chromium and load music.apple.com, which is
// seconds, not milliseconds — but a search box that hangs forever is worse than
// one that says "not ready". After this the source reports the failure and the
// next search tries again.
const appleConnectTimeout = 30 * time.Second

// appleSource is the lazily-connected Apple Music backend.
//
// Lazy on purpose: the engine costs a hidden Chromium and about 200MB, and
// somebody playing their local library should not pay for a catalogue they are
// not using. It also keeps startup honest — a missing subscription or a broken
// login degrades to one unavailable source instead of a TUI that never appears.
//
// It implements player.AppleBackend, so the router can hold it before the
// engine exists and simply get an error until it does.
type appleSource struct {
	dir string

	mu         sync.Mutex
	client     *apple.Client
	connecting bool
	lastErr    error
	done       chan struct{} // closed when the in-flight connect finishes
	onEnded    func()
}

// appleSessionMarker records that a sign-in once succeeded.
//
// It is the difference between "connect quietly on the next start" and "ask
// first": with the marker we know a session is on disk and the engine comes up
// without a window; without it, the only way to get one is a visible browser,
// which nobody should get because they typed a search term.
const appleSessionMarker = ".minitone-signed-in"

func newAppleSource(dir string) *appleSource {
	a := &appleSource{dir: dir}
	if _, err := os.Stat(filepath.Join(dir, appleSessionMarker)); err == nil {
		a.connect()
	}
	return a
}

// Connected reports whether the engine is up. Cheap and lock-only: the UI calls
// it on every keypress that touches the source selector.
func (a *appleSource) Connected() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.client != nil
}

// Connect brings the engine up and waits for it, sign-in window included. It is
// the blocking body of the ctrl+a action, so it runs inside a tea.Cmd.
func (a *appleSource) Connect(status func(string)) error {
	a.mu.Lock()
	c, connecting, done := a.client, a.connecting, a.done
	a.mu.Unlock()
	if c != nil {
		return nil
	}
	if !connecting {
		// A previous failure must not stop an explicit retry.
		a.mu.Lock()
		a.lastErr = nil
		a.mu.Unlock()
		a.connect()
		a.mu.Lock()
		done = a.done
		a.mu.Unlock()
	}
	if done == nil {
		return errors.New("Apple Music did not start")
	}
	ticker := time.NewTicker(700 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			a.mu.Lock()
			err := a.lastErr
			ok := a.client != nil
			a.mu.Unlock()
			if err != nil {
				return err
			}
			if !ok {
				return errors.New("Apple Music did not connect")
			}
			a.markSignedIn()
			return nil
		case <-ticker.C:
			if status != nil {
				status("waiting for the browser…")
			}
		}
	}
}

// markSignedIn writes the marker the next start reads. Best effort: failing to
// write it only costs a sign-in window next time.
func (a *appleSource) markSignedIn() {
	_ = os.WriteFile(filepath.Join(a.dir, appleSessionMarker), []byte("1\n"), 0o644)
}

// connect starts the engine unless it is already running or being started.
func (a *appleSource) connect() {
	a.mu.Lock()
	if a.client != nil || a.connecting {
		a.mu.Unlock()
		return
	}
	a.connecting = true
	a.lastErr = nil
	done := make(chan struct{})
	a.done = done
	onEnded := a.onEnded
	a.mu.Unlock()

	go func() {
		c, err := apple.New(a.dir, nil)

		a.mu.Lock()
		a.connecting = false
		if err != nil {
			a.lastErr = err
		} else {
			a.client = c
			// When the browser dies the source must answer "not connected" (so
			// appleOK turns false and the UI can say so), instead of keeping a
			// dead client that swallows every command.
			c.OnLost(func() { a.clientLost(c) })
			// The UI registers OnEnded before any engine exists, so replay the
			// registration onto the client that just arrived.
			if onEnded != nil {
				c.OnEnded(onEnded)
			}
		}
		a.mu.Unlock()
		close(done)
	}()
}

// clientLost marks the source disconnected after the browser disappears. A
// stale callback from an older client is ignored.
func (a *appleSource) clientLost(c *apple.Client) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client != c {
		return
	}
	a.client = nil
	a.lastErr = errors.New("Apple Music player closed")
}

// clientOrWait returns the engine, starting it and waiting up to the context
// deadline when it is not up yet.
func (a *appleSource) clientOrWait(ctx context.Context) (*apple.Client, error) {
	a.mu.Lock()
	c, connecting, done, lastErr := a.client, a.connecting, a.done, a.lastErr
	a.mu.Unlock()

	if c != nil {
		return c, nil
	}
	if !connecting {
		if lastErr != nil {
			// Surface the last real reason instead of silently retrying forever.
			return nil, lastErr
		}
		// Not connected and nobody is connecting: this is a deliberate stop,
		// not a race. Say what to do rather than opening a browser mid-search.
		return nil, player.ErrAppleUnavailable
	}

	if done == nil {
		return nil, errors.New("Apple Music is starting")
	}
	select {
	case <-done:
	case <-ctx.Done():
		return nil, fmt.Errorf("Apple Music: %w", ctx.Err())
	case <-time.After(appleConnectTimeout):
		return nil, errors.New("Apple Music is still starting (first run downloads and launches Chromium)")
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client == nil {
		if a.lastErr != nil {
			return nil, a.lastErr
		}
		return nil, errors.New("Apple Music did not connect")
	}
	return a.client, nil
}

// ready is the non-blocking form used by the transport path: a play command
// must never start a browser behind the user's back mid-song.
func (a *appleSource) ready() (*apple.Client, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client != nil {
		return a.client, nil
	}
	if a.lastErr != nil {
		return nil, a.lastErr
	}
	return nil, player.ErrAppleUnavailable
}

// SearchContext satisfies the searcher contract used by search.Manager.
func (a *appleSource) SearchContext(ctx context.Context, term string, limit int) ([]models.Song, error) {
	c, err := a.clientOrWait(ctx)
	if err != nil {
		return nil, err
	}
	return c.SearchContext(ctx, term, limit)
}

// GroupsContext fills the Apple shelves. It waits for the engine like a search
// does: the shelves only matter once somebody is looking at Apple Music, and by
// then connecting is what they asked for.
func (a *appleSource) GroupsContext(ctx context.Context, term string) (apple.Groups, error) {
	c, err := a.clientOrWait(ctx)
	if err != nil {
		return apple.Groups{}, err
	}
	return c.GroupsContext(ctx, term)
}

// Autoplay asks Apple for playable tracks to keep the queue going.
func (a *appleSource) Autoplay(ctx context.Context, artist string, limit int) ([]models.Song, error) {
	c, err := a.clientOrWait(ctx)
	if err != nil {
		return nil, err
	}
	return c.Autoplay(ctx, artist, limit)
}

// Collection lists the tracks of an album or playlist.
func (a *appleSource) Collection(ctx context.Context, kind, id string) ([]models.Song, error) {
	c, err := a.clientOrWait(ctx)
	if err != nil {
		return nil, err
	}
	return c.Collection(ctx, kind, id)
}

// ArtistPage loads one artist's page: the header, the albums and the top
// songs. Like Collection it waits for the engine, because a page is only ever
// asked for from a result that a search already produced.
func (a *appleSource) ArtistPage(ctx context.Context, id string) (apple.ArtistPage, error) {
	c, err := a.clientOrWait(ctx)
	if err != nil {
		return apple.ArtistPage{}, err
	}
	return c.ArtistPage(ctx, id)
}

// Play is called by the router; it waits too, because playing an Apple result
// always follows a search that already brought the engine up.
func (a *appleSource) Play(song models.Song) error {
	ctx, cancel := context.WithTimeout(context.Background(), appleConnectTimeout)
	defer cancel()
	c, err := a.clientOrWait(ctx)
	if err != nil {
		return err
	}
	return c.Play(song)
}

func (a *appleSource) TogglePause() error {
	c, err := a.ready()
	if err != nil {
		return err
	}
	return c.TogglePause()
}

func (a *appleSource) SeekAbsolute(sec float64) error {
	c, err := a.ready()
	if err != nil {
		return err
	}
	return c.SeekAbsolute(sec)
}

func (a *appleSource) SetVolume(v int) error {
	c, err := a.ready()
	if err != nil {
		return err
	}
	return c.SetVolume(v)
}

// SetEQ is part of player.AppleBackend: the router reapplies the stored curve
// when Apple becomes the active backend.
func (a *appleSource) SetEQ(gains [10]int, preamp int) error {
	c, err := a.ready()
	if err != nil {
		return err
	}
	return c.SetEQ(gains, preamp)
}

func (a *appleSource) State() player.AppleState {
	c, err := a.ready()
	if err != nil || c == nil {
		return player.AppleState{}
	}
	s := c.Snapshot()
	return player.AppleState{
		Playing:  s.Playing,
		ID:       s.ID,
		Title:    s.Title,
		Artist:   s.Artist,
		Album:    s.Album,
		Elapsed:  s.Elapsed,
		Duration: s.Duration,
		Volume:   s.Volume,
	}
}

func (a *appleSource) OnEnded(fn func()) {
	a.mu.Lock()
	a.onEnded = fn
	c := a.client
	a.mu.Unlock()
	if c != nil {
		c.OnEnded(fn)
	}
}

func (a *appleSource) Close() {
	a.mu.Lock()
	c := a.client
	a.client = nil
	a.mu.Unlock()
	if c != nil {
		c.Close()
	}
}
