// Package apple is the minitone source for Apple Music. Playback itself lives
// in internal/engine/apple, which drives a hidden Chromium over CDP; this layer
// only translates the engine's state into the shapes the rest of the app
// expects from a source, and keeps a cached copy of that state so the UI never
// has to wait on the browser.
package apple

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	appleeng "github.com/ldgnu/minitone/internal/engine/apple"
	"github.com/ldgnu/minitone/internal/models"
)

const (
	// pollEvery is the snapshot refresh period. Every State() is a full CDP
	// round trip, so this is the trade-off between a smooth progress bar and
	// leaving the browser's command queue free for actual commands.
	pollEvery = 700 * time.Millisecond

	// endSlack is how close to the end a pause must sit to count as the track
	// finishing. It has to absorb the poll lag plus MusicKit's rounding of the
	// final position, while staying tight enough that a deliberate pause just
	// before the end is the only thing it can get wrong.
	endSlack = 2 * time.Second

	// defaultLimit is what an unspecified search asks Apple for; it matches the
	// other sources so the result list does not jump when sources are mixed.
	defaultLimit = 10

	// groupsTTL is how long the account-wide lists (liked songs, new music) stay
	// usable. They change on Apple's schedule, not on the user's, and every
	// refresh is a full CDP round trip through the hidden browser.
	groupsTTL = 5 * time.Minute

	// groupsErrTTL is the shorter lifetime of a failure. Caching it stops a
	// broken endpoint (no recommendations in this region, account without a
	// subscription) from being retried on every keystroke, while still letting
	// it recover by itself instead of staying broken until the app restarts.
	groupsErrTTL = 30 * time.Second

	// artistTTL is the short cache for an opened artist page. Top songs and
	// albums move slowly, but a wrong homonym should not stay cached for the
	// whole session.
	artistTTL    = 2 * time.Minute
	artistErrTTL = 30 * time.Second
)

// Groups is what the browse panel shows for Apple Music: the catalogue hits for
// the typed term plus the two account lists that are the same for every term.
type Groups struct {
	Songs, Albums, Playlists, Artists, Liked, New []models.Song
}

// ArtistPage is one artist's catalogue page, ready for the UI.
type ArtistPage struct {
	Name   string
	Genres []string
	Art    string
	Albums []models.Song
	Songs  []models.Song
}

type artistPageEntry struct {
	page ArtistPage
	err  error
	at   time.Time
}

// songCache holds one account-wide list between searches. It is deliberately
// not a generic cache: there are exactly two such lists and their lifetimes are
// the same, so a map of keys would only add the risk of a stale key.
type songCache struct {
	mu     sync.Mutex
	songs  []models.Song
	err    error
	at     time.Time
	filled bool // a load has completed, successfully or not
}

// get returns the cached list, loading it when the entry is missing or expired.
// The lock is held across load on purpose: a burst of keystrokes cannot start a
// burst of identical requests, and the second caller gets the answer the first
// one already paid for.
func (c *songCache) get(load func() ([]models.Song, error)) ([]models.Song, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.filled {
		ttl := groupsTTL
		if c.err != nil {
			ttl = groupsErrTTL
		}
		if time.Since(c.at) < ttl {
			return c.songs, c.err
		}
	}
	songs, err := load()
	c.songs, c.err, c.at, c.filled = songs, err, time.Now(), true
	return songs, err
}

// libraryCache keeps the whole Library() answer: songs, albums and playlists
// come from one CDP call and share one TTL.
type libraryCache struct {
	mu     sync.Mutex
	res    appleeng.SearchResults
	err    error
	at     time.Time
	filled bool
}

func (c *libraryCache) get(load func() (appleeng.SearchResults, error)) (appleeng.SearchResults, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.filled {
		ttl := groupsTTL
		if c.err != nil {
			ttl = groupsErrTTL
		}
		if time.Since(c.at) < ttl {
			return c.res, c.err
		}
	}
	res, err := load()
	c.res, c.err, c.at, c.filled = res, err, time.Now(), true
	return res, err
}

// errSearchSuperseded is returned to a query that was replaced by a newer one
// while the engine was busy. The search manager/UI drops that query anyway.
var errSearchSuperseded = errors.New("apple search superseded")

