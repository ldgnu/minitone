package player

import (
	"errors"
	"sync"

	"github.com/ldgnu/minitone/internal/models"
)

// ErrAppleUnavailable is returned when a song from the Apple catalogue reaches
// the router without a MusicKit session behind it. It is a configuration
// problem, not a playback one, so the message says what to fix.
var ErrAppleUnavailable = errors.New("Apple Music is not connected (ctrl+a connects it)")

// AppleState is the slice of the Apple engine's state the router mirrors.
//
// It is deliberately its own type instead of the engine's: the router must not
// depend on how the Apple side reports itself, and this keeps `internal/player`
// free of imports from `internal/source`.
type AppleState struct {
	Playing           bool
	ID                string
	Title             string
	Artist            string
	Album             string
	Elapsed, Duration float64
	Volume            int
}

// AppleBackend is the whole of what the router needs from the Apple engine.
type AppleBackend interface {
	Play(song models.Song) error
	TogglePause() error
	SeekAbsolute(sec float64) error
	SetVolume(v int) error
	SetEQ(gains [10]int, preamp int) error
	State() AppleState
	OnEnded(fn func())
	Close()
}

// Router sends each song to the backend that can actually play it.
//
// Why a router instead of teaching mpv about Apple: mpv plays bytes, and Apple
// Music only ever hands out Widevine-encrypted HLS. Decrypting it is not an
// option we take, so the song plays inside Apple's own player and mpv has
// nothing to do. Conversely MusicKit cannot open a local file. Two backends,
// one transport.
type Router struct {
	mpv   *Player
	apple AppleBackend

	mu     sync.RWMutex
	active models.SourceType
	// appleMutedVolume remembers the level before a mute so unmuting restores
	// it; MusicKit has no mute of its own.
	appleMutedVolume int
	appleMuted       bool

	onEnded func()
	onError func(error)

	// eq is the last curve, kept so a source switch reapplies it to the other
	// backend.
	eqGains  [10]int
	eqPreamp int
}

// NewRouter wraps an mpv player and, optionally, an Apple backend. A nil apple
// backend is valid: every Apple song then reports ErrAppleUnavailable and the
// rest of the player keeps working.
func NewRouter(mpv *Player, apple AppleBackend) *Router {
	r := &Router{mpv: mpv, apple: apple}
	if mpv != nil {
		mpv.OnEnded(r.ended)
		mpv.OnError(func(err error) { r.failed(err) })
	}
	if apple != nil {
		apple.OnEnded(r.ended)
	}
	return r
}

func (r *Router) ended() {
	r.mu.RLock()
	fn := r.onEnded
	r.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

func (r *Router) failed(err error) {
	r.mu.RLock()
	fn := r.onError
	r.mu.RUnlock()
	if fn != nil && err != nil {
		fn(err)
	}
}

func (r *Router) isApple() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.active == models.SourceApple
}

// claim records which backend just took the track, and silences the other one
// so two songs can never play at once.
func (r *Router) claim(source models.SourceType) {
	r.mu.Lock()
	r.active = source
	r.mu.Unlock()

	if source == models.SourceApple {
		if r.mpv != nil {
			_ = r.mpv.Stop()
		}
		return
	}
	if r.apple != nil && r.apple.State().Playing {
		_ = r.apple.TogglePause()
	}
	r.applyEQ()
}

// SetEQ stores the curve and applies it to both backends, so switching between
// Apple and mpv never loses it.
func (r *Router) SetEQ(gains [10]int, preamp int) {
	r.mu.Lock()
	r.eqGains, r.eqPreamp = gains, preamp
	r.mu.Unlock()
	r.applyEQ()
}

func (r *Router) applyEQ() {
	r.mu.RLock()
	gains, preamp := r.eqGains, r.eqPreamp
	r.mu.RUnlock()
	if r.apple != nil {
		_ = r.apple.SetEQ(gains, preamp)
	}
	if r.mpv != nil {
		r.mpv.SetEQ(gains, preamp)
	}
}

// PlaySong plays the track through the backend its source belongs to.
func (r *Router) PlaySong(song models.Song) error {
	if song.Source == models.SourceApple {
		if r.apple == nil {
			return ErrAppleUnavailable
		}
		if err := r.apple.Play(song); err != nil {
			return err
		}
		r.claim(models.SourceApple)
		return nil
	}
	if r.mpv == nil {
		return ErrNotInstalled
	}
	if err := r.mpv.PlaySong(song); err != nil {
		return err
	}
	r.claim(song.Source)
	return nil
}

// Status reports the active backend's state, in the shape the UI already knows.
func (r *Router) Status() Status {
	if r.isApple() && r.apple != nil {
		return statusOf(r.apple.State())
	}
	if r.mpv == nil {
		return Status{}
	}
	return r.mpv.Status()
}

