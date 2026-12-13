package ui

import (
	"testing"
	"time"

	"github.com/ldgnu/minitone/internal/ctl"
	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/player"
	"github.com/ldgnu/minitone/internal/queue"
	"github.com/ldgnu/minitone/internal/search"
)

// newCtlModel builds the wrapped model the socket talks to.
func newCtlModel(d Deps) ctlModel {
	if d.Queue == nil {
		d.Queue = queue.New()
	}
	return NewCtlProgram(New(d)).(ctlModel)
}

// feed delivers one message the way the Bubble Tea loop would.
func feed(t *testing.T, c ctlModel, msg any) ctlModel {
	t.Helper()
	next, _ := c.Update(msg)
	wrapped, ok := next.(ctlModel)
	if !ok {
		t.Fatalf("Update returned %T, want ctlModel", next)
	}
	return wrapped
}

// answer simulates the search manager answering one source.
func answer(t *testing.T, c ctlModel, term, source string, songs []models.Song) ctlModel {
	t.Helper()
	if !c.Model.search.pending[source] {
		t.Fatalf("source %q was not pending before its answer", source)
	}
	return feed(t, c, searchEventMsg{ev: search.Event{
		Query:  term,
		Source: source,
		Songs:  songs,
		Done:   true,
	}})
}

func startSearch(t *testing.T, c ctlModel, cmd, query string) (ctlModel, chan ctl.Response) {
	t.Helper()
	reply := make(chan ctl.Response, 1)
	next, _ := c.Update(CtlMsg{Req: ctl.Request{Cmd: cmd, Query: query}, Reply: reply})
	wrapped, ok := next.(ctlModel)
	if !ok {
		t.Fatalf("Update returned %T, want ctlModel", next)
	}
	return wrapped, reply
}

func ctlSongs() map[string][]models.Song {
	return map[string][]models.Song{
		search.SourceYouTube: {
			{ID: "yt1", Source: models.SourceYouTube, Title: "Around the World", Artist: "Daft Punk"},
		},
		search.SourceRadio: {
			{ID: "rad1", Source: models.SourceRadio, Title: "Daft Punk Radio", Artist: "Various"},
		},
		search.SourceLibrary: {
			{ID: "lib1", Source: models.SourceLocal, Title: "Homework", Album: "Daft Punk", Artist: "Daft Punk"},
		},
	}
}

func TestCtlSearchAnswersEverySource(t *testing.T) {
	fs := newFakeSearch()
	c := newCtlModel(Deps{Search: fs})

	c, reply := startSearch(t, c, "search", "daft punk")
	if c.pending == nil {
		t.Fatal("the search was not left pending")
	}
	if got := fs.lastQuery(); got != "daft punk" {
		t.Fatalf("the manager was asked for %q", got)
	}
	if c.Model.search.query != "daft punk" {
		t.Fatalf("the search box does not show the request: %q", c.Model.search.query)
	}

	songs := ctlSongs()
	c = feed(t, c, searchEventMsg{ev: search.Event{Query: "daft punk", Started: true}})
	for _, src := range []string{search.SourceYouTube, search.SourceRadio, search.SourceLibrary} {
		c = answer(t, c, "daft punk", src, songs[src])
	}

	resp := <-reply
	if !resp.OK {
		t.Fatalf("search failed: %+v", resp)
	}
	if len(resp.Results) != 3 {
		t.Fatalf("got %d results, want 3: %+v", len(resp.Results), resp.Results)
	}
	// Canonical source order: the Apple/track sources keep their rank.
	if resp.Results[0].ID != "yt1" || resp.Results[1].ID != "rad1" || resp.Results[2].ID != "lib1" {
		t.Fatalf("results are out of source order: %+v", resp.Results)
	}
	if c.pending != nil {
		t.Fatal("the pending request was not cleared")
	}
}

func TestCtlPlayPlaysTheBestMatch(t *testing.T) {
	fs := newFakeSearch()
	q := queue.New()
	c := newCtlModel(Deps{Search: fs, Queue: q})

	// The query is a title here, so the exact title beats the exact artist the
	// library result carries; the artist tier is covered by
	// TestCtlBestPrefersTheArtistMatch.
	c, reply := startSearch(t, c, "play", "around the world")
	songs := ctlSongs()
	c = feed(t, c, searchEventMsg{ev: search.Event{Query: "around the world", Started: true}})
	for _, src := range []string{search.SourceYouTube, search.SourceRadio, search.SourceLibrary} {
		c = answer(t, c, "around the world", src, songs[src])
	}

	resp := <-reply
	if !resp.OK || resp.Track == nil {
		t.Fatalf("play failed: %+v", resp)
	}
	if resp.Track.ID != "yt1" {
		t.Fatalf("played %q, want the title match yt1", resp.Track.ID)
	}
	if q.Len() != 1 {
		t.Fatalf("queue length = %d, want 1", q.Len())
	}
	if it := q.Current(); it == nil || it.Song.ID != "yt1" {
		t.Fatalf("queue cursor is not on the played song: %+v", it)
	}
}