type searchOutcome struct {
	res appleeng.SearchResults
	err error
}

type searchCall struct {
	ctx  context.Context
	term string
	done chan searchOutcome
}

// Snapshot is the cheap, cached view of the player. The UI reads it several
// times per second while drawing, so it never touches the browser: State() is
// expensive and blocking.
type Snapshot struct {
	Authed, Playing          bool
	ID, Title, Artist, Album string
	Elapsed, Duration        float64 // seconds
	Volume                   int
}

// appleEngine is the part of *appleeng.Engine the source uses. It is an
// interface so shelf/group mapping can be tested without launching a browser.
type appleEngine interface {
	State() (appleeng.State, error)
	Lost() bool
	Search(term string) (appleeng.SearchResults, error)
	Library() (appleeng.SearchResults, error)
	Recommendations() ([]appleeng.Track, error)
	ArtistPage(id string) (appleeng.ArtistPage, error)
	Collection(kind, id string) ([]appleeng.Track, error)
	Play(kind, id string) error
	PlayPause() error
	SeekTo(d time.Duration) error
	SetVolume(v int) error
	SetEQ(gains [10]int, preamp int) error
	Close()
}

// Client is the Apple Music source: one engine, one poller, one snapshot.
// Commands go straight to the engine, which serialises them internally, so the
// type is safe for concurrent use.
type Client struct {
	eng appleEngine

	mu   sync.RWMutex
	snap Snapshot // zero until the first poll lands

	// account and picks are the account-wide data behind the shelves; see
	// libraryCache/songCache for why they are cached.
	account libraryCache
	picks   songCache

	artistMu    sync.Mutex
	artistPages map[string]artistPageEntry

	// first is closed by the first successful poll. Snapshot readers that
	// cannot act on a zero value (the --apple-login check) wait on it instead
	// of racing the poller's first tick.
	first     chan struct{}
	firstOnce sync.Once

	// endMu guards the one-shot end-of-track latch. Only the poller writes it,
	// but OnEnded can be installed from any goroutine at any time.
	endMu   sync.Mutex
	onEnded func()
	ended   bool // the current track's end has already been announced

	// lostMu guards the browser-death callback. The poller is the only writer
	// of the "lost" state, but OnLost can be installed from any goroutine.
	lostMu sync.Mutex
	lost   bool
	onLost func()

	// searchMu serialises catalogue searches. The engine call is not
	// cancellable, so a newer query waits for the current one and only the
	// latest is kept; otherwise typing a phrase would queue several 4s CDP
	// round trips and freeze the UI and the state poller with them.
	searchMu   sync.Mutex
	searchBusy bool
	searchNext *searchCall

	stop     chan struct{}
	stopOnce sync.Once
	poller   sync.WaitGroup
}

// New connects the hidden browser. It blocks while music.apple.com loads and,
// with no stored session, until the user signs in to the window that Connect
// opens for exactly that reason. status receives progress lines and may be nil.
func New(profileDir string, status func(string)) (*Client, error) {
	eng, err := appleeng.Connect(profileDir, status)
	if err != nil {
		return nil, err
	}
	c := &Client{eng: eng, stop: make(chan struct{}), first: make(chan struct{})}
	c.poller.Add(1)
	go c.poll()
	return c, nil
}

// Close stops the poller and closes the browser (gracefully, with a kill as
// the fallback). Safe to call more than once:
// shutdown often runs from both a deferred call and a signal handler.
func (c *Client) Close() {
	c.stopOnce.Do(func() {
		close(c.stop)
		// Closing the engine first also cancels the context an in-flight State()
		// from the poller is waiting on, so waiting for the poller afterwards
		// costs milliseconds instead of the full CDP timeout.
		c.eng.Close()
		c.poller.Wait()
	})
}

// Snapshot returns the last polled state without touching the browser. Before
// the first poll succeeds it is the zero value, which reads as "not playing".
func (c *Client) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.snap
}

