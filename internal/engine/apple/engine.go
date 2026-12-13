// Package engine drives a headed Chromium running music.apple.com via CDP. The
// window stays mostly offscreen through the first full playback initialization,
// then minimizes. All player operations go through window.MusicKit.
package apple

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	cdpbrowser "github.com/chromedp/cdproto/browser"
	cdpnetwork "github.com/chromedp/cdproto/network"
	cdpruntime "github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"github.com/ldgnu/minitone/internal/logfile"
)

// browserAppID is both the Chromium --class and the sway app_id used to find
// and park the music window on Wayland.
const browserAppID = "minitone-apple"

type Track struct {
	ID, Title, Artist, Album string
	Kind                     string // song | album | playlist | artist
	Duration                 time.Duration
	TrackCount               int
	Art                      string // artwork URL template with {w}/{h} placeholders
}

type State struct {
	Authed       bool // false once the Apple Music session is gone
	Playing      bool
	Initializing bool
	Pos, Dur     time.Duration
	Volume       int // 0..100
	Shuffle      bool
	Repeat       int // 0 off, 1 one, 2 all
	Now          Track
	Queue        []Track
	QueuePos     int
	EQ           bool   // the Web Audio EQ graph is attached to the current <audio> element
	Err          string // last swallowed action rejection, read-and-clear
}

type SearchResults struct {
	Songs, Albums, Playlists, Artists, Recent []Track
}

type windowController interface {
	parkOffscreen(context.Context) error
	ensurePlayable(context.Context) error
	minimize(context.Context) error
}

type cdpWindowController struct{}

type Engine struct {
	mu      sync.Mutex
	ctx     context.Context
	cancels []context.CancelFunc
	park    bool
	primed  bool
	windows windowController
}

var engineLog = logfile.Default()

func launch(dir string, visible bool) (context.Context, []context.CancelFunc) {
	opts := []chromedp.ExecAllocatorOption{
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.UserDataDir(dir),
		chromedp.Flag("autoplay-policy", "no-user-gesture-required"),
		chromedp.Flag("hide-crash-restore-bubble", true),
		chromedp.Flag("disable-session-crashed-bubble", true),
		// The browser stays headed and normal through initial playback setup,
		// then minimizes. Keep Chrome from throttling its background page.
		chromedp.Flag("disable-background-timer-throttling", true),
		chromedp.Flag("disable-backgrounding-occluded-windows", true),
		chromedp.Flag("disable-renderer-backgrounding", true),
		chromedp.Flag("disable-ipc-flooding-protection", true),
		chromedp.Flag("disable-features", "IntensiveWakeUpThrottling"),
		// On Wayland --class becomes the app_id, which is how the sway
		// controller finds the window to move to the scratchpad.
		chromedp.Flag("class", browserAppID),
	}
	if p := browserPath(); p != "" {
		opts = append(opts, chromedp.ExecPath(p))
	}
	if os.Getenv("MINITONE_APPLE_DEBUG") != "" {
		opts = append(opts, chromedp.Flag("auto-open-devtools-for-tabs", true))
	}
	if !visible {
		// Headed window, not true headless — headless has no audio output and
		// unreliable Widevine. macOS clamps the offscreen position to leave a
		// narrow strip visible; open() reapplies normal offscreen bounds via CDP.
		opts = append(opts,
			chromedp.Flag("window-position", "-32000,-32000"),
			chromedp.Flag("window-size", "1000,700"),
		)
	}
	actx, acancel := chromedp.NewExecAllocator(context.Background(), opts...)
	ctx, ccancel := chromedp.NewContext(actx,
		chromedp.WithErrorf(engineLog.Errorf),
		chromedp.WithLogf(engineLog.Printf),
	)
	return ctx, []context.CancelFunc{ccancel, acancel}
}

func closeAll(cancels []context.CancelFunc) {
	for _, c := range cancels {
		c()
	}
}

func open(dir string, visible bool) (context.Context, []context.CancelFunc, error) {
	ctx, cancels := launch(dir, visible)
	if err := chromedp.Run(ctx, chromedp.Navigate("https://music.apple.com/")); err != nil {
		closeAll(cancels)
		return nil, nil, fmt.Errorf("launching browser: %w (install Google Chrome — or Microsoft Edge on Windows — or set AMTUI_CHROME to the browser binary)", err)
	}
	if !visible {
		tctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := newWindowController(browserPID(ctx)).parkOffscreen(tctx)
		cancel()
		if err != nil {
			closeAll(cancels)
			return nil, nil, fmt.Errorf("parking browser window: %w", err)
		}
	}
	return ctx, cancels, nil
}