func TestCtlQueueAppendsWithoutPlaying(t *testing.T) {
	q := queue.New()
	q.Add(models.Song{ID: "existing", Title: "Existing"})
	c := newCtlModel(Deps{Search: newFakeSearch(), Queue: q})

	c, reply := startSearch(t, c, "queue", "daft punk")
	songs := ctlSongs()
	c = feed(t, c, searchEventMsg{ev: search.Event{Query: "daft punk", Started: true}})
	for _, src := range []string{search.SourceYouTube, search.SourceRadio, search.SourceLibrary} {
		c = answer(t, c, "daft punk", src, songs[src])
	}

	resp := <-reply
	if !resp.OK || resp.Track == nil {
		t.Fatalf("queue failed: %+v", resp)
	}
	if q.Len() != 2 {
		t.Fatalf("queue length = %d, want 2", q.Len())
	}
	// Queueing must not move the cursor off what is playing.
	if it := q.Current(); it == nil || it.Song.ID != "existing" {
		t.Fatalf("queueing moved the cursor: %+v", it)
	}
}

func TestCtlSearchWithNothingFound(t *testing.T) {
	c := newCtlModel(Deps{Search: newFakeSearch()})
	c, reply := startSearch(t, c, "search", "zzz")
	c = feed(t, c, searchEventMsg{ev: search.Event{Query: "zzz", Started: true}})
	for _, src := range []string{search.SourceYouTube, search.SourceRadio, search.SourceLibrary} {
		c = answer(t, c, "zzz", src, nil)
	}

	resp := <-reply
	if !resp.OK || len(resp.Results) != 0 {
		t.Fatalf("empty search = %+v, want an empty, successful answer", resp)
	}

	// play with no results is an error, not a silent no-op.
	c, reply = startSearch(t, c, "play", "zzz")
	c = feed(t, c, searchEventMsg{ev: search.Event{Query: "zzz", Started: true}})
	for _, src := range []string{search.SourceYouTube, search.SourceRadio, search.SourceLibrary} {
		c = answer(t, c, "zzz", src, nil)
	}
	resp = <-reply
	if resp.OK || resp.Error == "" {
		t.Fatalf("play with no results = %+v, want an error", resp)
	}
}

func TestCtlSearchRefusesASecondOne(t *testing.T) {
	c := newCtlModel(Deps{Search: newFakeSearch()})
	c, _ = startSearch(t, c, "search", "first")

	reply := make(chan ctl.Response, 1)
	next, _ := c.Update(CtlMsg{Req: ctl.Request{Cmd: "play", Query: "second"}, Reply: reply})
	c = next.(ctlModel)

	resp := <-reply
	if resp.OK || resp.Error == "" {
		t.Fatalf("second search = %+v, want an error", resp)
	}
}

func TestCtlSearchTimesOut(t *testing.T) {
	c := newCtlModel(Deps{Search: newFakeSearch()})
	c, reply := startSearch(t, c, "search", "slow")
	// Pretend the budget is already spent: the next tick must answer, not hang.
	c.pending.deadline = time.Now().Add(-time.Second)
	c = feed(t, c, tickMsg(time.Now()))

	resp := <-reply
	if resp.OK || resp.Error == "" {
		t.Fatalf("timed-out search = %+v, want an error", resp)
	}
	if c.pending != nil {
		t.Fatal("pending survived the timeout")
	}
}

// fakeCtlPlayer is a player.Controller with only what status reads.
type fakeCtlPlayer struct {
	player.Controller
	status player.Status
	vol    int
}

func (f *fakeCtlPlayer) Status() player.Status { return f.status }
func (f *fakeCtlPlayer) Volume() int           { return f.vol }