// WaitFirst blocks until the poller has published its first snapshot and
// reports whether one arrived before the client closed or ctx was done. A
// caller that cannot tell the initial zero value apart from a real "signed
// out" answer must wait here first: the poller only writes on its first tick,
// which lands a whole pollEvery after New returns.
func (c *Client) WaitFirst(ctx context.Context) bool {
	// Prefer an already-arrived snapshot: the two channels can become ready
	// together, and select would otherwise pick at random between them.
	select {
	case <-c.first:
		return true
	default:
	}
	select {
	case <-c.first:
		return true
	case <-c.stop:
		return false
	case <-ctx.Done():
		return false
	}
}

// SearchContext looks the term up in the full Apple Music catalogue.
func (c *Client) SearchContext(ctx context.Context, term string, limit int) ([]models.Song, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = defaultLimit
	}

	res, err := c.searchCatalogue(ctx, term)
	// Apple refuses some queries (region limits, throttling) and still returns
	// whatever it managed to match. Showing those beats an empty list, so the
	// error only matters when there is nothing to show.
	if err != nil && len(res.Songs) == 0 {
		return nil, fmt.Errorf("apple search: %w", err)
	}
	// The engine call cannot be cancelled, so a query superseded while it was in
	// flight must not win the race and overwrite fresher results.
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// Albums and playlists are dropped on purpose: the result list is songs for
	// now, and mixing kinds there would need a per-kind UI that does not exist.
	songs := make([]models.Song, 0, min(limit, len(res.Songs)))
	for _, t := range res.Songs {
		if len(songs) >= limit {
			break
		}
		if t.ID == "" {
			continue
		}
		songs = append(songs, toSong(t))
	}
	return songs, nil
}

// Autoplay returns up to limit playable songs for the end of the queue.
//
// It prefers the account's recommendations (albums and playlists) and expands
// the first few into their tracks; when that is empty it searches the catalogue
// for the current artist. Both endpoints already existed for the browse panel,
// so this is only a policy on top of them.
func (c *Client) Autoplay(ctx context.Context, artist string, limit int) ([]models.Song, error) {
	if limit <= 0 {
		limit = 8
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var out []models.Song
	var firstErr error
	picks, err := c.recommendations()
	if err != nil && firstErr == nil {
		firstErr = err
	}
	opened := 0
	for _, p := range picks {
		if len(out) >= limit || opened >= 3 {
			break
		}
		if p.Kind != "album" && p.Kind != "playlist" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return out, err
		}
		opened++
		tracks, err := c.Collection(ctx, p.Kind, p.SourceID)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, s := range tracks {
			if s.Kind != "" && s.Kind != "song" {
				continue
			}
			out = append(out, s)
			if len(out) >= limit {
				break
			}
		}
	}

	if len(out) == 0 && artist != "" {
		songs, err := c.SearchContext(ctx, artist, limit)
		if err != nil && firstErr == nil {
			firstErr = err
		}
		out = songs
	}
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	if out == nil {
		out = []models.Song{}
	}
	return out, nil
}

// GroupsContext is the browse panel's one call: catalogue search for the term,
// the account's liked songs and Apple's new-music picks.
//
// The three parts are independent, so one failure does not blank the others —
// a region without recommendations still shows a working search. The returned
// error is the first one hit; the caller is expected to draw whatever did
// arrive and mention the error beside it.
func (c *Client) GroupsContext(ctx context.Context, term string) (Groups, error) {
	if err := ctx.Err(); err != nil {
		return Groups{}, err
	}
	var g Groups
	var errs []error

	if term != "" {
		res, err := c.searchCatalogue(ctx, term)
		if err != nil {
			// Apple still returns what it matched when it refuses a query, so
			// the groups below are filled first and the error is only recorded.
			errs = append(errs, fmt.Errorf("apple search: %w", err))
		}
		g.Songs = toSongs(res.Songs)
		g.Albums = toSongs(res.Albums)
		g.Playlists = toSongs(res.Playlists)
		g.Artists = toSongs(res.Artists)
	} else {
		// No term means "show me what I own": the account's own playlists and
		// albums, which live under /v1/me and open with their p./l. ids. A
		// term is an explicit catalogue search and keeps the old behaviour.
		lib, err := c.library()
		if err != nil {
			errs = append(errs, fmt.Errorf("apple library: %w", err))
		}
		g.Playlists = toSongs(lib.Playlists)
		g.Albums = toSongs(lib.Albums)
	}

	// A cancelled search must not sit through two more browser round trips.
	if err := ctx.Err(); err != nil {
		return g, err
	}
	liked, err := c.likedSongs()
	if err != nil {
		errs = append(errs, fmt.Errorf("apple liked songs: %w", err))
	}
	g.Liked = liked

	if err := ctx.Err(); err != nil {
		return g, err
	}
	picks, err := c.recommendations()
	if err != nil {
		errs = append(errs, fmt.Errorf("apple recommendations: %w", err))
	}
	g.New = picks

	// The engine calls cannot be cancelled, so a term superseded while they
	// were in flight must not be reported as the current result.
	if err := ctx.Err(); err != nil {
		return g, err
	}
	if len(errs) > 0 {
		return g, errs[0]
	}
	return g, nil
}