func parkedWindowBounds() *cdpbrowser.Bounds {
	return &cdpbrowser.Bounds{
		Left:        -32000,
		Top:         -32000,
		Width:       1000,
		Height:      700,
		WindowState: cdpbrowser.WindowStateNormal,
	}
}

func minimizedWindowBounds() *cdpbrowser.Bounds {
	return &cdpbrowser.Bounds{WindowState: cdpbrowser.WindowStateMinimized}
}

// setWindowBounds is a var so window controller tests can watch what bounds a
// platform asks for without a real browser.
var setWindowBounds = func(ctx context.Context, b *cdpbrowser.Bounds) error {
	return chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		id, _, err := cdpbrowser.GetWindowForTarget().Do(ctx)
		if err != nil {
			return err
		}
		return cdpbrowser.SetWindowBounds(id, b).Do(ctx)
	}))
}

// parkOffscreen keeps the headed browser playable while moving almost all of
// its normal window outside the visible desktop.
func parkOffscreen(ctx context.Context) error {
	return setWindowBounds(ctx, parkedWindowBounds())
}

func minimizeWindow(ctx context.Context) error {
	return setWindowBounds(ctx, minimizedWindowBounds())
}

func playableWindowBounds(current *cdpbrowser.Bounds, park bool) *cdpbrowser.Bounds {
	if current == nil || current.WindowState != cdpbrowser.WindowStateMinimized {
		return nil
	}
	if park {
		return parkedWindowBounds()
	}
	return &cdpbrowser.Bounds{WindowState: cdpbrowser.WindowStateNormal}
}

// ensurePlayableWindow restores a minimized browser for initial playback or
// emergency recovery. Normal windows are left exactly where they are.
func ensurePlayableWindow(ctx context.Context, park bool) error {
	return chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		id, current, err := cdpbrowser.GetWindowForTarget().Do(ctx)
		if err != nil {
			return err
		}
		desired := playableWindowBounds(current, park)
		if desired == nil {
			return nil
		}
		return cdpbrowser.SetWindowBounds(id, desired).Do(ctx)
	}))
}

func (cdpWindowController) parkOffscreen(ctx context.Context) error {
	return parkOffscreen(ctx)
}

func (cdpWindowController) ensurePlayable(ctx context.Context) error {
	return ensurePlayableWindow(ctx, true)
}

func (cdpWindowController) minimize(ctx context.Context) error {
	return minimizeWindow(ctx)
}

func (e *Engine) windowController() windowController {
	if e.windows != nil {
		return e.windows
	}
	return cdpWindowController{}
}

func (e *Engine) parkOffscreenLocked() error {
	tctx, cancel := context.WithTimeout(e.ctx, 750*time.Millisecond)
	defer cancel()
	return e.windowController().parkOffscreen(tctx)
}

func (e *Engine) ensurePlayableLocked() error {
	tctx, cancel := context.WithTimeout(e.ctx, 750*time.Millisecond)
	defer cancel()
	return e.windowController().ensurePlayable(tctx)
}

func (e *Engine) minimizeLocked() error {
	tctx, cancel := context.WithTimeout(e.ctx, 750*time.Millisecond)
	defer cancel()
	return e.windowController().minimize(tctx)
}

func (e *Engine) prepareReloadLocked() error {
	if !e.park {
		return nil
	}
	e.primed = false
	if err := e.parkOffscreenLocked(); err != nil {
		return fmt.Errorf("reload: restoring browser window offscreen: %w", err)
	}
	return nil
}

func (e *Engine) updateWindowLifecycleLocked(engineReady, hiddenStall bool) {
	if !e.park {
		return
	}
	if e.primed && hiddenStall {
		if e.ensurePlayableLocked() == nil {
			e.primed = false
		}
		return
	}
	if !e.primed && engineReady {
		if e.minimizeLocked() == nil {
			e.primed = true
		}
	}
}

func poll(ctx context.Context, expr string, timeout time.Duration, what string) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		var ok bool
		tctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := chromedp.Run(tctx, chromedp.Evaluate(expr, &ok))
		cancel()
		if err == nil && ok {
			return nil
		}
		time.Sleep(700 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for %s", what)
}