// New registers callbacks on whatever controller it is given, so the embedded
// nil Controller must not be the one that answers them.
func (f *fakeCtlPlayer) OnEnded(func())      {}
func (f *fakeCtlPlayer) OnError(func(error)) {}
func (f *fakeCtlPlayer) SetEQ([10]int, int)  {}

func TestCtlStatus(t *testing.T) {
	q := queue.New()
	q.Add(models.Song{ID: "a", Title: "One More Time"})
	q.Add(models.Song{ID: "b", Title: "Aerodynamic"})
	q.SetCursor(1)

	fp := &fakeCtlPlayer{
		status: player.Status{
			State:    player.StatePlaying,
			Song:     player.SongInfo{Title: "Aerodynamic", Artist: "Daft Punk", Album: "Discovery", Source: "apple"},
			Elapsed:  12,
			Duration: 212,
			Volume:   70,
		},
		vol: 65,
	}
	m := newCtlModel(Deps{Search: newFakeSearch(), Queue: q, Player: fp, AppleConnected: func() bool { return true }})

	reply := make(chan ctl.Response, 1)
	next, _ := m.Update(CtlMsg{Req: ctl.Request{Cmd: "status"}, Reply: reply})
	if _, ok := next.(ctlModel); !ok {
		t.Fatalf("Update returned %T", next)
	}

	resp := <-reply
	if !resp.OK || resp.Status == nil {
		t.Fatalf("status = %+v", resp)
	}
	st := resp.Status
	if st.Title != "Aerodynamic" || st.Artist != "Daft Punk" || st.Album != "Discovery" {
		t.Fatalf("wrong track in status: %+v", st)
	}
	if st.State != "playing" || st.Source != "apple" {
		t.Fatalf("wrong state/source: %+v", st)
	}
	if st.Elapsed != 12 || st.Duration != 212 || st.Volume != 65 {
		t.Fatalf("wrong position/volume: %+v", st)
	}
	if st.QueueLen != 2 || st.QueuePos != 1 {
		t.Fatalf("wrong queue in status: %+v", st)
	}
	if !st.AppleConnected {
		t.Fatalf("apple connection missing from status: %+v", st)
	}
}

func TestCtlStatusWithoutPlayer(t *testing.T) {
	c := newCtlModel(Deps{Search: newFakeSearch()})
	reply := make(chan ctl.Response, 1)
	next, _ := c.Update(CtlMsg{Req: ctl.Request{Cmd: "status"}, Reply: reply})
	_ = next

	resp := <-reply
	if !resp.OK || resp.Status == nil {
		t.Fatalf("status = %+v", resp)
	}
	if resp.Status.State != "stopped" {
		t.Fatalf("state = %q, want stopped", resp.Status.State)
	}
	if resp.Status.AppleConnected {
		t.Fatal("apple is not connected without a callback")
	}
}

func TestCtlRejectsBadRequests(t *testing.T) {
	c := newCtlModel(Deps{Search: newFakeSearch()})
	for _, req := range []ctl.Request{
		{Cmd: "explode"},
		{Cmd: ""},
		{Cmd: "play"},
	} {
		reply := make(chan ctl.Response, 1)
		next, _ := c.Update(CtlMsg{Req: req, Reply: reply})
		c = next.(ctlModel)
		resp := <-reply
		if resp.OK || resp.Error == "" {
			t.Fatalf("request %+v = %+v, want an error", req, resp)
		}
	}
}

func TestCtlBestPrefersTheArtistMatch(t *testing.T) {
	songs := []models.Song{
		{ID: "loose", Title: "Random Song", Artist: "Nobody"},
		{ID: "match", Title: "Get Lucky", Artist: "Daft Punk"},
	}
	best := ctlBest("daft punk", songs)
	if best == nil || best.ID != "match" {
		t.Fatalf("ctlBest = %+v, want the artist match", best)
	}
	if ctlBest("daft punk", nil) != nil {
		t.Fatal("ctlBest(nil) must be nil")
	}
}

func TestCtlNextReportsTheEndOfTheQueue(t *testing.T) {
	q := queue.New()
	c := newCtlModel(Deps{Search: newFakeSearch(), Queue: q})

	reply := make(chan ctl.Response, 1)
	next, _ := c.Update(CtlMsg{Req: ctl.Request{Cmd: "next"}, Reply: reply})
	if _, ok := next.(ctlModel); !ok {
		t.Fatalf("Update returned %T", next)
	}
	resp := <-reply
	if !resp.OK || resp.Message != "end of queue" {
		t.Fatalf("next on an empty queue = %+v", resp)
	}
}
