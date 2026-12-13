package apple

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	appleeng "github.com/ldgnu/minitone/internal/engine/apple"
	"github.com/ldgnu/minitone/internal/models"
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

// fakeEngine implements appleEngine so the shelf mapping can be driven without
// a browser. Only the calls used by GroupsContext/Collection matter here.
type fakeEngine struct {
	lib       appleeng.SearchResults
	libErr    error
	libCalls  int
	search    appleeng.SearchResults
	searchErr error
	recs      []appleeng.Track
	recErr    error
	coll      []appleeng.Track
	collErr   error
	collKind  string
	collID    string

	artist     appleeng.ArtistPage
	artistErr  error
	artistID   string
	artistCall int
}

func (f *fakeEngine) State() (appleeng.State, error) { return appleeng.State{}, nil }
func (f *fakeEngine) Lost() bool                     { return false }
func (f *fakeEngine) Search(string) (appleeng.SearchResults, error) {
	return f.search, f.searchErr
}
func (f *fakeEngine) Library() (appleeng.SearchResults, error) {
	f.libCalls++
	return f.lib, f.libErr
}
func (f *fakeEngine) Recommendations() ([]appleeng.Track, error) { return f.recs, f.recErr }
func (f *fakeEngine) ArtistPage(id string) (appleeng.ArtistPage, error) {
	f.artistID = id
	f.artistCall++
	return f.artist, f.artistErr
}
func (f *fakeEngine) Collection(kind, id string) ([]appleeng.Track, error) {
	f.collKind, f.collID = kind, id
	return f.coll, f.collErr
}
func (f *fakeEngine) Play(string, string) error  { return nil }
func (f *fakeEngine) PlayPause() error           { return nil }
func (f *fakeEngine) SeekTo(time.Duration) error { return nil }
func (f *fakeEngine) SetVolume(int) error        { return nil }
func (f *fakeEngine) SetEQ([10]int, int) error   { return nil }
func (f *fakeEngine) Close()                     {}

// With no term, the Playlists and Albums shelves are the account's own lists,
// not catalogue hits, and one Library() call feeds both them and Liked.
func TestGroupsContextNoTermUsesLibrary(t *testing.T) {
	f := &fakeEngine{
		lib: appleeng.SearchResults{
			Songs:     []appleeng.Track{{ID: "s.1", Kind: "song", Title: "Liked"}},
			Albums:    []appleeng.Track{{ID: "l.album", Kind: "album", Title: "My Album", TrackCount: 10}},
			Playlists: []appleeng.Track{{ID: "p.list", Kind: "playlist", Title: "My List", TrackCount: 42}},
		},
		search: appleeng.SearchResults{
			Playlists: []appleeng.Track{{ID: "catalog", Kind: "playlist", Title: "Catalogue List"}},
		},
	}
	c := newBare()
	c.eng = f

	g, err := c.GroupsContext(context.Background(), "")
	if err != nil {
		t.Fatalf("GroupsContext: %v", err)
	}
	if len(g.Playlists) != 1 || g.Playlists[0].Title != "My List" {
		t.Fatalf("playlists = %+v, want the library list", g.Playlists)
	}
	if g.Playlists[0].SourceID != "p.list" || g.Playlists[0].TrackCount != 42 {
		t.Fatalf("playlist lost its id/count: %+v", g.Playlists[0])
	}
	if len(g.Albums) != 1 || g.Albums[0].Title != "My Album" || g.Albums[0].TrackCount != 10 {
		t.Fatalf("albums = %+v, want the library album", g.Albums)
	}
	if len(g.Liked) != 1 || g.Liked[0].Title != "Liked" {
		t.Fatalf("liked = %+v", g.Liked)
	}
	if len(g.Songs) != 0 {
		t.Fatalf("a no-term browse must not run the catalogue search: %+v", g.Songs)
	}
	if f.libCalls != 1 {
		t.Fatalf("Library() calls = %d, want one shared call", f.libCalls)
	}
}

// A term keeps the catalogue behaviour on the Playlists tab.
func TestGroupsContextTermUsesCatalogue(t *testing.T) {
	f := &fakeEngine{
		search: appleeng.SearchResults{
			Playlists: []appleeng.Track{{ID: "catalog", Kind: "playlist", Title: "Catalogue List"}},
			Albums:    []appleeng.Track{{ID: "calbum", Kind: "album", Title: "Catalogue Album"}},
		},
		lib: appleeng.SearchResults{
			Playlists: []appleeng.Track{{ID: "p.list", Kind: "playlist", Title: "My List"}},
		},
	}
	c := newBare()
	c.eng = f

	g, err := c.GroupsContext(context.Background(), "daft")
	if err != nil {
		t.Fatalf("GroupsContext: %v", err)
	}
	if len(g.Playlists) != 1 || g.Playlists[0].Title != "Catalogue List" {
		t.Fatalf("playlists = %+v, want the catalogue result", g.Playlists)
	}
	if len(g.Albums) != 1 || g.Albums[0].Title != "Catalogue Album" {
		t.Fatalf("albums = %+v, want the catalogue result", g.Albums)
	}
}

