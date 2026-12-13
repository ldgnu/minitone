package app

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ldgnu/minitone/internal/config"
	"github.com/ldgnu/minitone/internal/ctl"
	"github.com/ldgnu/minitone/internal/discover"
	"github.com/ldgnu/minitone/internal/eq"
	"github.com/ldgnu/minitone/internal/logfile"
	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/mpris"
	"github.com/ldgnu/minitone/internal/player"
	"github.com/ldgnu/minitone/internal/queue"
	"github.com/ldgnu/minitone/internal/search"
	"github.com/ldgnu/minitone/internal/source/library"
	navSrc "github.com/ldgnu/minitone/internal/source/navidrome"
	"github.com/ldgnu/minitone/internal/source/radio"
	"github.com/ldgnu/minitone/internal/source/youtube"
	"github.com/ldgnu/minitone/internal/spectrum"
	"github.com/ldgnu/minitone/internal/store"
	"github.com/ldgnu/minitone/internal/subsonic"
	"github.com/ldgnu/minitone/internal/ui"
)

// Version is set at link time via -ldflags "-X ...Version=x.y.z"
var Version = "0.4.0"

type App struct {
	cfg    *config.Config
	player *player.Player
	// router is what the UI drives: mpv for local/YouTube/radio, MusicKit for
	// Apple. player stays here because only the owner closes mpv.
	router player.Controller
	// spectrumStop cancels the audio capture. The stream is opened lazily by the
	// expanded player (SpectrumStart) and released when it collapses, so an
	// idle TUI never holds a PulseAudio client.
	spectrumStop func()
	apple        *appleSource
	queue        *queue.Queue
	sm           *search.Manager
	model        ui.Model
	mpris        *mpris.Service
	closed       bool

	// ctlServer is the Unix-socket control endpoint, so a shell or an
	// assistant can drive this instance. ctlDone is closed on shutdown so a
	// request waiting for the UI loop is answered instead of hanging.
	ctlServer *ctl.Server
	ctlDone   chan struct{}
	ctlOnce   sync.Once
	// ctlMu guards ctlServer/ctlStopped: the socket is bound from its own
	// goroutine while Run may already be shutting down.
	ctlMu      sync.Mutex
	ctlStopped bool
}