// library is the cached /v1/me answer: songs, albums and playlists from one
// CDP round trip. A partial answer is kept; a total failure is returned.
func (c *Client) library() (appleeng.SearchResults, error) {
	return c.account.get(func() (appleeng.SearchResults, error) {
		res, err := c.eng.Library()
		if err != nil && len(res.Songs) == 0 && len(res.Albums) == 0 && len(res.Playlists) == 0 {
			return appleeng.SearchResults{}, err
		}
		return res, nil
	})
}

// searchCatalogue runs at most one engine search at a time and keeps only the
// trailing query. The worker starts the engine call, and if a newer query
// arrived meanwhile it discards the result and runs that one. The caller whose
// query was replaced gets errSearchSuperseded; the newest gets the answer.
func (c *Client) searchCatalogue(ctx context.Context, term string) (appleeng.SearchResults, error) {
	call := &searchCall{ctx: ctx, term: term, done: make(chan searchOutcome, 1)}

	c.searchMu.Lock()
	if c.searchBusy {
		if c.searchNext != nil {
			c.searchNext.done <- searchOutcome{err: errSearchSuperseded}
		}
		c.searchNext = call
		c.searchMu.Unlock()
		return waitSearch(call)
	}
	c.searchBusy = true
	c.searchMu.Unlock()

	go c.searchWorker(call)
	return waitSearch(call)
}

func waitSearch(call *searchCall) (appleeng.SearchResults, error) {
	select {
	case out := <-call.done:
		return out.res, out.err
	case <-call.ctx.Done():
		return appleeng.SearchResults{}, call.ctx.Err()
	}
}

func (c *Client) searchWorker(first *searchCall) {
	current := first
	for {
		out := c.searchOnce(current)

		c.searchMu.Lock()
		next := c.searchNext
		c.searchNext = nil
		if next == nil {
			c.searchBusy = false
		}
		c.searchMu.Unlock()

		if next != nil {
			// The result belongs to a query that is already obsolete.
			current.done <- searchOutcome{err: errSearchSuperseded}
			current = next
			continue
		}
		current.done <- out
		return
	}
}

func (c *Client) searchOnce(call *searchCall) searchOutcome {
	if err := call.ctx.Err(); err != nil {
		return searchOutcome{err: err}
	}
	res, err := c.eng.Search(call.term)
	return searchOutcome{res: res, err: err}
}

// likedSongs is the library's songs. The engine reports a permission problem
// and whatever it could read together, so songs that did arrive are kept.
func (c *Client) likedSongs() ([]models.Song, error) {
	res, err := c.library()
	if err != nil && len(res.Songs) == 0 {
		return nil, err
	}
	return toSongs(res.Songs), nil
}

// recommendations is Apple's "New Music" shelf, as albums and playlists.
func (c *Client) recommendations() ([]models.Song, error) {
	return c.picks.get(func() ([]models.Song, error) {
		ts, err := c.eng.Recommendations()
		if err != nil && len(ts) == 0 {
			return nil, err
		}
		return toSongs(ts), nil
	})
}

