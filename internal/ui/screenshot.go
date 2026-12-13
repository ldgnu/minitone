package ui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"github.com/ldgnu/minitone/internal/eq"
	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/player"
	"github.com/ldgnu/minitone/internal/queue"
	"github.com/ldgnu/minitone/internal/search"
	"github.com/ldgnu/minitone/internal/source/library"
	"github.com/ldgnu/minitone/internal/store"
)

// Scenarios renders one static frame per UI state, so the README screenshots
// (and any manual check) exercise the real View() without touching mpv.
var Scenarios = []string{
	"welcome", "welcome-playing", "search", "playing", "queue", "favorites",
	"history", "library", "playlists", "details", "help", "video",
	"searching", "error", "noresults", "confirm", "compact", "narrow", "bigplayer",
	"bigplayer-collapsed", "apple", "apple-playlists", "jump-album", "jump-artist",
	"apple-art", "covers", "fuentes", "eq", "queue-100", "album-open", "artist-page",
}

// Screenshot renders a static frame of the UI for the given scenario.
func Screenshot(scenario string, w, h int, theme string) string {
	return screenshotModel(scenario, w, h, theme).View()
}

// screenshotModel builds the same state Screenshot renders, so tests can tweak
// one field (the big player, a theme) and render it without duplicating the
// fixtures.
//
// The "compact" and "narrow" scenarios force a small window, so they can be
// checked for overflow independently of the caller's size. They only shrink
// the requested box, never grow past it: a caller asking for 40x12 must not
// receive 14 rows back.
func screenshotModel(scenario string, w, h int, theme string) Model {
	switch scenario {
	case "compact":
		if w >= 64 && h >= 16 {
			w, h = 64, 16
		}
	case "narrow":
		if w >= 40 && h >= 14 {
			w, h = 40, 14
		}
	}

	p := player.New()
	q := queue.New()
	favs := store.NewFavorites("")
	hist := store.NewHistory("", store.DefaultHistoryMax)
	playls := store.NewPlaylists("")

	m := New(Deps{
		Player: p, Queue: q, Favs: favs, History: hist, Playlists: playls,
		Library: library.NewWithDirs(nil), Theme: theme,
	})
	m.width = w
	m.height = h
	m.sources = []search.Source{
		{Name: search.SourceYouTube, Enabled: true},
		{Name: search.SourceRadio, Enabled: true},
		{Name: search.SourceNavidrome, Enabled: true},
		{Name: search.SourceLibrary, Enabled: true},
	}

	yt := func(title, artist string, dur, bit int) models.Song {
		return models.Song{
			ID: "yt:" + title, Source: models.SourceYouTube, SourceID: "abc",
			Title: title, Artist: artist, Duration: dur, Bitrate: bit,
			Format:    "opus",
			Thumbnail: "https://i.ytimg.com/vi/abc/hqdefault.jpg",
		}
	}
	radio := func(title, genre string) models.Song {
		return models.Song{
			ID:     "radio:" + title,
			Source: models.SourceRadio,
			Title:  title,
			Genre:  genre,
			URL:    "https://stream.example/" + title,
		}
	}
	local := func(title, artist, album string, dur int) models.Song {
		return models.Song{
			ID: "local:" + title, Source: models.SourceLocal,
			Title: title, Artist: artist, Album: album, Duration: dur,
			FilePath: "/home/you/Music/" + artist + "/" + album + "/" + title + ".flac",
			Format:   "flac",
		}
	}

	groups := func(query string, items ...models.Song) {
		m.search.query = query
		m.search.term = query
		m.search.bySource = map[string][]models.Song{}
		m.search.pending = map[string]bool{}
		m.search.failures = map[string]error{}
		bySource := map[string][]models.Song{}
		bySource[search.SourceYouTube] = items
		m.search.bySource = bySource
	}

	switch scenario {
	case "playing":
		p.SetPreview("Midnight City", "M83", "Hurry Up, We're Dreaming", "youtube", 102, 244, 72)
		q.Add(yt("Teardrop", "Massive Attack", 320, 320))
		q.Add(yt("Strobe", "deadmau5", 600, 256))
		q.Add(radio("Jazz Radio Berlin", "jazz"))
		q.Add(local("Redbone", "Childish Gambino", "Awaken, My Love!", 327))
		q.SetCursor(0)
		m.lastSong = yt("Midnight City", "M83", 244, 320)
		favs.Add(m.lastSong)
		m.thumbs[artworkURL(m.lastSong.Thumbnail)] = screenshotCover(80, 64)
		m.bigPlayer = true
		m.focus = FocusList

	case "welcome-playing":
		// Idle welcome with something already playing: the hero body and the
		// next six tracks, still without a search and without expanding.
		m.lastSong = yt("Midnight City", "M83", 244, 320)
		p.SetPreview("Midnight City", "M83", "Hurry Up, We're Dreaming", "youtube", 102, 244, 72)
		favs.Add(m.lastSong)
		m.thumbs[artworkURL(m.lastSong.Thumbnail)] = screenshotCover(80, 64)
		q.Add(m.lastSong)
		for _, s := range []models.Song{
			yt("Teardrop", "Massive Attack", 320, 320),
			yt("Strobe", "deadmau5", 600, 256),
			local("Redbone", "Childish Gambino", "Awaken, My Love!", 327),
			yt("Outro", "M83", 240, 320),
			yt("Wait", "M83", 300, 320),
			yt("Splendor", "M83", 280, 320),
			yt("Intro", "M83", 320, 320),
		} {
			q.Add(s)
		}
		q.SetCursor(0)
		m.focus = FocusSearch

	case "search":
		// 4 YouTube + 2 Radio + 5 Navidrome + 1 Library = 12 results across
		// the four sources, the example the design uses.
		groups("lofi",
			yt("lofi hip hop radio 📚 - beats to relax/study to", "Lofi Girl", 0, 0),
			yt("1 A.M Study Music - [lofi hip hop]", "Chillhop Music", 7200, 320),
			yt("lofi beats vol. 1", "kupla", 3540, 256),
			yt("sleepy.town (lofi mix)", "marshmallow", 4200, 192),
		)
		m.search.bySource[search.SourceRadio] = []models.Song{
			radio("Lofi Radio", "lofi"),
			radio("Jazz Radio Berlin", "jazz"),
		}
		m.search.bySource[search.SourceNavidrome] = []models.Song{
			{Source: models.SourceNavidrome, Title: "Blue in Green", Artist: "Miles Davis", Album: "Kind of Blue", Duration: 337},
			{Source: models.SourceNavidrome, Title: "Naima", Artist: "John Coltrane", Album: "Giant Steps", Duration: 266},
			{Source: models.SourceNavidrome, Title: "So What", Artist: "Miles Davis", Album: "Kind of Blue", Duration: 545},
			{Source: models.SourceNavidrome, Title: "Freddie Freeloader", Artist: "Miles Davis", Album: "Kind of Blue", Duration: 586},
			{Source: models.SourceNavidrome, Title: "Lonely Woman", Artist: "Ornette Coleman", Album: "The Shape of Jazz to Come", Duration: 299},
		}
		m.search.bySource[search.SourceLibrary] = []models.Song{
			local("Midnight City", "M83", "Hurry Up, We're Dreaming", 244),
		}
		// Apple's grouped results live above the other sources in Todo.
		m.appleOK = func() bool { return true }
		m.apple.groups = AppleGroups{
			Albums: []models.Song{
				{Source: models.SourceApple, Kind: "album", SourceID: "l.1", Title: "Hurry Up, We're Dreaming", Artist: "M83", TrackCount: 22},
				{Source: models.SourceApple, Kind: "album", SourceID: "l.2", Title: "Discovery", Artist: "Daft Punk", TrackCount: 14},
			},
			Artists: []models.Song{
				{Source: models.SourceApple, Kind: "artist", SourceID: "a.1", Title: "M83"},
			},
			Playlists: []models.Song{
				{Source: models.SourceApple, Kind: "playlist", SourceID: "p.1", Title: "Late night", TrackCount: 18},
			},
		}
		m.search.bySource[search.SourceApple] = []models.Song{
			{Source: models.SourceApple, Kind: "song", SourceID: "s.1", Title: "Midnight City", Artist: "M83", Album: "Hurry Up, We're Dreaming", Duration: 244},
			{Source: models.SourceApple, Kind: "song", SourceID: "s.2", Title: "Outro", Artist: "M83", Album: "Hurry Up, We're Dreaming", Duration: 240},
		}
		// Something is playing while the results stream, so the player bar's
		// progress and the theme's selection colour are both exercised.
		m.lastSong = yt("Midnight City", "M83", 244, 320)
		p.SetPreview("Midnight City", "M83", "", "youtube", 102, 244, 72)
		m.focus = FocusList
		m.tabPos = 7 // the second YouTube row: "1 A.M Study Music"
		m.search.cursor = 7

	case "artist-page":
		// A homonymous artist opened in place: the genre in the header is the
		// only disambiguation the catalogue gives us.
		m.tab = tabAll
		m.search.query = "dr donk"
		m.search.term = "dr donk"
		m.appleOK = func() bool { return true }
		m.apple.artist = &models.Song{
			Source: models.SourceApple, Kind: "artist", SourceID: "1313341475",
			Title: "Dr Donk", Artist: "Dance",
		}
		m.apple.artistPage = AppleArtistPage{
			Name:   "Dr Donk",
			Genres: []string{"Dance"},
			Art:    "https://example/{w}x{h}bb.jpg",
			Songs: []models.Song{
				{Source: models.SourceApple, Kind: "song", Title: "Zaag", Artist: "Dr Donk", Duration: 180},
				{Source: models.SourceApple, Kind: "song", Title: "Donk", Artist: "Dr Donk", Duration: 200},
			},
			Albums: []models.Song{
				{Source: models.SourceApple, Kind: "album", SourceID: "6810009785", Title: "Zaagstep", Artist: "Dr Donk", TrackCount: 18},
				{Source: models.SourceApple, Kind: "album", SourceID: "6810009786", Title: "Hardcore Tools", Artist: "Dr Donk", TrackCount: 12},
			},
		}
		m.focus = FocusList
		m.apple.artistPos = 0

	case "album-open":
		// Todo with an Apple album opened in place: the header is the only
		// trace that we left the results list, and esc goes back to it.
		m.tab = tabAll
		m.search.query = "lofi"
		m.search.term = "lofi"
		m.search.bySource = map[string][]models.Song{
			search.SourceYouTube: {yt("lofi beats vol. 1", "kupla", 3540, 256)},
		}
		m.appleOK = func() bool { return true }
		m.apple.open = &models.Song{
			Source: models.SourceApple, Kind: "album", SourceID: "l.1",
			Title: "Hurry Up, We're Dreaming", Artist: "M83", TrackCount: 3,
		}
		m.apple.tracks = []models.Song{
			{Source: models.SourceApple, Kind: "song", Title: "Intro", Artist: "M83", Duration: 320},
			{Source: models.SourceApple, Kind: "song", Title: "Midnight City", Artist: "M83", Duration: 244},
			{Source: models.SourceApple, Kind: "song", Title: "Reunion", Artist: "M83", Duration: 226},
		}
		m.focus = FocusList
		m.tabPos = 1

	case "searching":
		// Mid-fan-out: Apple still searching, YouTube answered with four and
		// Radio failed, so the counter shows one symbol per source state.
		m.sources = []search.Source{
			{Name: search.SourceApple, Enabled: true},
			{Name: search.SourceYouTube, Enabled: true},
			{Name: search.SourceRadio, Enabled: true},
		}
		m.search.query = "lofi"
		m.search.term = "lofi"
		m.search.running = true
		m.search.bySource = map[string][]models.Song{
			search.SourceYouTube: {
				yt("lofi hip hop radio 📚 - beats to relax/study to", "Lofi Girl", 0, 0),
				yt("1 A.M Study Music - [lofi hip hop]", "Chillhop Music", 7200, 320),
				yt("lofi beats vol. 1", "kupla", 3540, 256),
				yt("sleepy.town (lofi mix)", "marshmallow", 4200, 192),
			},
		}
		m.search.pending = map[string]bool{search.SourceApple: true}
		m.search.failures = map[string]error{search.SourceRadio: errOffline}
		m.spinnerFrame = 3

	case "error":
		groups("jazz")
		m.search.failures[search.SourceRadio] = errOffline
		m.search.bySource[search.SourceRadio] = nil
		m.search.pending = map[string]bool{}
		m.notice = retryNotice("Radio unavailable", errOffline)

	case "queue":
		p.SetPreview("Teardrop", "Massive Attack", "", "youtube", 88, 320, 70)
		q.Add(yt("Teardrop", "Massive Attack", 320, 320))
		q.Add(yt("Angel", "Massive Attack", 280, 320))
		q.Add(yt("Strobe", "deadmau5", 600, 256))
		q.Add(local("Redbone", "Childish Gambino", "Awaken, My Love!", 327))
		q.Add(radio("Jazz Radio Berlin", "jazz"))
		for i := 0; i < 20; i++ {
			q.Add(yt("Queue track "+itoa(i+1), "Various", 180+i, 320))
		}
		q.SetCursor(0)
		m.tab = tabQueue
		m.focus = FocusList

	case "queue-100":
		// A full queue with the expanded player: the two zones that used to
		// collide (list and 11-row player) must stay on their own rows at both
		// 100x40 and 100x28.
		p.SetPreview("Teardrop", "Massive Attack", "", "youtube", 88, 320, 70)
		for i := 0; i < 100; i++ {
			q.Add(yt("Queue track "+itoa(i+1), "Various", 180+i, 320))
		}
		q.SetCursor(50)
		m.tab = tabQueue
		m.focus = FocusList
		m.bigPlayer = true

	case "confirm":
		// A destructive action waiting for its second keypress. The confirm
		// state itself lands with fase 6; today the intended footer copy is
		// rendered through a warning notice over a populated queue.
		p.SetPreview("Teardrop", "Massive Attack", "", "youtube", 88, 320, 70)
		q.Add(yt("Teardrop", "Massive Attack", 320, 320))
		q.Add(yt("Angel", "Massive Attack", 280, 320))
		q.Add(yt("Strobe", "deadmau5", 600, 256))
		q.Add(local("Redbone", "Childish Gambino", "Awaken, My Love!", 327))
		q.Add(radio("Jazz Radio Berlin", "jazz"))
		q.SetCursor(0)
		m.tab = tabQueue
		m.focus = FocusList
		m.confirm = confirmState{
			kind: confirmClearQueue,
			key:  m.keys.DeleteChord.key,
			text: "vaciar la cola (5 temas)",
			at:   time.Now(),
		}

	case "noresults":
		m.search.query = "zzz"
		m.search.term = "zzz"
		m.search.bySource = map[string][]models.Song{}
		m.search.pending = map[string]bool{}
		m.search.failures = map[string]error{search.SourceRadio: errOffline}
		m.focus = FocusList
		m.notice = retryNotice("Radio unavailable", errOffline)

	case "favorites":
		favs.Add(yt("Midnight City", "M83", 244, 320))
		favs.Add(yt("Teardrop", "Massive Attack", 320, 320))
		favs.Add(local("Redbone", "Childish Gambino", "Awaken, My Love!", 327))
		favs.Add(radio("Jazz Radio Berlin", "jazz"))
		m.tab = tabFavorites
		m.focus = FocusList

	case "history":
		hist.Push(yt("Midnight City", "M83", 244, 320))
		hist.Push(yt("Strobe", "deadmau5", 600, 256))
		hist.Push(local("Redbone", "Childish Gambino", "Awaken, My Love!", 327))
		hist.Push(radio("Lofi Radio", "lofi"))
		m.tab = tabHistory
		m.tabPos = 1
		m.focus = FocusList

	case "library":
		m.lib.open = true
		m.lib.level = libSections
		m.lib.sections = []library.Group{
			{Name: "Artists", Count: 28},
			{Name: "Albums", Count: 31},
			{Name: "Folders", Count: 12},
			{Name: "Recently added", Count: 50},
			{Name: "Random", Count: 50},
		}
		m.lib.status = "412 tracks · scanned 3/3 folders"
		m.lib.cursor = 1
		m.lib.section = 1
		m.panel = PanelLibrary

	case "playlists":
		playls.Upsert(store.Playlist{ID: "taste-hardcore", Name: "❤ hardcore", Kind: store.PlaylistTaste, Query: "hardcore", AutoRefresh: true, Tracks: []models.Song{yt("Fuck the System", "Angerfist", 300, 320), yt("Uptempo Anthem", "Miss K8", 280, 320)}})
		playls.Upsert(store.Playlist{ID: "weekly-new", Name: "✨ Novedades semanales", Kind: store.PlaylistWeekly, Query: "hardcore uptempo new music", AutoRefresh: true, Tracks: []models.Song{yt("New Kick Order", "Rebelion", 240, 320)}})
		m.panel = PanelPlaylists

	case "eq":
		// The 10-band panel on the rock preset, cursor on the 64 Hz band.
		m.eq = eq.Normalize("rock", nil, 0)
		m.eqDraft = m.eq
		m.eqCursor = 2
		m.panel = PanelEQ
		m.bigPlayer = false
		m.focus = FocusList

	case "fuentes":
		// The one configuration door: one source ready (Navidrome), one not
		// configured (local), and the password masked.
		m.srcCfg = SourceSettings{
			NavidromeURL:  "https://music.example",
			NavidromeUser: "javi",
			NavidromePass: "secret",
		}
		m.panel = PanelSources
		m.panelCursor = 2
		m.bigPlayer = false
		m.focus = FocusList

	case "covers":
		// Three-column cover grid for the catalogue shelves. The images are
		// seeded because screenshots cannot fetch; the layout is the same one
		// real Apple artwork lands in.
		m.sources = append(m.sources, search.Source{Name: search.SourceApple, Enabled: true})
		m.search.restrict = "apple"
		m.tab = tabAlbums
		m.grid = true
		m.apple.loading = false
		albums := make([]models.Song, 0, 6)
		for i := 1; i <= 6; i++ {
			albums = append(albums, models.Song{
				Source: models.SourceApple, Kind: "album",
				SourceID:   fmt.Sprintf("l.%d", i),
				Title:      fmt.Sprintf("Album %d", i),
				Artist:     "M83",
				TrackCount: 8 + i,
				Thumbnail:  fmt.Sprintf("https://is1-ssl.mzstatic.com/image/thumb/cover%d/{w}x{h}bb.jpg", i),
			})
		}
		m.apple.groups = AppleGroups{Albums: albums}
		for _, a := range albums {
			m.thumbs[artworkURL(a.Thumbnail)] = screenshotCover(64, 48)
		}
		m.focus = FocusList

	case "apple-art":
		// A real Apple template URL expanded to 320 and rendered in braille by
		// the big player. The image is seeded because screenshots cannot fetch
		// the network (and the Apple session is the primary's).
		tmpl := "https://is1-ssl.mzstatic.com/image/thumb/Music115/v4/1a/2b/3c/1a2b3c4d-5e6f-7890-abcd-ef1234567890/{w}x{h}bb.jpg"
		m.lastSong = models.Song{
			ID: "apple:1", Source: models.SourceApple, SourceID: "1440833098",
			Kind: "song", Title: "Get Lucky", Artist: "Daft Punk",
			Album: "Random Access Memories", Duration: 369, Bitrate: 256,
			Thumbnail: tmpl,
		}
		p.SetPreview("Get Lucky", "Daft Punk", "Random Access Memories", "apple", 120, 369, 60)
		m.thumbs[artworkURL(tmpl)] = screenshotCover(88, 56)
		m.bigPlayer = true
		m.focus = FocusList

	case "jump-album":
		// The state after pressing D on a track with an album: tab 3 with the
		// filter set to the album name.
		m.lastSong = yt("Midnight City", "M83", 244, 320)
		p.SetPreview("Midnight City", "M83", "Hurry Up, We're Dreaming", "youtube", 102, 244, 72)
		m.sources = append(m.sources, search.Source{Name: search.SourceApple, Enabled: true})
		m.search.restrict = "apple"
		m.search.query = "Hurry Up, We're Dreaming"
		m.search.term = m.search.query
		m.tab = tabAlbums
		m.apple.loading = false
		m.apple.groups = AppleGroups{Albums: []models.Song{
			{Source: models.SourceApple, Kind: "album", SourceID: "1440833098",
				Title: "Hurry Up, We're Dreaming", Artist: "M83", TrackCount: 22},
		}}
		m.focus = FocusList

	case "jump-artist":
		// The same after pressing R: tab 4 with the filter set to the artist.
		m.lastSong = yt("Midnight City", "M83", 244, 320)
		p.SetPreview("Midnight City", "M83", "Hurry Up, We're Dreaming", "youtube", 102, 244, 72)
		m.sources = append(m.sources, search.Source{Name: search.SourceApple, Enabled: true})
		m.search.restrict = "apple"
		m.search.query = "M83"
		m.search.term = m.search.query
		m.tab = tabArtists
		m.apple.loading = false
		m.apple.groups = AppleGroups{Artists: []models.Song{
			{Source: models.SourceApple, Kind: "artist", SourceID: "46472219", Title: "M83"},
		}}
		m.focus = FocusList

	case "apple-playlists":
		// Tab 5 with the account's own playlists: no term means "what I own",
		// not a catalogue search. TrackCount is what the engine reports.
		m.sources = append(m.sources, search.Source{Name: search.SourceApple, Enabled: true})
		m.search.restrict = "apple"
		m.tab = tabPlaylists
		m.apple.loading = false
		m.apple.groups = AppleGroups{
			Playlists: []models.Song{
				{Source: models.SourceApple, Kind: "playlist", SourceID: "p.1", Title: "Cena con amigos", TrackCount: 42},
				{Source: models.SourceApple, Kind: "playlist", SourceID: "p.2", Title: "Running 2026", TrackCount: 18},
				{Source: models.SourceApple, Kind: "playlist", SourceID: "p.3", Title: "Daft Punk essentials", TrackCount: 25},
			},
		}
		m.focus = FocusList

	case "bigplayer":
		p.SetPreview("Instant Crush", "Daft Punk & Julian Casablancas", "Random Access Memories", "apple", 137, 337, 60)
		m.lastSong = models.Song{
			ID: "apple:617154362", Source: models.SourceApple, SourceID: "617154362",
			Kind: "song", Title: "Instant Crush", Artist: "Daft Punk & Julian Casablancas",
			Album: "Random Access Memories", Duration: 337, Bitrate: 256,
			Thumbnail: "https://is1-ssl.mzstatic.com/image/thumb/x/{w}x{h}bb.jpg",
		}
		// A real cached cover, so the screenshot exercises the braille path
		// instead of the placeholder.
		m.thumbs[artworkURL(m.lastSong.Thumbnail)] = screenshotCover(88, 56)
		for _, s := range []models.Song{
			{Source: models.SourceApple, Title: "Get Lucky", Artist: "Daft Punk", Duration: 369},
			{Source: models.SourceApple, Title: "One More Time", Artist: "Daft Punk", Duration: 320},
			{Source: models.SourceApple, Title: "Around the World", Artist: "Daft Punk", Duration: 429},
			{Source: models.SourceApple, Title: "Starboy", Artist: "The Weeknd", Duration: 230},
			{Source: models.SourceApple, Title: "Digital Love", Artist: "Daft Punk", Duration: 301},
			{Source: models.SourceApple, Title: "Harder, Better, Faster, Stronger", Artist: "Daft Punk", Duration: 224},
			{Source: models.SourceApple, Title: "Giorgio by Moroder", Artist: "Daft Punk", Duration: 544},
		} {
			q.Add(s)
		}
		q.SetCursor(0)
		favs.Add(m.lastSong)
		m.focus = FocusList
		// openPlayer is the real gate: at 100x28 it expands, at 64x16 it refuses
		// with the "needs 72×20" notice and the bar stays short.
		_ = m.openPlayer()
		// A still-life spectrum: five bars up, a dip, then the top end.
		for i := range m.bars {
			v := float32(0.15)
			switch {
			case i < 8:
				v = 0.85
			case i < 20:
				v = 0.45
			case i < 34:
				v = 0.65
			case i < 50:
				v = 0.3
			case i < 70:
				v = 0.5
			}
			m.bars[i] = v
		}

	case "bigplayer-collapsed":
		// The same state as bigplayer, folded back: the spectrum rows and the
		// last frame must be gone, leaving the fixed three-row bar.
		p.SetPreview("Instant Crush", "Daft Punk", "Random Access Memories", "apple", 137, 337, 60)
		m.lastSong = models.Song{
			ID: "apple:617154362", Source: models.SourceApple, SourceID: "617154362",
			Kind: "song", Title: "Instant Crush", Artist: "Daft Punk",
			Album: "Random Access Memories", Duration: 337, Bitrate: 256,
			Thumbnail: "https://is1-ssl.mzstatic.com/image/thumb/x/{w}x{h}bb.jpg",
		}
		for _, s := range []models.Song{
			{Source: models.SourceApple, Title: "Get Lucky", Artist: "Daft Punk", Duration: 369},
			{Source: models.SourceApple, Title: "One More Time", Artist: "Daft Punk", Duration: 320},
			{Source: models.SourceApple, Title: "Around the World", Artist: "Daft Punk", Duration: 429},
		} {
			q.Add(s)
		}
		q.SetCursor(0)
		m.focus = FocusList
		_ = m.openPlayer()
		for i := range m.bars {
			m.bars[i] = 0.9
		}
		m.closePlayer()

	case "apple":
		m.sources = append(m.sources, search.Source{Name: search.SourceApple, Enabled: true})
		m.search.restrict = "apple"
		m.tab = tabSongs
		m.apple.groups = AppleGroups{
			Songs: []models.Song{
				{Source: models.SourceApple, Kind: "song", Title: "Instant Crush", Artist: "Daft Punk", Album: "Random Access Memories", Duration: 337},
				{Source: models.SourceApple, Kind: "song", Title: "Get Lucky", Artist: "Daft Punk", Album: "Random Access Memories", Duration: 369},
				{Source: models.SourceApple, Kind: "song", Title: "One More Time", Artist: "Daft Punk", Album: "Discovery", Duration: 320},
			},
			Liked: []models.Song{
				{Source: models.SourceApple, Kind: "song", Title: "Around the World", Artist: "Daft Punk", Album: "Homework", Duration: 429},
			},
		}
		m.apple.loading = false
		m.focus = FocusList

	case "details":
		m.details = yt("lofi hip hop radio 📚 - beats to relax/study to", "Lofi Girl", 0, 0)
		m.details.Bitrate = 128
		m.details.Format = "webm"
		m.panel = PanelDetails

	case "help":
		m.openHelpMenu()

	case "video":
		m.videoMode = true
		m.lastSong = yt("lofi hip hop radio 📚", "Lofi Girl", 0, 0)
		p.SetVideoPreview("lofi hip hop radio 📚")
		m.notice = warnNotice("video mode on", "YouTube plays in an mpv window", "")

	case "compact":
		groups("lofi",
			yt("lofi hip hop radio 📚 - beats to relax/study to", "Lofi Girl", 0, 0),
			yt("1 A.M Study Music - [lofi hip hop]", "Chillhop Music", 7200, 320),
		)
		p.SetPreview("Midnight City", "M83", "", "youtube", 62, 244, 55)
		m.lastSong = yt("Midnight City", "M83", 244, 0)
		q.Add(m.lastSong)
		q.Add(yt("Teardrop", "Massive Attack", 320, 0))

	case "narrow":
		groups("dj")
		m.search.bySource[search.SourceYouTube] = []models.Song{
			yt("a very long youtube title that will not fit at all", "Some Channel", 3600, 320),
		}
		m.focus = FocusList
		p.SetPreview("Midnight City", "M83", "", "youtube", 62, 244, 55)
		m.lastSong = yt("Midnight City", "M83", 244, 0)

	default: // welcome
		m.search.query = ""
		// The expanded player is the default in the real app; the screenshot
		// shows the same startup state.
		m.bigPlayer = true
		// Real listening state for the "seguir escuchando" block; the panels
		// and the source states are read from the model as they are.
		hist.Push(yt("Midnight City", "M83", 244, 320))
		hist.Push(local("Redbone", "Childish Gambino", "Awaken, My Love!", 327))
		hist.Push(radio("Jazz Radio Berlin", "jazz"))
		hist.Push(yt("Strobe", "deadmau5", 600, 256))
	}

	m.clampCursors()
	return m
}

// errOffline is the error used by the "source unavailable" screenshot.
var errOffline = errors.New("all mirrors unreachable (dial tcp: timeout)")

// screenshotCover paints a deterministic concentric pattern for the big-player
// screenshot. It only exists to exercise the existing truecolor braille
// renderer; the colours come from the fake cover, not from the theme.
func screenshotCover(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	cx, cy := float64(w)/2, float64(h)/2
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := float64(x)-cx, float64(y)-cy
			band := 0.5 + 0.5*math.Cos(math.Hypot(dx, dy)/3)
			img.Set(x, y, color.RGBA{
				R: uint8(30 + 200*band),
				G: uint8(20 + 110*band),
				B: uint8(90 + 140*(1-band)),
				A: 0xFF,
			})
		}
	}
	return img
}