// New wires every collaborator together.
//
// It never aborts because a dependency is missing: a missing mpv, a missing
// yt-dlp or an unreachable Navidrome are reported *inside* the UI, where the
// user can read what to do about it.
func New() *App {
	cfg := config.Load()

	q := queue.New()
	sm := search.NewManager()
	sm.SetDebounce(cfg.Debounce())
	if cfg.DefaultSource != "" && cfg.DefaultSource != "all" {
		sm.RestrictTo([]string{cfg.DefaultSource})
	}

	yt := youtube.New()
	favs := store.DefaultFavorites()
	hist := store.DefaultHistory()
	playls := store.DefaultPlaylists()

	// Seed playlists from taste (Apple Music reference) on first run.
	// Lo más fácil: sin login, sin API — solo queries YouTube.
	if playls.Len() == 0 {
		for _, seed := range discover.DefaultSeeds(cfg.TasteGenres, cfg.TasteArtists) {
			playls.Upsert(seed)
		}
	}

	p := player.New()
	p.SetVolume(cfg.Volume)

	// mpv is optional at start-up: the UI explains itself if it is absent.
	if err := p.Start(); err != nil && err != player.ErrNotInstalled {
		logfile.Default().Printf("minitone: player: %v", err)
	}

	// Apple Music is connected lazily: constructing this costs nothing, and the
	// hidden Chromium only starts when an Apple result is actually searched or
	// played. See internal/app/apple.go.
	var ap *appleSource
	if cfg.AppleMusic {
		ap = newAppleSource(cfg.AppleProfile)
	}
	router := player.NewRouter(p, ap)

	// The spectrum listens to the sink monitor rather than being told what is
	// playing, so it works for mpv and MusicKit alike. No audio server simply
	// means no bars. The capture is lazily opened by the expanded player and
	// closed when it collapses: a TUI that is not drawing bars has no business
	// recording the sound card.
	var specMu sync.Mutex
	var specCancel context.CancelFunc
	startSpectrum := func() (<-chan [spectrum.BANDS]float32, error) {
		specMu.Lock()
		defer specMu.Unlock()
		if specCancel != nil {
			return nil, fmt.Errorf("spectrum already running")
		}
		ctx, cancel := context.WithCancel(context.Background())
		ch, err := spectrum.Start(ctx)
		if err != nil {
			cancel()
			return nil, err
		}
		specCancel = cancel
		return ch, nil
	}
	stopSpectrum := func() {
		specMu.Lock()
		defer specMu.Unlock()
		if specCancel != nil {
			specCancel()
			specCancel = nil
		}
	}
	// MPRIS: expose minitone on D-Bus so launchers/playerctl can see and
	// control it. Next/Previous are routed to the UI queue through channels
	// (the same path the n/p keys use), so nothing here changes how minitone
	// already plays. Failing to register (e.g. headless) is non-fatal.
	var mprisNextCh, mprisPrevCh chan struct{}
	var mprisSvc *mpris.Service
	if player.Available() {
		// Second Start is idempotent: it only guarantees mpv is up before we
		// advertise a player MPRIS clients can drive.
		if err := p.Start(); err == nil {
			nc := make(chan struct{}, 4)
			pc := make(chan struct{}, 4)
			svc := mpris.New(p, nc, pc)
			if err := svc.Start(); err != nil {
				logfile.Default().Printf("minitone: mpris disabled: %v", err)
			} else {
				mprisSvc = svc
				mprisNextCh, mprisPrevCh = nc, pc
			}
		}
	}

	var nd *navSrc.Client
	if cfg.HasNavidrome() {
		sc := subsonic.NewClient(cfg.NavidromeURL, cfg.NavidromeUser, cfg.NavidromePass)
		pingCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		err := sc.PingContext(pingCtx)
		cancel()
		if err != nil {
			logfile.Default().Printf("minitone: navidrome ping failed: %v", err)
		} else {
			nd = navSrc.New(sc)
		}
	}

	ls := library.NewWithDirs(cfg.LibraryPaths)

	sm.AddSearcher(search.NewSearcher(search.SourceYouTube, func(ctx context.Context, query string, limit int) ([]models.Song, error) {
		return yt.SearchContext(ctx, query, limit)
	}))
	sm.AddSearcher(search.NewSearcher(search.SourceRadio, func(ctx context.Context, query string, limit int) ([]models.Song, error) {
		return radio.SearchContext(ctx, query, limit)
	}))
	if nd != nil {
		sm.AddSearcher(search.NewSearcher(search.SourceNavidrome, func(ctx context.Context, query string, limit int) ([]models.Song, error) {
			return nd.SearchContext(ctx, query, limit)
		}))
	}
	if ap != nil {
		sm.AddSearcher(search.NewSearcher(search.SourceApple, func(ctx context.Context, query string, limit int) ([]models.Song, error) {
			return ap.SearchContext(ctx, query, limit)
		}))
	}
	sm.AddSearcher(search.NewSearcher(search.SourceLibrary, func(ctx context.Context, query string, limit int) ([]models.Song, error) {
		return ls.SearchContext(ctx, query, limit)
	}))
	sm.AddSearcher(search.NewSearcher(search.SourceFavorites, func(ctx context.Context, query string, limit int) ([]models.Song, error) {
		return favs.Search(query, limit), nil
	}))

	keys := ui.NewKeyMap()
	keys.Apply(cfg.KeyBindings)

	// The ctrl+g panel edits this subset. PatchFile preserves every other key
	// in the file; the in-memory config and the live clients follow.
	saveSources := func(set ui.SourceSettings) (string, error) {
		oldURL, oldUser, oldPass := cfg.NavidromeURL, cfg.NavidromeUser, cfg.NavidromePass
		oldDirs := append([]string{}, cfg.LibraryPaths...)
		if err := config.PatchFile(map[string]any{
			"navidrome_url":  set.NavidromeURL,
			"navidrome_user": set.NavidromeUser,
			"navidrome_pass": set.NavidromePass,
			"library_paths":  set.LibraryPaths,
		}); err != nil {
			return "", err
		}
		cfg.NavidromeURL, cfg.NavidromeUser, cfg.NavidromePass = set.NavidromeURL, set.NavidromeUser, set.NavidromePass
		cfg.LibraryPaths = append([]string{}, set.LibraryPaths...)
		for _, d := range set.LibraryPaths {
			ls.AddDir(d)
		}

		msgs := []string{"config guardada"}
		if lostDirs(oldDirs, set.LibraryPaths) {
			msgs = append(msgs, "local: reiniciá para quitar carpetas")
		}
		navChanged := oldURL != set.NavidromeURL || oldUser != set.NavidromeUser || oldPass != set.NavidromePass
		switch {
		case nd != nil && navChanged:
			msgs = append(msgs, "navidrome: reiniciá para aplicar")
		case nd == nil && cfg.HasNavidrome():
			sc := subsonic.NewClient(cfg.NavidromeURL, cfg.NavidromeUser, cfg.NavidromePass)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			err := sc.PingContext(ctx)
			cancel()
			if err != nil {
				msgs = append(msgs, "navidrome: no responde")
			} else {
				nd = navSrc.New(sc)
				sm.AddSearcher(search.NewSearcher(search.SourceNavidrome,
					func(ctx context.Context, query string, limit int) ([]models.Song, error) {
						return nd.SearchContext(ctx, query, limit)
					}))
				msgs = append(msgs, "navidrome listo")
			}
		case set.NavidromeURL != "" && !cfg.HasNavidrome():
			msgs = append(msgs, "navidrome: faltan usuario/contraseña")
		}
		return strings.Join(msgs, " · "), nil
	}

	var session *store.SessionStore
	if cfg.RestoreSession {
		session = store.DefaultSessionStore()
	}

	m := ui.New(ui.Deps{
		Player:        router,
		Queue:         q,
		Search:        sm,
		YouTube:       yt,
		Nav:           nd,
		Library:       ls,
		Favs:          favs,
		History:       hist,
		Playlists:     playls,
		Session:       session,
		Theme:         cfg.Theme,
		Debounce:      cfg.Debounce(),
		Restore:       cfg.RestoreSession,
		Keys:          &keys,
		DefaultSource: cfg.DefaultSource,
		BigPlayer:     cfg.BigPlayer,
		Sources: ui.SourceSettings{
			NavidromeURL:  cfg.NavidromeURL,
			NavidromeUser: cfg.NavidromeUser,
			NavidromePass: cfg.NavidromePass,
			LibraryPaths:  append([]string{}, cfg.LibraryPaths...),
		},
		SaveSources: saveSources,
		EQ:          eq.Normalize(cfg.EQPreset, cfg.EQBands, cfg.EQPreamp),
		SaveEQ: func(s eq.Settings) error {
			if err := config.PatchFile(map[string]any{
				"eq_preset": s.Preset,
				"eq_bands":  s.Floats(),
				"eq_preamp": float64(s.Preamp),
			}); err != nil {
				return err
			}
			cfg.EQPreset = s.Preset
			cfg.EQBands = s.Floats()
			cfg.EQPreamp = float64(s.Preamp)
			return nil
		},

		SpectrumStart: startSpectrum,
		SpectrumStop:  stopSpectrum,

		AppleConnected: func() bool { return ap != nil && ap.Connected() },
		AppleConnect: func(status func(string)) error {
			if ap == nil {
				return nil
			}
			return ap.Connect(status)
		},
		AppleGroups: func(ctx context.Context, term string) (ui.AppleGroups, error) {
			if ap == nil {
				return ui.AppleGroups{}, nil
			}
			g, err := ap.GroupsContext(ctx, term)
			return ui.AppleGroups{
				Songs:     g.Songs,
				Albums:    g.Albums,
				Playlists: g.Playlists,
				Artists:   g.Artists,
				Liked:     g.Liked,
				New:       g.New,
			}, err
		},
		AppleTracks: func(ctx context.Context, kind, id string) ([]models.Song, error) {
			if ap == nil {
				return nil, nil
			}
			return ap.Collection(ctx, kind, id)
		},
		// The artist page is the third level: enter on an Apple artist opens
		// its page instead of a name search. The UI already bounds the call
		// with appleFetchTimeout, so this passes the context through like the
		// shelves and the collections do.
		AppleArtist: func(ctx context.Context, id string) (ui.AppleArtistPage, error) {
			if ap == nil {
				return ui.AppleArtistPage{}, nil
			}
			page, err := ap.ArtistPage(ctx, id)
			return ui.AppleArtistPage{
				Name:   page.Name,
				Genres: page.Genres,
				Art:    page.Art,
				Albums: page.Albums,
				Songs:  page.Songs,
			}, err
		},

		Autoplay: cfg.Autoplay,
		AutoplayTracks: func(ctx context.Context, source models.SourceType, artist string, limit int) ([]models.Song, error) {
			switch source {
			case models.SourceApple:
				if ap == nil {
					return nil, nil
				}
				return ap.Autoplay(ctx, artist, limit)
			case models.SourceYouTube:
				return yt.SearchContext(ctx, artist, limit)
			case models.SourceRadio:
				return radio.SearchContext(ctx, artist, limit)
			case models.SourceNavidrome:
				if nd == nil {
					return nil, nil
				}
				return nd.SearchContext(ctx, artist, limit)
			case models.SourceLocal:
				return ls.SearchContext(ctx, artist, limit)
			}
			return nil, nil
		},

		// playerctl/MPRIS Next & Previous feed the same queue advance as n/p.
		MprisNextCh: mprisNextCh,
		MprisPrevCh: mprisPrevCh,
	})

	// Weekly refresh runs in the background so startup never blocks:
	// stale auto playlists refill as YouTube answers.
	go refreshStalePlaylists(playls, yt, time.Duration(cfg.WeeklyRefreshDays)*24*time.Hour)

	return &App{
		cfg:          cfg,
		player:       p,
		router:       router,
		apple:        ap,
		spectrumStop: stopSpectrum,
		queue:        q,
		sm:           sm,
		model:        m,
		mpris:        mprisSvc,
		ctlDone:      make(chan struct{}),
	}
}