// toSong maps one engine track onto the source-neutral shape the rest of the app
// stores. Apple has no stream URL: SourceID plus Kind is the whole play
// instruction, so both have to survive the mapping intact.
func toSong(t appleeng.Track) models.Song {
	kind := t.Kind
	if kind == "" {
		kind = "song"
	}
	return models.Song{
		ID:         "apple:" + t.ID,
		Source:     models.SourceApple,
		SourceID:   t.ID,
		Kind:       kind,
		Title:      t.Title,
		Artist:     t.Artist,
		Album:      t.Album,
		Duration:   int(t.Duration.Seconds()),
		TrackCount: t.TrackCount,
		// Apple's MusicKit stream is AAC and Widevine caps it at 256 kbps; the
		// catalogue does not carry a per-track bitrate we can read.
		Format:    "aac",
		Bitrate:   256,
		Thumbnail: t.Art,
	}
}

// toSongs maps a whole list and drops entries without an id: with no id there
// is nothing to play, and a dead row is worse than a missing one.
func toSongs(ts []appleeng.Track) []models.Song {
	out := make([]models.Song, 0, len(ts))
	for _, t := range ts {
		if t.ID == "" {
			continue
		}
		out = append(out, toSong(t))
	}
	return out
}

// Play starts a song through MusicKit's own player.
// Collection returns the tracks of an album or playlist, in order.
//
// Opening a record is a different question from searching for one: the shelf
// lists the container, this lists what is inside it. Long playlists are capped
// by the relationship limit (100), which is Apple's, not ours.
// ArtistPage loads one artist's page with a short cache. Like GroupsContext,
// the lock is held across the CDP call so a burst of the same id cannot stack
// browser round trips.
func (c *Client) ArtistPage(ctx context.Context, id string) (ArtistPage, error) {
	if err := ctx.Err(); err != nil {
		return ArtistPage{}, err
	}
	if id == "" {
		return ArtistPage{}, fmt.Errorf("apple artist: empty id")
	}

	c.artistMu.Lock()
	defer c.artistMu.Unlock()
	if c.artistPages == nil {
		c.artistPages = map[string]artistPageEntry{}
	}
	if e, ok := c.artistPages[id]; ok {
		ttl := artistTTL
		if e.err != nil {
			ttl = artistErrTTL
		}
		if time.Since(e.at) < ttl {
			return e.page, e.err
		}
	}

	raw, err := c.eng.ArtistPage(id)
	if err != nil && len(raw.Albums) == 0 && len(raw.Songs) == 0 && raw.Name == "" {
		c.artistPages[id] = artistPageEntry{err: fmt.Errorf("apple artist: %w", err), at: time.Now()}
		return ArtistPage{}, fmt.Errorf("apple artist: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return ArtistPage{}, err
	}
	page := ArtistPage{
		Name: raw.Name, Genres: raw.Genres, Art: raw.Art,
		Albums: toSongs(raw.Albums), Songs: toSongs(raw.Songs),
	}
	c.artistPages[id] = artistPageEntry{page: page, err: err, at: time.Now()}
	if err != nil {
		return page, fmt.Errorf("apple artist: %w", err)
	}
	return page, nil
}

func (c *Client) Collection(ctx context.Context, kind, id string) ([]models.Song, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if id == "" {
		return nil, fmt.Errorf("apple collection: empty id")
	}
	tracks, err := c.eng.Collection(kind, id)
	if err != nil {
		return nil, fmt.Errorf("apple collection: %w", err)
	}
	return toSongs(tracks), nil
}

func (c *Client) Play(song models.Song) error {
	if song.SourceID == "" {
		return errors.New("apple: song has no catalogue id")
	}
	kind := song.Kind
	if kind == "" {
		kind = "song"
	}
	return c.eng.Play(kind, song.SourceID)
}

// TogglePause flips between playing and paused.
func (c *Client) TogglePause() error { return c.eng.PlayPause() }

// SeekAbsolute jumps to sec from the start of the track.
func (c *Client) SeekAbsolute(sec float64) error {
	return c.eng.SeekTo(time.Duration(sec * float64(time.Second)))
}

// SetVolume clamps to the engine's 0..100 range: the UI slider and stored
// config are not trusted to stay inside it.
func (c *Client) SetVolume(v int) error {
	return c.eng.SetVolume(min(max(v, 0), 100))
}

// SetEQ applies the 10-band curve to the MusicKit player.
func (c *Client) SetEQ(gains [10]int, preamp int) error {
	return c.eng.SetEQ(gains, preamp)
}

// OnEnded installs the callback fired when a track that was playing runs out.
// It fires at most once per track, and nil disables it.
func (c *Client) OnEnded(fn func()) {
	c.endMu.Lock()
	c.onEnded = fn
	c.endMu.Unlock()
}

// poll keeps the snapshot fresh for as long as the client lives.
func (c *Client) poll() {
	defer c.poller.Done()
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()

	// The previous poll is what makes "ended" detectable: a track is over when
	// playing goes true->false, not when a single sample says false.
	var prev struct {
		seen    bool
		playing bool
		id      string
	}

	for {
		select {
		case <-c.stop:
			return
		case <-ticker.C:
		}
		st, err := c.eng.State()
		if err != nil {
			// A failed sample is normally a reload or a slow CDP round trip,
			// not death. Only a lost browser (process gone / websocket closed)
			// ends the poller and marks the source disconnected.
			if c.handlePollError(err, c.eng.Lost()) {
				return
			}
			continue
		}
		c.store(st)

		// A different track, or playback resuming, re-arms the latch so the end
		// of the next track gets reported as well.
		swapped := prev.seen && st.Now.ID != prev.id
		if st.Playing || swapped {
			c.armEnded()
		}

		// Both samples must describe the same track: one that changed while
		// stopped has not just ended, and firing there would skip a song.
		if prev.seen && !swapped &&
			prev.playing && !st.Playing &&
			st.Dur > 0 && st.Pos >= st.Dur-endSlack {
			if fn := c.claimEnded(); fn != nil {
				// Inline, not in a goroutine: the latch already guarantees a
				// single call, and running here keeps the callback ordered
				// against the next poll instead of racing it.
				fn()
			}
		}

		prev.seen, prev.playing, prev.id = true, st.Playing, st.Now.ID
	}
}

// store publishes a fresh engine sample to Snapshot readers.
func (c *Client) store(st appleeng.State) {
	snap := Snapshot{
		Authed:   st.Authed,
		Playing:  st.Playing,
		ID:       st.Now.ID,
		Title:    st.Now.Title,
		Artist:   st.Now.Artist,
		Album:    st.Now.Album,
		Elapsed:  st.Pos.Seconds(),
		Duration: st.Dur.Seconds(),
		Volume:   st.Volume,
	}
	c.mu.Lock()
	c.snap = snap
	c.mu.Unlock()
	c.firstOnce.Do(func() { close(c.first) })
}

// OnLost installs the callback fired when the browser connection disappears.
// It is called at most once, from the poller goroutine.
func (c *Client) OnLost(fn func()) {
	c.lostMu.Lock()
	c.onLost = fn
	lost := c.lost
	c.lostMu.Unlock()
	// A loss between New returning and this registration must not be lost: the
	// owner still has to learn that the browser is gone.
	if lost && fn != nil {
		fn()
	}
}

// handlePollError decides whether a failed State() means the browser died.
// It returns true when the poller should stop. Kept separate from the loop so
// the decision can be tested without a browser.
func (c *Client) handlePollError(err error, lost bool) bool {
	if err == nil || !lost {
		return false
	}
	c.markLost()
	return true
}

// markLost publishes a disconnected snapshot and notifies the owner. The UI
// reads the snapshot between polls; clearing it stops the player bar from
// showing stale Apple state after the process is gone.
func (c *Client) markLost() {
	c.lostMu.Lock()
	if c.lost {
		c.lostMu.Unlock()
		return
	}
	c.lost = true
	fn := c.onLost
	c.lostMu.Unlock()

	c.mu.Lock()
	c.snap = Snapshot{}
	c.mu.Unlock()
	c.firstOnce.Do(func() { close(c.first) })

	if fn != nil {
		fn()
	}
}

// armEnded clears the latch, allowing the current track to report its end once.
func (c *Client) armEnded() {
	c.endMu.Lock()
	c.ended = false
	c.endMu.Unlock()
}

// claimEnded takes the latch and returns the callback to run, or nil when the
// end of this track has already been announced.
func (c *Client) claimEnded() func() {
	c.endMu.Lock()
	defer c.endMu.Unlock()
	if c.ended {
		return nil
	}
	c.ended = true
	return c.onEnded
}