const mkReady = `typeof MusicKit !== 'undefined' && !!MusicKit.getInstance()`
const mkAuthorized = mkReady + ` && MusicKit.getInstance().isAuthorized === true`
const mkSignedOut = mkReady + ` && MusicKit.getInstance().isAuthorized !== true`

// authGrace is how long a stored session gets to re-authorize after the page
// loads. Loading the page and authorizing are separate moments and the gap is
// visible on every start, so a single look would open a login window — and say
// "login required" — for a session that was never missing.
const authGrace = 8 * time.Second

// Connect launches the mostly-offscreen browser using dir as the Chromium
// profile, and, if the session is missing, walks the user through a visible
// login window. status receives progress messages.
//
// dir is passed in rather than derived here: the profile is the caller's
// business, and a second copy of this package must not share it silently.
func Connect(dir string, status func(string)) (*Engine, error) {
	if dir == "" {
		return nil, errors.New("apple: empty profile dir")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if status == nil {
		status = func(string) {}
	}
	status("launching browser…")
	// MINITONE_APPLE_DEBUG=1 keeps the browser visible with DevTools for live poking
	visible := os.Getenv("MINITONE_APPLE_DEBUG") != ""
	ctx, cancels, err := open(dir, visible)
	if err != nil {
		return nil, err
	}
	status("loading music.apple.com…")
	if err := poll(ctx, mkReady, 90*time.Second, "music.apple.com"); err != nil {
		closeAll(cancels)
		return nil, err
	}
	// MusicKit authorizes a moment after the page loads, so a stored session
	// needs a grace period before it is fair to ask the user to sign in. Only
	// if it stays signed out for that whole window does the login flow run.
	if err := poll(ctx, mkAuthorized, authGrace, "stored session"); err != nil {
		closeAll(cancels)
		status("login required — sign in to Apple Music in the browser window")
		vctx, vcancels, err := open(dir, true)
		if err != nil {
			return nil, err
		}
		if err := poll(vctx, mkAuthorized, 5*time.Minute, "login"); err != nil {
			closeAll(vcancels)
			return nil, err
		}
		// Keep the browser that just authenticated. A close/reopen cycle still
		// costs a full profile load and a fresh authorization poll for no gain;
		// parking this window keeps the live session and lands in the same
		// hidden state.
		status("login detected — parking browser…")
		pctx, pcancel := context.WithTimeout(vctx, 5*time.Second)
		err = newWindowController(browserPID(vctx)).parkOffscreen(pctx)
		pcancel()
		if err != nil {
			closeAll(vcancels)
			return nil, fmt.Errorf("parking browser window: %w", err)
		}
		ctx, cancels = vctx, vcancels
	}
	var ok bool
	_ = chromedp.Run(ctx, chromedp.Evaluate(autoplayJS, &ok))
	status("connected")
	return &Engine{
		ctx:     ctx,
		cancels: cancels,
		park:    !visible,
		windows: newWindowController(browserPID(ctx)),
	}, nil
}

// browserCloseTimeout bounds the graceful shutdown. Chromium flushes the
// profile when it receives Browser.close; killing it first is what loses the
// Apple Music session, so the kill is only the fallback.
const browserCloseTimeout = 3 * time.Second

// closeThenKill asks the browser to close and only kills it when the graceful
// path errors or takes longer than timeout. The two operations are injected so
// their order can be tested without a real browser.
func closeThenKill(closeFn func() error, killFn func() error, timeout time.Duration) {
	done := make(chan error, 1)
	go func() { done <- closeFn() }()
	select {
	case err := <-done:
		if err == nil {
			return
		}
	case <-time.After(timeout):
	}
	_ = killFn()
}

// Lost reports whether the browser connection is gone: the CDP context is
// cancelled or its websocket has closed. The source poller uses this to stop
// pretending a dead browser is just a slow sample.
func (e *Engine) Lost() bool {
	e.mu.Lock()
	ctx := e.ctx
	e.mu.Unlock()
	if ctx == nil || ctx.Err() != nil {
		return true
	}
	if c := chromedp.FromContext(ctx); c != nil && c.Browser != nil {
		select {
		case <-c.Browser.LostConnection:
			return true
		default:
		}
	}
	return false
}

func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	ctx := e.ctx
	closeFn := func() error {
		tctx, cancel := context.WithTimeout(ctx, browserCloseTimeout)
		defer cancel()
		return chromedp.Cancel(tctx)
	}
	killFn := func() error {
		if c := chromedp.FromContext(ctx); c != nil && c.Browser != nil {
			if p := c.Browser.Process(); p != nil {
				return p.Kill()
			}
		}
		return nil
	}
	closeThenKill(closeFn, killFn, browserCloseTimeout)
	closeAll(e.cancels)
}