// lostDirs reports whether any old library root disappeared from the new list.
// The scanner can add roots but not forget them, so removing one needs a restart.
func lostDirs(oldDirs, newDirs []string) bool {
	current := make(map[string]bool, len(newDirs))
	for _, d := range newDirs {
		current[d] = true
	}
	for _, d := range oldDirs {
		if !current[d] {
			return true
		}
	}
	return false
}

// refreshStalePlaylists refills auto playlists older than maxAge.
func refreshStalePlaylists(playls *store.Playlists, yt *youtube.Client, maxAge time.Duration) {
	if playls == nil || yt == nil || !yt.Available() {
		return
	}
	if maxAge <= 0 {
		maxAge = 7 * 24 * time.Hour
	}
	for _, id := range playls.StaleIDs(maxAge) {
		pl := playls.Get(id)
		if pl == nil || pl.Query == "" {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		tracks, err := discover.Refresh(ctx, *pl, yt.SearchContext, 8)
		cancel()
		if err != nil || len(tracks) == 0 {
			continue
		}
		playls.SetTracks(id, tracks)
	}
}

// Run starts the TUI and guarantees every resource is released.
func (a *App) Run() error {
	program := tea.NewProgram(ui.NewCtlProgram(a.model), tea.WithAltScreen())
	// The control socket comes up with the UI and goes away with it: the two
	// are one process, so advertising a socket without a loop to answer it (or
	// the other way around) would only confuse callers.
	go a.serveControl(program)
	_, err := program.Run()

	a.closeControl()
	a.shutdown()
	return err
}

// shutdown stops background work, saves the session and closes mpv once.
//
// Ordered on purpose: cancel the searches first so no late result can restart
// playback, then persist the session, then tear mpv down.
func (a *App) shutdown() {
	if a.closed {
		return
	}
	a.closed = true

	if a.sm != nil {
		a.sm.Cancel()
	}
	a.closeControl()
	a.model.SaveSessionNow()
	if a.player != nil {
		a.player.Close()
	}
	if a.spectrumStop != nil {
		a.spectrumStop()
	}
	if a.apple != nil {
		a.apple.Close()
	}
}