func statusOf(st AppleState) Status {
	state := StateStopped
	switch {
	case st.Playing:
		state = StatePlaying
	case st.Title != "":
		// MusicKit holds the track loaded and paused rather than stopping it.
		state = StatePaused
	}
	return Status{
		State: state,
		Song: SongInfo{
			Title:  st.Title,
			Artist: st.Artist,
			Album:  st.Album,
			Source: string(models.SourceApple),
		},
		Elapsed:  st.Elapsed,
		Duration: st.Duration,
		Volume:   st.Volume,
	}
}

func (r *Router) Stop() error {
	if r.isApple() && r.apple != nil {
		if r.apple.State().Playing {
			if err := r.apple.TogglePause(); err != nil {
				return err
			}
		}
		return r.apple.SeekAbsolute(0)
	}
	if r.mpv == nil {
		return nil
	}
	return r.mpv.Stop()
}

func (r *Router) TogglePause() error {
	if r.isApple() && r.apple != nil {
		return r.apple.TogglePause()
	}
	if r.mpv == nil {
		return nil
	}
	return r.mpv.TogglePause()
}

// Seek moves relative to where playback is now, on whichever backend owns it.
func (r *Router) Seek(sec float64) {
	if r.isApple() && r.apple != nil {
		st := r.apple.State()
		r.SeekAbsolute(st.Elapsed + sec)
		return
	}
	if r.mpv != nil {
		r.mpv.Seek(sec)
	}
}

func (r *Router) SeekAbsolute(sec float64) {
	if r.isApple() && r.apple != nil {
		if sec < 0 {
			sec = 0
		}
		_ = r.apple.SeekAbsolute(sec)
		return
	}
	if r.mpv != nil {
		r.mpv.SeekAbsolute(sec)
	}
}

func (r *Router) SetVolume(v int) {
	if r.isApple() && r.apple != nil {
		if v < 0 {
			v = 0
		}
		if v > 100 {
			v = 100
		}
		// A volume key while muted is an unmute, not a level.
		r.mu.Lock()
		r.appleMuted = false
		r.mu.Unlock()
		_ = r.apple.SetVolume(v)
		return
	}
	if r.mpv != nil {
		r.mpv.SetVolume(v)
	}
}

func (r *Router) Volume() int {
	if r.isApple() && r.apple != nil {
		return r.apple.State().Volume
	}
	if r.mpv == nil {
		return 0
	}
	return r.mpv.Volume()
}

func (r *Router) ToggleMute() {
	if r.isApple() && r.apple != nil {
		st := r.apple.State()
		r.mu.Lock()
		muted := r.appleMuted
		r.appleMuted = !muted
		saved := r.appleMutedVolume
		if !muted {
			r.appleMutedVolume = st.Volume
		}
		r.mu.Unlock()
		if muted {
			if saved <= 0 {
				saved = 70
			}
			_ = r.apple.SetVolume(saved)
			return
		}
		_ = r.apple.SetVolume(0)
		return
	}
	if r.mpv != nil {
		r.mpv.ToggleMute()
	}
}

func (r *Router) OnEnded(fn func()) {
	r.mu.Lock()
	r.onEnded = fn
	r.mu.Unlock()
}

func (r *Router) OnError(fn func(error)) {
	r.mu.Lock()
	r.onError = fn
	r.mu.Unlock()
}

// SetPreview forwards to mpv: it is a UI convenience (the restored session and
// the screenshots), not playback, and MusicKit has no equivalent that would
// not start a track for real.
func (r *Router) SetPreview(title, artist, album, source string, elapsed, duration float64, vol int) {
	if r.mpv != nil {
		r.mpv.SetPreview(title, artist, album, source, elapsed, duration, vol)
	}
}

// Video mode is mpv-only: MusicKit has no video output we can hand to a window.
func (r *Router) VideoPlaying() bool {
	return r.mpv != nil && r.mpv.VideoPlaying()
}

func (r *Router) VideoTitle() string {
	if r.mpv == nil {
		return ""
	}
	return r.mpv.VideoTitle()
}

// PlayVideo forwards to mpv and takes playback away from MusicKit, which would
// otherwise keep a paused track loaded against a window that is now mpv's.
func (r *Router) PlayVideo(url, title string) error {
	if r.mpv == nil {
		return ErrNotInstalled
	}
	if r.apple != nil && r.apple.State().Playing {
		_ = r.apple.TogglePause()
	}
	r.mu.Lock()
	r.active = models.SourceYouTube
	r.mu.Unlock()
	return r.mpv.PlayVideo(url, title)
}

// Close releases the Apple engine (the browser dies with it). mpv is closed by
// the owner, which already does so in App.shutdown.
func (r *Router) Close() {
	if r.apple != nil {
		r.apple.Close()
	}
}