func awaitPromise(p *cdpruntime.EvaluateParams) *cdpruntime.EvaluateParams {
	return p.WithAwaitPromise(true)
}

// do runs fire-and-forget JS; the snippet must end with `return true`.
func (e *Engine) do(js string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.park && !e.primed {
		_ = e.ensurePlayableLocked()
	}
	tctx, cancel := context.WithTimeout(e.ctx, 10*time.Second)
	defer cancel()
	var ok bool
	return chromedp.Run(tctx, chromedp.Evaluate(js, &ok, awaitPromise))
}

// evalJSON runs JS returning a JSON string and unmarshals it into out.
func (e *Engine) evalJSON(js string, out any) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.evalJSONLocked(js, out)
}

func (e *Engine) evalJSONLocked(js string, out any) error {
	tctx, cancel := context.WithTimeout(e.ctx, 10*time.Second)
	defer cancel()
	var raw string
	if err := chromedp.Run(tctx, chromedp.Evaluate(js, &raw, awaitPromise)); err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), out)
}

type jsTrack struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
	Kind   string `json:"kind"`
	DurMs  int    `json:"durMs"`
	Count  int    `json:"count"`
	Art    string `json:"art"`
}

func (t jsTrack) track() Track {
	return Track{
		ID: t.ID, Title: t.Title, Artist: t.Artist, Album: t.Album, Kind: t.Kind,
		Duration:   time.Duration(t.DurMs) * time.Millisecond,
		TrackCount: t.Count,
		Art:        t.Art,
	}
}

func tracks(ts []jsTrack) []Track {
	out := make([]Track, len(ts))
	for i, t := range ts {
		out[i] = t.track()
	}
	return out
}

func (e *Engine) State() (State, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var raw struct {
		Err          string    `json:"err"`
		Authed       bool      `json:"authed"`
		Playing      bool      `json:"playing"`
		Initializing bool      `json:"initializing"`
		EngineReady  bool      `json:"engineReady"`
		HiddenStall  bool      `json:"hiddenStall"`
		EQ           bool      `json:"eq"`
		Pos          float64   `json:"pos"`
		Dur          float64   `json:"dur"`
		Volume       int       `json:"volume"`
		Shuffle      bool      `json:"shuffle"`
		Repeat       int       `json:"repeat"`
		Now          *jsTrack  `json:"now"`
		QueuePos     int       `json:"queuePos"`
		Queue        []jsTrack `json:"queue"`
	}
	if err := e.evalJSONLocked(stateJS, &raw); err != nil {
		return State{}, err
	}
	e.updateWindowLifecycleLocked(raw.EngineReady, raw.HiddenStall)
	st := State{
		Authed:       raw.Authed,
		Playing:      raw.Playing,
		Initializing: raw.Initializing,
		Pos:          time.Duration(raw.Pos * float64(time.Second)),
		Dur:          time.Duration(raw.Dur * float64(time.Second)),
		Volume:       raw.Volume, Shuffle: raw.Shuffle, Repeat: raw.Repeat,
		QueuePos: raw.QueuePos, Queue: tracks(raw.Queue), EQ: raw.EQ, Err: raw.Err,
	}
	if raw.Now != nil {
		st.Now = raw.Now.track()
	}
	return st, nil
}

// PlayPause pauses via MusicKit's player (PlayActivity must see pause),
// then resumes through the ladder in playPauseJS.
func (e *Engine) PlayPause() error     { return e.do(playPauseJS) }
func (e *Engine) Next() error          { return e.do(nextJS) }
func (e *Engine) Prev() error          { return e.do(prevJS) }
func (e *Engine) ToggleShuffle() error { return e.do(shuffleJS) }
func (e *Engine) CycleRepeat() error   { return e.do(repeatJS) }
func (e *Engine) JumpTo(i int) error   { return e.do(fmt.Sprintf(jumpJS, i)) }
func (e *Engine) SeekTo(d time.Duration) error {
	return e.do(fmt.Sprintf(seekJS, d.Seconds()))
}
func (e *Engine) SetVolume(v int) error {
	return e.do(fmt.Sprintf(volumeJS, float64(min(max(v, 0), 100))/100))
}