// An empty library is a state, not an error: the UI shows its empty action.
func TestGroupsContextEmptyLibrary(t *testing.T) {
	f := &fakeEngine{}
	c := newBare()
	c.eng = f

	g, err := c.GroupsContext(context.Background(), "")
	if err != nil {
		t.Fatalf("empty library should not error: %v", err)
	}
	if len(g.Playlists) != 0 || len(g.Albums) != 0 {
		t.Fatalf("expected empty shelves, got %+v / %+v", g.Playlists, g.Albums)
	}
}

// The library playlist id (p.…) must reach Collection untouched: the engine
// picks the /v1/me endpoint from it.
func TestCollectionPassesLibraryPlaylistID(t *testing.T) {
	f := &fakeEngine{coll: []appleeng.Track{{ID: "s.1", Kind: "song", Title: "One More Time"}}}
	c := newBare()
	c.eng = f

	tracks, err := c.Collection(context.Background(), "playlist", "p.42")
	if err != nil {
		t.Fatal(err)
	}
	if f.collKind != "playlist" || f.collID != "p.42" {
		t.Fatalf("Collection(%q, %q), want playlist/p.42", f.collKind, f.collID)
	}
	if len(tracks) != 1 || tracks[0].Title != "One More Time" {
		t.Fatalf("tracks = %+v", tracks)
	}
}

func TestAppleSongQualityIsConstant(t *testing.T) {
	s := toSong(appleeng.Track{ID: "x", Kind: "song", Title: "T"})
	if s.Format != "aac" || s.Bitrate != 256 {
		t.Fatalf("quality = %q/%d, want aac/256", s.Format, s.Bitrate)
	}
}

// gateEngine blocks every Search until the test releases it, so overlap and
// trailing-query behaviour can be observed.
type gateEngine struct {
	fakeEngine
	mu      sync.Mutex
	calls   []string
	started chan string
	release chan struct{}
}

func (g *gateEngine) Search(term string) (appleeng.SearchResults, error) {
	g.mu.Lock()
	g.calls = append(g.calls, term)
	g.mu.Unlock()
	g.started <- term
	<-g.release
	return appleeng.SearchResults{Songs: []appleeng.Track{{ID: term, Kind: "song", Title: term}}}, nil
}

func (g *gateEngine) callList() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string{}, g.calls...)
}

// Only one engine search runs at a time; the latest query replaces the queued
// one and the old result is discarded.
func TestSearchSingleFlightTrailing(t *testing.T) {
	g := &gateEngine{started: make(chan string, 4), release: make(chan struct{})}
	c := newBare()
	c.eng = g

	type outcome struct {
		songs []models.Song
		err   error
	}
	oldDone := make(chan outcome, 1)
	go func() {
		songs, err := c.SearchContext(context.Background(), "old", 5)
		oldDone <- outcome{songs, err}
	}()
	if term := <-g.started; term != "old" {
		t.Fatalf("first engine term = %q", term)
	}

	newDone := make(chan outcome, 1)
	go func() {
		songs, err := c.SearchContext(context.Background(), "new", 5)
		newDone <- outcome{songs, err}
	}()
	// The newer query must queue, not call the engine concurrently.
	select {
	case term := <-g.started:
		t.Fatalf("second search overlapped the engine with %q", term)
	case <-time.After(80 * time.Millisecond):
	}
	if calls := g.callList(); len(calls) != 1 || calls[0] != "old" {
		t.Fatalf("engine calls while busy = %v", calls)
	}

	g.release <- struct{}{} // finish the old query
	if out := <-oldDone; !errors.Is(out.err, errSearchSuperseded) {
		t.Fatalf("old query = %v, want superseded", out.err)
	}
	if term := <-g.started; term != "new" {
		t.Fatalf("trailing engine term = %q", term)
	}
	g.release <- struct{}{}
	out := <-newDone
	if out.err != nil || len(out.songs) != 1 || out.songs[0].Title != "new" {
		t.Fatalf("new query = %+v / %v", out.songs, out.err)
	}
	if calls := g.callList(); len(calls) != 2 || calls[0] != "old" || calls[1] != "new" {
		t.Fatalf("engine calls = %v", calls)
	}
}

// A timeout error from the engine is returned clearly and the next search is
// free to run (the slot is not left busy).
func TestSearchTimeoutDoesNotBlockNext(t *testing.T) {
	f := &fakeEngine{searchErr: errors.New("Apple search timed out after 4s")}
	c := newBare()
	c.eng = f

	_, err := c.SearchContext(context.Background(), "slow", 5)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("timeout error = %v", err)
	}

	f.searchErr = nil
	f.search = appleeng.SearchResults{Songs: []appleeng.Track{{ID: "ok", Kind: "song", Title: "ok"}}}
	songs, err := c.SearchContext(context.Background(), "next", 5)
	if err != nil || len(songs) != 1 || songs[0].Title != "ok" {
		t.Fatalf("next search = %+v / %v", songs, err)
	}
}
