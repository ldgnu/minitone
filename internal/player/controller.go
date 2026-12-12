package player

import "github.com/ldgnu/minitone/internal/models"

// Controller is everything the UI is allowed to ask of playback.
//
// It exists because there are now two backends that cannot be the same thing:
// mpv plays bytes we hand it, and Apple Music plays through MusicKit inside a
// hidden browser. Neither can stand in for the other, so the UI talks to this
// and the Router decides who is listening.
type Controller interface {
	// PlaySong plays an already-resolved song. Backends that need a stream URL
	// resolve it themselves; the Apple backend only needs the catalogue id.
	PlaySong(song models.Song) error
	Stop() error
	TogglePause() error
	SetVolume(v int)
	Volume() int
	ToggleMute()
	// SetEQ applies the 10-band curve (dB, -12..12). A flat curve clears it.
	SetEQ(gains [10]int, preamp int)
	Seek(sec float64)
	SeekAbsolute(sec float64)
	Status() Status

	// OnEnded fires when the current track ends naturally — never on a
	// user-initiated stop, so stopping can't skip the queue.
	OnEnded(fn func())
	OnError(fn func(error))

	// SetPreview shows a track as current without playing it: the restored
	// session, and the screenshot scenarios.
	SetPreview(title, artist, album, source string, elapsed, duration float64, vol int)

	VideoPlaying() bool
	VideoTitle() string
	// PlayVideo is mpv-only: MusicKit has no window we can hand to the user.
	PlayVideo(url, title string) error
}

// PlaySong adapts a resolved song to the mpv path. Songs arrive here with the
// URL already filled in by the resolver (YouTube, Navidrome, local file).
func (p *Player) PlaySong(song models.Song) error {
	url := song.URL
	if url == "" {
		url = song.FilePath
	}
	return p.Play(url, song.Title, song.Artist, song.Album, string(song.Source))
}

// Both backends are held to the same contract at compile time, so a method
// added for one and forgotten on the other is a build error, not a surprise.
var (
	_ Controller = (*Player)(nil)
	_ Controller = (*Router)(nil)
)