// eqPreampDB is the anti-clip preamp: pull everything down by the loudest
// boost so the chain's peak output never exceeds the unprocessed signal.
func eqPreampDB(gains [10]int) float64 {
	max := 0
	for _, g := range gains {
		if g > max {
			max = g
		}
	}
	return float64(-max)
}

// SetEQ attaches/updates the 10-band Web Audio EQ graph. The user preamp is
// added to the anti-clip preamp derived from the loudest boost.
func (e *Engine) SetEQ(gains [10]int, preamp int) error {
	b, err := json.Marshal(gains)
	if err != nil {
		return err
	}
	if preamp < -12 {
		preamp = -12
	}
	if preamp > 12 {
		preamp = 12
	}
	return e.do(fmt.Sprintf(eqJS, string(b), eqPreampDB(gains)+float64(preamp)))
}

var kinds = map[string]bool{"song": true, "album": true, "playlist": true}

func (e *Engine) Play(kind, id string) error {
	if !kinds[kind] {
		return fmt.Errorf("unknown kind %q", kind)
	}
	return e.do(fmt.Sprintf(playItemJS, kind, jsStr(id)))
}

func (e *Engine) QueueNext(kind, id string) error {
	if !kinds[kind] {
		return fmt.Errorf("unknown kind %q", kind)
	}
	return e.do(fmt.Sprintf(queueNextJS, kind, jsStr(id)))
}

func (e *Engine) QueueLater(kind, id string) error {
	if !kinds[kind] {
		return fmt.Errorf("unknown kind %q", kind)
	}
	return e.do(fmt.Sprintf(queueLaterJS, kind, jsStr(id)))
}

func (e *Engine) results(js string) (SearchResults, error) {
	var raw struct {
		Songs     []jsTrack `json:"songs"`
		Albums    []jsTrack `json:"albums"`
		Playlists []jsTrack `json:"playlists"`
		Artists   []jsTrack `json:"artists"`
		Recent    []jsTrack `json:"recent"`
		Err       string    `json:"err"` // Apple refused the query and said why
	}
	if err := e.evalJSON(js, &raw); err != nil {
		return SearchResults{}, err
	}
	res := SearchResults{
		Songs: tracks(raw.Songs), Albums: tracks(raw.Albums),
		Playlists: tracks(raw.Playlists), Artists: tracks(raw.Artists),
		Recent: tracks(raw.Recent),
	}
	if raw.Err != "" {
		// Whatever did come back is still worth showing alongside the reason.
		return res, errors.New(raw.Err)
	}
	return res, nil
}

// Search queries the full Apple Music catalog.
func (e *Engine) Search(term string) (SearchResults, error) {
	return e.results(fmt.Sprintf(searchJS, jsStr(term)))
}

// Library returns the user's own songs, albums and playlists.
func (e *Engine) Library() (SearchResults, error) {
	return e.results(libraryJS)
}

// Collection returns the tracks of one album or playlist, in Apple's order.
//
// The kind is validated here, before any JS runs, so a typo becomes a clear
// error instead of a request to some unrelated path. Which endpoint owns an id
// is decided inside the snippet: catalogue ids and library ids ("p.", "l.")
// are not interchangeable and the API answers the wrong one with a 404.
func (e *Engine) Collection(kind, id string) ([]Track, error) {
	if kind != "album" && kind != "playlist" {
		return nil, fmt.Errorf("unknown collection kind %q (want album or playlist)", kind)
	}
	if id == "" {
		return nil, fmt.Errorf("empty %s id", kind)
	}
	var raw struct {
		Tracks []jsTrack `json:"tracks"`
		Err    string    `json:"err"`
	}
	if err := e.evalJSON(fmt.Sprintf(collectionJS, jsStr(kind), jsStr(id)), &raw); err != nil {
		return nil, err
	}
	// A partial page is still worth showing next to the reason Apple gave.
	out := tracks(raw.Tracks)
	if raw.Err != "" {
		return out, errors.New(raw.Err)
	}
	return out, nil
}

// ArtistPage is one artist's catalogue page: identity, top songs and albums.
// Genres are what lets the UI tell two homonymous artists apart; Art is an
// artwork template with {w}/{h} placeholders, like every other Track.
type ArtistPage struct {
	Name   string
	Genres []string
	Art    string
	Albums []Track
	Songs  []Track
}

// ArtistPage loads the artist endpoints independently, so one failed section
// still leaves the rest usable. A non-empty error is returned with whatever did
// arrive, matching Collection and Recommendations.
func (e *Engine) ArtistPage(id string) (ArtistPage, error) {
	if id == "" {
		return ArtistPage{}, fmt.Errorf("empty artist id")
	}
	var raw struct {
		Name   string    `json:"name"`
		Genres []string  `json:"genres"`
		Art    string    `json:"art"`
		Albums []jsTrack `json:"albums"`
		Songs  []jsTrack `json:"songs"`
		Err    string    `json:"err"`
	}
	if err := e.evalJSON(fmt.Sprintf(artistPageJS, jsStr(id)), &raw); err != nil {
		return ArtistPage{}, err
	}
	page := ArtistPage{
		Name: raw.Name, Genres: raw.Genres, Art: raw.Art,
		Albums: tracks(raw.Albums), Songs: tracks(raw.Songs),
	}
	if raw.Err != "" {
		return page, errors.New(raw.Err)
	}
	return page, nil
}

// Recommendations is the account's "New Music" shelf, flattened into albums and
// playlists. A section that only holds stations or songs contributes nothing:
// this feeds a browse list, not a radio. Failures are returned as they come —
// an account without recommendations is a real state, not an empty shelf.
func (e *Engine) Recommendations() ([]Track, error) {
	var raw struct {
		Tracks []jsTrack `json:"tracks"`
		Err    string    `json:"err"`
	}
	if err := e.evalJSON(recommendationsJS, &raw); err != nil {
		return nil, err
	}
	out := tracks(raw.Tracks)
	if raw.Err != "" {
		return out, errors.New(raw.Err)
	}
	return out, nil
}

// Account is who the browser profile is signed in as. Name and Handle are empty
// for a subscriber who never made an Apple Music profile.
type Account struct {
	Name       string `json:"name"`
	Handle     string `json:"handle"`
	Storefront string `json:"storefront"` // "United States"
	Country    string `json:"country"`    // "us"
}

func (e *Engine) Account() (Account, error) {
	var a Account
	err := e.evalJSON(accountJS, &a)
	return a, err
}

// SignOut drops the MusicKit user token, leaving the Apple ID cookies in the
// profile — signing back in does not ask for a password.
func (e *Engine) SignOut() error {
	// unauthorize() only clears MusicKit's own copy of the token. Best effort:
	// the cookies below are what actually carry the session across a restart.
	_ = e.do(signOutJS)
	e.mu.Lock()
	defer e.mu.Unlock()
	tctx, cancel := context.WithTimeout(e.ctx, 15*time.Second)
	defer cancel()
	// media-user-token is the session; mut-refresh mints a new one, so leaving
	// either behind means the next launch signs itself straight back in. Only
	// music.apple.com is touched — the Apple ID cookies on apple.com stay, so
	// signing back in does not ask for a password.
	if err := chromedp.Run(tctx, chromedp.ActionFunc(func(c context.Context) error {
		for _, name := range []string{"media-user-token", "mut-refresh"} {
			if err := cdpnetwork.DeleteCookies(name).WithDomain(".music.apple.com").Do(c); err != nil {
				return err
			}
		}
		return nil
	})); err != nil {
		return err
	}
	return poll(e.ctx, mkSignedOut, 10*time.Second, "sign-out")
}

// Reload reloads music.apple.com in place — the un-wedge lever when the web
// player's media pipeline gets stuck. The MusicKit queue does not survive.
func (e *Engine) Reload() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.prepareReloadLocked(); err != nil {
		return err
	}
	tctx, cancel := context.WithTimeout(e.ctx, 20*time.Second)
	defer cancel()
	if err := chromedp.Run(tctx, chromedp.Navigate("https://music.apple.com/")); err != nil {
		return err
	}
	if err := poll(e.ctx, mkReady, 60*time.Second, "reload"); err != nil {
		return err
	}
	var ok bool
	_ = chromedp.Run(e.ctx, chromedp.Evaluate(autoplayJS, &ok))
	return nil
}

func jsStr(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
