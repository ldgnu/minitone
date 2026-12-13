package ui

import (
	"context"
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ldgnu/minitone/internal/eq"
	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/player"
	"github.com/ldgnu/minitone/internal/queue"
	"github.com/ldgnu/minitone/internal/search"
	"github.com/ldgnu/minitone/internal/source/library"
	"github.com/ldgnu/minitone/internal/store"
)

// sessionSaveInterval is how often the session is written while playing.
const sessionSaveInterval = 30 * time.Second

// playToken identifies one "play this song" request.
//
// Resolving a YouTube stream can take seconds. Without a token, a resolve that
// started before a newer search/selection would still start playing the *old*
// song when it finally completed.
type playToken uint64

type playOKMsg struct {
	song  models.Song
	token playToken
}

type playErrMsg struct {
	err   error
	token playToken
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.clampCursors()
		if !m.playerSized {
			m.playerSized = true
			// The startup default is decided once, against the real size. If it
			// does not fit, the three-row bar stays and no notice is shown:
			// nothing was requested.
			if m.bigPlayer {
				if m.canExpand() {
					return m, m.openPlayer()
				}
				m.bigPlayer = false
			}
		}
		return m, nil

	case tea.KeyMsg:
		// Global track change, even while the caret is in the filter: ctrl is
		// unambiguous, so it does not compete with typing.
		switch msg.String() {
		case m.keys.NextChord.key:
			return m, m.playNext()
		case m.keys.PrevChord.key:
			return m, m.playPrev()
		}
		return m.handleKey(msg)

	case searchEventMsg:
		cmd := m.applySearchEvent(msg.ev)
		return m, tea.Batch(cmd, m.waitSearchEvents())

	case songEndedMsg:
		cmd := m.autoAdvance()
		return m, tea.Batch(cmd, m.waitEnded())

	// MPRIS / playerctl Next & Previous: same queue advance as the n/p keys,
	// re-arming the wait so the next request is honoured too.
	case mprisNextMsg:
		cmd := m.playNext()
		return m, tea.Batch(cmd, m.waitMprisNext())
	case mprisPrevMsg:
		cmd := m.playPrev()
		return m, tea.Batch(cmd, m.waitMprisPrev())

	case tickMsg:
		return m.onTick()

	case thumbMsg:
		if msg.err == nil && msg.img != nil {
			if m.thumbs == nil {
				m.thumbs = map[string]image.Image{}
			}
			m.thumbs[msg.url] = msg.img
		}
		return m, nil

	case appleConnectMsg:
		return m.applyAppleConnect(msg)
	case spectrumTickMsg:
		m.drainSpectrum()
		return m, m.spectrumTick()
	case spectrumStartedMsg:
		if msg.ch == nil {
			return m, nil
		}
		if !m.bigPlayer {
			// The bar was folded while the capture was still opening: hand the
			// stream back instead of leaving a PulseAudio client running.
			if m.stopSpectrum != nil {
				m.stopSpectrum()
			}
			return m, nil
		}
		m.spec = msg.ch
		m.specOwned = true
		return m, m.spectrumTick()
	case autoplayMsg:
		return m.applyAutoplay(msg)
	case appleGroupsMsg:
		return m.applyAppleGroups(msg)
	case appleArtistMsg:
		return m.applyAppleArtist(msg)
	case appleArtistSearchMsg:
		return m.applyAppleArtistSearch(msg)
	case appleTracksMsg:
		return m.applyAppleTracks(msg)
	case playOKMsg:
		return m.onPlayOK(msg)

	case playErrMsg:
		if msg.token != m.playToken {
			return m, nil // superseded by a newer selection
		}
		m.err = msg.err
		m.notice = errorNotice("cannot play "+m.lastSong.DisplayTitle(), errText(msg.err), "esc cerrar")
		return m, nil

	case playerErrMsg:
		if msg.err != nil {
			m.err = msg.err
			m.notice = errorNotice("playback error", errText(msg.err), "n siguiente · esc cerrar")
		}
		return m, nil

	case scanMsg:
		m.onScan(msg.status)
		return m, m.waitScan()

	case sessionSaveMsg:
		m.saveSession()
		return m, nil

	case playlistRefreshMsg:
		m.onPlaylistRefresh(msg)
		return m, nil

	case error:
		m.err = msg
		m.notice = errorNotice("unexpected error", errText(msg), "esc cerrar")
		return m, nil
	}
	return m, nil
}

// ── ticks ───────────────────────────────────────────────────────────────────

func (m Model) onTick() (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{tickCmd()}
	m.spinnerFrame++

	if m.notice.expired(time.Now()) {
		m.notice = notice{}
	}
	if m.confirm.kind != confirmNone && !m.confirm.active(time.Now()) {
		m.confirm = confirmState{}
	}
	// The Apple browser is the player, not a remote catalogue: if its process
	// disappears while connected, say so instead of going silent. The source
	// flips appleOK to false as soon as the CDP connection is lost.
	if m.appleOK != nil {
		ok := m.appleOK()
		if m.appleWasOK && !ok {
			m.notice = appleRetryNotice("el player de Apple se cerró", nil)
		}
		m.appleWasOK = ok
	}
	if m.restoreSessionOn && m.player != nil {
		if time.Since(m.lastSessionAt) > sessionSaveInterval {
			m.lastSessionAt = time.Now()
			cmds = append(cmds, func() tea.Msg { return sessionSaveMsg{} })
		}
	}
	if m.search.running && m.search.pendingSources() == nil {
		m.search.running = false
	}
	return m, tea.Batch(cmds...)
}

// ── search events ───────────────────────────────────────────────────────────

// applySearchEvent merges one streaming source update into the view state.
func (m *Model) applySearchEvent(ev search.Event) tea.Cmd {
	// A "cleared" event (empty query) just resets the view.
	if !ev.Started && ev.Source == "" {
		m.search.reset()
		m.notice = notice{}
		return nil
	}

	// Drop results for a query the user has already moved past.
	if ev.Query != m.search.term {
		return nil
	}

	if ev.Started {
		m.search.reset()
		m.search.term = ev.Query
		m.search.running = true
		m.search.startedAt = time.Now()
		for _, s := range m.activeSourceNames() {
			m.search.pending[s] = true
		}
		return nil
	}

	delete(m.search.pending, ev.Source)
	if ev.Err != nil {
		m.search.failures[ev.Source] = ev.Err
	} else if len(ev.Songs) > 0 {
		m.search.bySource[ev.Source] = ev.Songs
		delete(m.search.failures, ev.Source)
	}

	// Keep the cursor inside the new result set.
	m.clampCursors()

	if m.search.pendingSources() == nil {
		m.search.running = false
	}

	// Report failures without wiping the results we did get. A failure stays on
	// screen until esc or r: the user asked for these results, so losing the
	// message on a timer hides why a source is missing.
	if len(m.search.failures) > 0 {
		fails := m.search.failuresList()
		first := fails[0]
		n := retryNotice(fmt.Sprintf("%s unavailable", first.Source), first.Err)
		n.detail = hintForSource(first.Source, first.Err)
		if len(fails) > 1 {
			n.text = fmt.Sprintf("%d sources unavailable: %s", len(fails), first.Source)
		}
		if m.search.total() > 0 {
			n.detail = fmt.Sprintf("%d results from other sources · %s", m.search.total(), hintForSource(first.Source, first.Err))
		}
		m.notice = n
	} else if m.search.total() > 0 {
		m.notice = notice{}
	}

	// Results arriving change how many rows the list has.
	m.clampTabPos()

	// Thumbnails are fetched lazily for the selected result.
	next, cmd := m.maybeFetchThumb()
	if next.thumbs != nil {
		m.thumbs = next.thumbs
	}
	m.thumbURL = next.thumbURL
	return cmd
}

// sourceNames lists every configured source name.
func (m Model) sourceNames() []string {
	if len(m.sources) == 0 {
		return search.SourceOrder()
	}
	out := make([]string, 0, len(m.sources))
	for _, s := range m.sources {
		out = append(out, s.Name)
	}
	return out
}

// activeSourceNames lists only the sources this query will actually hit.
//
// Marking every source as pending while the query is restricted to one would
// leave the spinner running forever: the other sources never answer.
func (m Model) activeSourceNames() []string {
	want := m.activeSource()
	if want == "" {
		return m.sourceNames()
	}
	all := m.sourceNames()
	out := make([]string, 0, 1)
	for _, name := range all {
		if canonical, ok := search.CanonicalSource(name); ok && canonical == want {
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		// The restricted source is not registered: still expect it, otherwise
		// the search would look finished before it even starts.
		return []string{want}
	}
	return out
}

// ── playing ─────────────────────────────────────────────────────────────────

func (m Model) onPlayOK(msg playOKMsg) (tea.Model, tea.Cmd) {
	if msg.token != m.playToken {
		return m, nil // a newer selection won
	}
	m.err = nil
	m.pendingPlay = models.Song{}
	if msg.song.Title == "" && msg.song.ID == "" {
		m.notice = infoNotice("end of queue", "add something with a or A", "")
		return m, nil
	}

	m.lastSong = msg.song
	if m.hist != nil {
		m.hist.Push(msg.song)
	}
	m.notice = okNotice("playing "+msg.song.DisplayTitle(), "", "")

	// Persist on every track change (not per frame).
	m.saveSession()
	m, cmd := m.fetchArtFor(msg.song)
	return m, cmd
}

// resolveAndPlay returns a Cmd that resolves the song to a stream and starts
// playback. Every message it produces carries the current play token.
func (m Model) resolveAndPlay(song models.Song) tea.Cmd {
	yt := m.youtubeClient
	nd := m.navidromeClient
	p := m.player
	video := m.videoMode
	token := m.playToken

	m.pendingPlay = song

	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		if p == nil {
			return playErrMsg{err: fmt.Errorf("mpv is not available"), token: token}
		}

		// Video mode: play YouTube results in a real mpv window.
		if video && song.Source == models.SourceYouTube {
			url := song.URL
			if url == "" {
				if song.SourceID == "" {
					return playErrMsg{err: fmt.Errorf("no YouTube id"), token: token}
				}
				url = "https://www.youtube.com/watch?v=" + song.SourceID
			}
			_ = p.Stop()
			if err := p.PlayVideo(url, song.Title); err != nil {
				return playErrMsg{err: fmt.Errorf("video: %w", err), token: token}
			}
			return playOKMsg{song: song, token: token}
		}

		var streamURL string

		switch song.Source {
		case models.SourceApple:
			// Nothing to resolve: MusicKit gets a catalogue id and plays the
			// encrypted stream itself. Handing mpv a URL here is impossible —
			// Apple only serves Widevine HLS.
			if err := p.PlaySong(song); err != nil {
				return playErrMsg{err: err, token: token}
			}
			return playOKMsg{song: song, token: token}
		case models.SourceYouTube:
			if yt == nil {
				return playErrMsg{err: fmt.Errorf("YouTube client unavailable"), token: token}
			}
			info, err := yt.ResolveSongInfoContext(ctx, song)
			if err != nil {
				return playErrMsg{err: fmt.Errorf("YouTube: %w", err), token: token}
			}
			streamURL = info.URL
			song.Format = info.Format
			song.Bitrate = info.Bitrate
		case models.SourceRadio:
			streamURL = song.URL
		case models.SourceNavidrome:
			if nd == nil {
				return playErrMsg{err: fmt.Errorf("Navidrome is not configured (set navidrome_url/user/pass)"), token: token}
			}
			streamURL = nd.StreamURL(song.SourceID)
		case models.SourceLocal:
			streamURL = song.FilePath
			if streamURL == "" {
				streamURL = song.URL
			}
		default:
			streamURL = song.URL
			if streamURL == "" {
				streamURL = song.FilePath
			}
		}

		if streamURL == "" {
			return playErrMsg{
				err:   fmt.Errorf("no playable URL for %q", song.DisplayTitle()),
				token: token,
			}
		}

		resolved := song
		resolved.URL = streamURL
		if err := p.PlaySong(resolved); err != nil {
			return playErrMsg{err: err, token: token}
		}
		return playOKMsg{song: song, token: token}
	}
}

// playSelected plays the highlighted result and queues it.
func (m *Model) playSelected() tea.Cmd {
	song := m.selectedSong()
	if song == nil {
		return nil
	}
	m.playToken++
	m.queue.AddUnique(*song)
	m.setQueueCursorTo(*song)
	m.focus = FocusList
	return tea.Batch(m.resolveAndPlay(*song), m.autoplayCmd())
}

// setQueueCursorTo points the queue at the first item with the same identity.
// AddUnique may decline to add a duplicate, so "last index" is not reliable.
func (m *Model) setQueueCursorTo(song models.Song) {
	key := song.Key()
	for i, it := range m.queue.Items() {
		if it.Song.Key() == key {
			m.queue.SetCursor(i)
			return
		}
	}
}

// indexOfSong returns the position of song inside tracks, or -1.
func indexOfSong(tracks []models.Song, song models.Song) int {
	key := song.Key()
	for i, s := range tracks {
		if s.Key() == key {
			return i
		}
	}
	return -1
}

// playCollection replaces the queue with a collection and starts at cursor.
// A one-track collection is an add-only gesture, so a single never wipes the
// queue the user built.
func (m *Model) playCollection(song models.Song, tracks []models.Song, cursor int) tea.Cmd {
	if len(tracks) == 0 {
		return nil
	}
	m.playToken++
	if len(tracks) == 1 {
		m.queue.AddUnique(song)
		m.setQueueCursorTo(song)
		return tea.Batch(m.resolveAndPlay(song), m.autoplayCmd())
	}
	if cursor < 0 || cursor >= len(tracks) {
		cursor = indexOfSong(tracks, song)
		if cursor < 0 {
			cursor = 0
		}
	}
	_, _, shuffle, repeat := m.queue.Snapshot()
	m.queue.Restore(tracks, cursor, shuffle, repeat)
	m.queue.SetCursor(cursor)
	return tea.Batch(m.resolveAndPlay(tracks[cursor]), m.autoplayCmd())
}

func (m *Model) autoAdvance() tea.Cmd {
	// Only a natural end-of-file reaches here: a user-initiated stop does not
	// call OnEnded, so pressing stop can never skip to the next track.
	return m.playNext()
}

// playNext advances the queue and plays the new track.
//
// It takes a pointer receiver on purpose: assigning the notice on a copy (the
// old value-receiver version) silently discarded "end of queue", so the user
// pressed n and nothing at all happened.
func (m *Model) playNext() tea.Cmd {
	if m.queue == nil {
		return nil
	}
	// Prefetch before Next can set the queue's cursor to -1 at the end.
	prefetch := m.autoplayCmd()
	item := m.queue.Next()
	if item == nil {
		if prefetch != nil {
			m.notice = infoNotice("cargando más temas…", "autoplay", "")
			return prefetch
		}
		if !m.autoplay {
			m.notice = infoNotice("no quedan temas", "autoplay está apagado (autoplay: true)", "")
		} else {
			m.notice = infoNotice("no quedan temas", "agregá con ctrl+n o buscá otro artista", "")
		}
		return nil
	}
	m.playToken++
	cmd := m.resolveAndPlay(item.Song)
	return tea.Batch(cmd, m.autoplayCmd())
}

// prevRestartThreshold is how far into a track "previous" restarts it instead
// of going to the track before — the behaviour every music player has.
const prevRestartThreshold = 3 * time.Second

// playPrev implements the familiar "previous" behaviour: past the first few
// seconds it restarts the current track, otherwise it steps back in the queue.
func (m *Model) playPrev() tea.Cmd {
	if m.queue == nil {
		return nil
	}

	// Restart the current track when it is under way.
	if m.player != nil {
		st := m.player.Status()
		if st.State == player.StatePlaying && st.Elapsed > prevRestartThreshold.Seconds() {
			m.player.SeekAbsolute(0)
			m.notice = okNotice("restarted "+st.Song.Title, "", "")
			return nil
		}
	}

	item := m.queue.Prev()
	if item == nil {
		m.notice = infoNotice("start of queue", "nothing before this track", "")
		return nil
	}
	m.playToken++
	return m.resolveAndPlay(item.Song)
}

// playFromPanel plays the item highlighted in an overlay panel.
//
// Focus moves to the results list: the user just navigated and chose
// something, so single-key actions (n, p, space, a…) must not silently turn
// into typed characters.
func (m *Model) playFromPanel(song models.Song) tea.Cmd {
	m.playToken++
	m.queue.AddUnique(song)
	m.setQueueCursorTo(song)
	m.panel = PanelNone
	m.focus = FocusList
	return tea.Batch(m.resolveAndPlay(song), m.autoplayCmd())
}

// ── searching ───────────────────────────────────────────────────────────────

// triggerSearch applies the current query and starts a debounced search.
func (m *Model) triggerSearch() tea.Cmd {
	src, term := search.ParseQuery(m.search.query)
	m.search.term = term
	m.search.source = src

	m.search.cursor = 0
	m.search.group = 0
	m.err = nil
	if m.tab == tabAll {
		// A new search starts at the results, not inside the old collection.
		m.apple.open = nil
		m.apple.tracks = nil
	}

	if term == "" {
		m.search.reset()
		m.search.term = ""
		if m.sm != nil {
			m.sm.Cancel()
		}
		m.notice = notice{}
		return nil
	}

	// An Apple tab is not a source inside the fan-out: its shelves cannot be
	// expressed as one list of songs, so it refreshes itself and the manager is
	// left out of it entirely.
	if m.tabIsApple() {
		if m.sm != nil {
			m.sm.Cancel()
		}
		m.search.reset()
		m.search.term = term
		return m.refreshApple(term)
	}

	m.search.reset()
	m.search.term = term
	m.search.running = true
	m.search.lastQuery = term
	for _, s := range m.activeSourceNames() {
		m.search.pending[s] = true
	}
	m.notice = notice{}
	var appleCmd tea.Cmd
	if m.appleSectionsEnabled() {
		// The grouped Apple rows are a separate call from the song fan-out;
		// clear the old term's shelves so the list never mixes searches.
		m.apple.groups = AppleGroups{}
		appleCmd = m.refreshApple(term)
	}

	if m.sm != nil {
		// Restriction comes from the /prefix or the selector; the query handed
		// to the sources is the term WITHOUT the prefix. Sending the raw query
		// made every source search for the literal "/local wav", and every
		// result then looked like a mismatched query and was dropped.
		switch {
		case src != "":
			m.sm.RestrictTo([]string{src})
		default:
			// A plain Todo search keeps the configured default source; the
			// manager restriction set at startup would otherwise be cleared
			// here on the first keystroke.
			if want := m.activeSource(); want != "" {
				m.sm.RestrictTo([]string{want})
			} else {
				m.sm.RestrictTo(nil)
			}
		}
		m.sm.Search(term)
	}
	return appleCmd
}

// retryAction re-runs whatever the active notice says failed. It is the "r"
// key: search, Apple connect or library scan, never a blind retry of the wrong
// thing.
func (m *Model) retryAction() tea.Cmd {
	kind := m.notice.retry
	m.notice = notice{}
	switch kind {
	case retryApple:
		return m.connectApple()
	case retryScan:
		m.startScanCmd()
		return nil
	case retrySearch:
		return m.retrySearch()
	}
	return nil
}

// retrySearch re-runs the last query immediately (no debounce).
func (m *Model) retrySearch() tea.Cmd {
	if m.sm == nil || m.search.lastQuery == "" {
		return nil
	}
	m.search.reset()
	m.search.running = true
	for _, s := range m.activeSourceNames() {
		m.search.pending[s] = true
	}
	m.notice = infoNotice("reintentando "+m.search.lastQuery, "", "")
	m.sm.SearchNow(m.search.lastQuery)
	return m.waitSearchEvents()
}

// ── library ─────────────────────────────────────────────────────────────────

// startScan kicks off a library scan in the background.
func (m *Model) startScan() tea.Cmd {
	if m.libraryScanner == nil {
		return nil
	}
	if m.libraryScanner.Scanning() {
		return nil
	}
	ch := m.scanCh
	go func() {
		m.libraryScanner.ScanWithContext(context.Background(), func(st library.ScanStatus) {
			select {
			case ch <- st:
			default:
			}
		})
	}()
	return nil
}

func (m *Model) onScan(st library.ScanStatus) {
	m.lib.status = scanStatusText(st)
	if !st.Running && m.libraryScanner != nil {
		m.lib.sections = m.libraryScanner.Groups()
		if st.Err != nil {
			m.notice = scanRetryNotice(st.Err)
			return
		}
		if n := m.libraryScanner.Len(); n > 0 {
			m.notice = okNotice(fmt.Sprintf("library indexed · %d tracks", n), "", "")
		}
	}
}

func scanStatusText(st library.ScanStatus) string {
	switch {
	case st.Running:
		return fmt.Sprintf("scanning… %d tracks found", st.Found)
	case st.Err != nil:
		return "scan failed: " + errText(st.Err)
	case st.Found > 0:
		return fmt.Sprintf("%d tracks · scanned %d/%d folders", st.Found, st.Scanned, st.Dirs)
	default:
		return "library is empty"
	}
}

// ── session ─────────────────────────────────────────────────────────────────

// SaveSessionNow persists the session on demand (used on shutdown).
func (m Model) SaveSessionNow() {
	m.saveSession()
}

// saveSession persists the session. It is never called per frame: only on
// track change, on quit and every sessionSaveInterval.
func (m *Model) saveSession() {
	if m.session == nil || !m.restoreSessionOn {
		return
	}
	songs, cursor, shuffle, repeat := m.queue.Snapshot()

	song := m.lastSong
	position := 0.0
	vol := 70
	if m.player != nil {
		st := m.player.Status()
		if song.Title == "" && !st.Song.Empty() {
			song = models.Song{
				Title:  st.Song.Title,
				Artist: st.Song.Artist,
				Album:  st.Song.Album,
				Source: models.SourceType(st.Song.Source),
				URL:    st.Song.URL,
			}
		}
		position = st.Elapsed
		vol = m.player.Volume()
	}

	m.lastSessionAt = time.Now()
	_ = m.session.Save(store.Session{
		Song:     song,
		Position: position,
		Queue:    songs,
		Cursor:   cursor,
		Volume:   vol,
		Shuffle:  shuffle,
		Repeat:   int(repeat),
	})
}

// restoreSession re-applies a stored session: the queue, the playback
// preferences and the last track (which is queued so it can be resumed).
//
// It never starts audio on its own — the user presses enter or n.
func (m *Model) restoreSession() {
	// The flag is the single switch: with restore_session off we neither read
	// nor write the file.
	if m.session == nil || !m.restoreSessionOn {
		return
	}
	sess := m.session.Load()
	if sess.Empty() {
		return
	}

	songs := append([]models.Song{}, sess.Queue...)
	cursor := sess.Cursor

	// The last track may not have been in the queue (played straight from the
	// search results): append it and point the cursor at it.
	if sess.HasSong() && !containsSong(songs, sess.Song) {
		songs = append(songs, sess.Song)
		cursor = len(songs) - 1
	}

	m.queue.Restore(songs, cursor, sess.Shuffle, queue.RepeatMode(sess.Repeat))
	if m.player != nil && sess.Volume > 0 {
		m.player.SetVolume(sess.Volume)
	}
	if sess.HasSong() {
		m.lastSong = sess.Song
	}

	m.notice = sessionNotice(
		fmt.Sprintf("session restored · %d tracks", m.queue.Len()),
		"press enter or n to play",
	)
}

func containsSong(songs []models.Song, target models.Song) bool {
	key := target.Key()
	for _, s := range songs {
		if s.Key() == key {
			return true
		}
	}
	return false
}

// clearSession discards the stored session and empties the queue.
func (m *Model) clearSession() {
	if m.session != nil {
		_ = m.session.Clear()
	}
	m.queue.Clear()
	m.panelCursor = 0
	m.notice = okNotice("session cleared", "the queue is empty", "")
}

// ── helpers ─────────────────────────────────────────────────────────────────

// selectedSong returns the highlighted search result, or nil.
// selectedSong is the row the one cursor is on. Every action reads it, so the
// list you see and the row an action touches are the same row by construction.
func (m Model) selectedSong() *models.Song {
	return m.selectedTabSong()
}

// currentSong returns the best available "what is playing" song.
func (m Model) currentSong() models.Song {
	if m.lastSong.Title != "" {
		return m.lastSong
	}
	if m.player != nil {
		st := m.player.Status()
		if !st.Song.Empty() {
			return models.Song{
				Title:  st.Song.Title,
				Artist: st.Song.Artist,
				Album:  st.Song.Album,
				Source: models.SourceType(st.Song.Source),
				URL:    st.Song.URL,
			}
		}
	}
	return models.Song{}
}

func (m *Model) clampCursors() {
	groups := m.search.groups()
	if m.search.group >= len(groups) {
		m.search.group = 0
	}
	if m.search.group < 0 {
		m.search.group = 0
	}
	n := 0
	if len(groups) > 0 {
		n = len(groups[m.search.group].Items)
	}
	if m.search.cursor >= n {
		m.search.cursor = 0
	}
	if m.search.cursor < 0 {
		m.search.cursor = 0
	}

	if m.panelCursor >= m.panelLen() {
		m.panelCursor = 0
	}
	if m.panelCursor < 0 {
		m.panelCursor = 0
	}
	if m.panel == PanelPlaylists && m.playls != nil {
		if m.plIndex >= m.playls.Len() {
			m.plIndex = 0
		}
		if m.plIndex < 0 {
			m.plIndex = 0
		}
	}
	if m.lib.cursor >= m.lib.len() {
		m.lib.cursor = 0
	}
	if m.lib.cursor < 0 {
		m.lib.cursor = 0
	}
}

// moveTab moves the one cursor. On the queue tab it moves the queue's own
// cursor, because there the list *is* the play order and a separate cursor
// would be a second, invisible position the user never asked for.
// keepTabCursorInRange is called whenever the list under the cursor changes
// size: results arriving, a collection opening, a tab emptying.
func (m *Model) keepTabCursorInRange() { m.clampTabPos() }

func (m *Model) moveTab(delta int) {
	if m.tab == tabQueue {
		n := m.queue.Cursor() + delta
		if n < 0 {
			n = 0
		}
		if n >= m.queue.Len() {
			n = m.queue.Len() - 1
		}
		m.queue.SetCursor(n)
		return
	}
	m.tabPos += delta
	m.clampTabPos()
}

// jumpTab moves the one cursor to the first or last row of the active tab.
func (m *Model) jumpTab(to int) {
	n := m.tabListLen()
	if n == 0 {
		return
	}
	if to < 0 {
		to = n - 1
	}
	if m.tab == tabQueue {
		m.queue.SetCursor(to)
		return
	}
	m.tabPos = to
	m.clampTabPos()
}

func (m *Model) moveCursor(delta int) {
	groups := m.search.groups()
	if len(groups) == 0 {
		return
	}
	items := groups[m.search.group].Items
	if len(items) == 0 {
		return
	}
	m.search.cursor += delta
	if m.search.cursor < 0 {
		if m.search.group > 0 {
			m.search.group--
			m.search.cursor = len(groups[m.search.group].Items) - 1
		} else {
			m.search.cursor = 0
		}
	}
	if m.search.cursor >= len(items) {
		if m.search.group < len(groups)-1 {
			m.search.group++
			m.search.cursor = 0
		} else {
			m.search.cursor = len(items) - 1
		}
	}
	m.clampCursors()
}

// toggleFavorite flips favourite state for the selected result, or the
// currently playing song when there is no selection.
func (m *Model) toggleFavorite() {
	song := m.selectedSong()
	if song == nil {
		song = m.currentSongPtr()
	}
	if song == nil || song.Title == "" {
		m.notice = infoNotice("nothing to favorite", "select a result first", "")
		return
	}
	if m.favs.Toggle(*song) {
		m.notice = okNotice("★ "+song.DisplayTitle()+" added to favorites", "", "")
	} else {
		m.notice = okNotice("☆ removed from favorites", "", "")
	}
}

func (m Model) currentSongPtr() *models.Song {
	s := m.currentSong()
	if s.Title == "" {
		return nil
	}
	return &s
}

// enqueue adds the selected result without playing it.
func (m *Model) enqueueSelected() {
	song := m.selectedSong()
	if song == nil {
		m.notice = infoNotice("nothing to enqueue", "search something first", "")
		return
	}
	m.queue.Add(*song)
	m.notice = okNotice(fmt.Sprintf("queued %s (%d in queue)", song.DisplayTitle(), m.queue.Len()), "", "")
}

// queueNextSelected inserts the selection right after the playing track. The
// queue of record is minitone's, so the gesture means the same for Apple and
// every other source; MusicKit's internal queue is not mirrored.
func (m *Model) queueNextSelected() {
	song := m.selectedSong()
	if song == nil {
		m.notice = infoNotice("nada para encolar", "elegí un tema primero", "")
		return
	}
	m.queue.AddNext(*song)
	m.notice = okNotice("a continuación: "+song.DisplayTitle(), "", "")
}

// queueLastSelected appends the selection at the end of the queue.
func (m *Model) queueLastSelected() {
	song := m.selectedSong()
	if song == nil {
		m.notice = infoNotice("nada para encolar", "elegí un tema primero", "")
		return
	}
	m.queue.Add(*song)
	m.notice = okNotice("al final: "+song.DisplayTitle(), "", "")
}

// enqueueAll adds every result currently displayed.
func (m *Model) enqueueAll() {
	groups := m.search.groups()
	n := 0
	for _, g := range groups {
		for _, song := range g.Items {
			if m.queue.AddUnique(song) {
				n++
			}
		}
	}
	if n == 0 {
		if len(groups) == 0 {
			m.notice = infoNotice("nothing to enqueue", "search something first", "")
			return
		}
		m.notice = okNotice("everything is already queued", "", "")
		return
	}
	m.notice = okNotice(fmt.Sprintf("queued %d tracks (%d total)", n, m.queue.Len()), "", "")
}

func (m *Model) cycleRepeat() {
	switch m.queue.Repeat() {
	case queue.RepeatOff:
		m.queue.SetRepeat(queue.RepeatAll)
		m.notice = okNotice("repeat all", "", "")
	case queue.RepeatAll:
		m.queue.SetRepeat(queue.RepeatOne)
		m.notice = okNotice("repeat one", "", "")
	default:
		m.queue.SetRepeat(queue.RepeatOff)
		m.notice = okNotice("repeat off", "", "")
	}
}

func (m *Model) toggleShuffle() {
	on := !m.queue.Shuffle()
	m.queue.SetShuffle(on)
	if on {
		m.notice = okNotice("shuffle on", "", "")
	} else {
		m.notice = okNotice("shuffle off", "", "")
	}
}

func (m *Model) toggleTheme() {
	m.themeIdx = (m.themeIdx + 1) % len(themes)
	m.styles = NewStyles(themes[m.themeIdx])
	m.notice = okNotice("theme: "+themes[m.themeIdx].Name, "", "")
}

func (m *Model) toggleVideo() {
	m.videoMode = !m.videoMode
	if m.videoMode {
		m.notice = warnNotice("video mode on", "YouTube plays in an mpv window (needs yt-dlp)", "esc")
	} else {
		m.notice = okNotice("video mode off", "", "")
	}
}

func (m *Model) changeVolume(delta int) {
	if m.player == nil {
		return
	}
	vol := m.player.Volume() + delta
	m.player.SetVolume(vol)
	m.notice = okNotice(fmt.Sprintf("volume %d%%", m.player.Volume()), "", "")
}

func (m *Model) toggleMute() {
	if m.player == nil {
		return
	}
	m.player.ToggleMute()
	m.notice = okNotice(fmt.Sprintf("volume %d%%", m.player.Volume()), "", "")
}

// showDetails opens the details overlay for the selected (or current) song.
func (m *Model) showDetails() {
	song := m.selectedSong()
	if song == nil {
		song = m.currentSongPtr()
	}
	if song == nil || song.Title == "" {
		m.notice = infoNotice("no track to inspect", "select a result first", "")
		return
	}
	m.details = *song
	m.panel = PanelDetails
	m.panelCursor = 0
}

// removePlayingFromQueue drops the playing track from the queue.
// removeFromTab removes the row under the cursor from whichever list the one
// pane is showing. It replaces the old per-panel delete: one key, one meaning,
// and the meaning is "the row I am looking at".
func (m *Model) removeFromTab() {
	switch m.tab {
	case tabQueue:
		m.removePlayingFromQueue()
	case tabFavorites, tabHistory:
		song := m.selectedTabSong()
		if song == nil {
			return
		}
		if m.tab == tabFavorites {
			if m.favs != nil && m.favs.Remove(song.Key()) {
				m.notice = okNotice("☆ removed from favorites", "", "")
			}
		} else if m.hist != nil && m.hist.RemoveAt(m.tabPos) {
			m.notice = okNotice("removed from history", "", "")
		}
		m.clampTabPos()
	}
}

func (m *Model) removePlayingFromQueue() {
	cur := m.queue.Cursor()
	if cur < 0 {
		m.notice = infoNotice("queue is empty", "add songs with a", "")
		return
	}
	title := ""
	if it := m.queue.Current(); it != nil {
		title = it.Song.DisplayTitle()
	}
	m.queue.Remove(cur)
	m.notice = okNotice("removed "+title+" from queue", "", "")
}

// requestClearQueue arms the inline confirmation with the panel's own key.
// Panels keep their letter shortcuts, so their confirmation is still the same
// letter they just pressed.
func (m *Model) requestClearQueue() {
	m.requestClearQueueWith(m.keys.ClearQueue.key)
}

// requestClearQueueWith arms the confirmation for a particular key. The main
// list calls it with ctrl+d, the chord that survives the letter rule.
func (m *Model) requestClearQueueWith(key string) {
	if m.queue == nil || m.queue.Len() == 0 {
		m.notice = infoNotice("queue is already empty", "", "")
		return
	}
	n := m.queue.Len()
	m.confirm = confirmState{
		kind: confirmClearQueue,
		key:  key,
		text: fmt.Sprintf("vaciar la cola (%d tema%s)", n, plural(n)),
		at:   time.Now(),
	}
}

// requestRemoveFromTab arms d on the queue tab. On the other tabs d stays a
// single press (favourites are reversible, and the plan only asks for the
// destructive queue/library paths).
func (m *Model) requestRemoveFromTab() {
	if m.tab != tabQueue {
		m.removeFromTab()
		return
	}
	if m.queue == nil || m.queue.Len() == 0 || m.queue.Cursor() < 0 {
		return
	}
	title := "el tema"
	if it := m.queue.Current(); it != nil {
		title = it.Song.DisplayTitle()
	}
	m.confirm = confirmState{
		kind: confirmRemoveQueueItem,
		key:  m.keys.DeleteChord.key,
		text: "quitar " + truncate(title, 28) + " de la cola",
		at:   time.Now(),
	}
}

// requestForgetLibrary arms d in the library: forgetting a file edits the
// persistent index, so it asks once.
func (m *Model) requestForgetLibrary() {
	if m.lib.level != libTracks || m.lib.cursor < 0 || m.lib.cursor >= len(m.lib.items) {
		return
	}
	song := m.lib.items[m.lib.cursor]
	m.confirm = confirmState{
		kind: confirmForgetLibrary,
		key:  m.keys.Delete.key,
		text: "olvidar " + truncate(filepath.Base(song.FilePath), 28),
		at:   time.Now(),
	}
}

// runConfirm executes the action the confirmation was armed for.
func (m *Model) runConfirm(kind confirmKind) {
	switch kind {
	case confirmClearQueue:
		m.clearQueue()
	case confirmRemoveQueueItem:
		m.removePlayingFromQueue()
	case confirmForgetLibrary:
		m.forgetLibraryItem()
	}
}

// clearQueue empties the queue.
func (m *Model) clearQueue() {
	if m.queue.Len() == 0 {
		m.notice = infoNotice("queue is already empty", "", "")
		return
	}
	n := m.queue.Len()
	m.queue.Clear()
	m.panelCursor = 0
	m.notice = okNotice(fmt.Sprintf("queue cleared (%d tracks)", n), "", "")
}

// appleConnectMsg is the result of the explicit connect action (ctrl+a).
type appleConnectMsg struct{ err error }

// connectApple starts the Apple engine from the keyboard.
//
// Why this exists instead of connecting behind the first Apple search: the
// engine can put a browser window on screen to sign in, and a window that
// appears because you typed a word is startling. Pressing ctrl+a is consent.
func (m *Model) connectApple() tea.Cmd {
	if m.appleConnect == nil {
		m.notice = errorNotice("Apple Music is disabled", "set \"apple_music\": true in config.json", "esc cerrar")
		return nil
	}
	if m.appleOK != nil && m.appleOK() {
		m.notice = okNotice("Apple Music is already connected", "search with tab: Apple Music", "")
		return nil
	}
	fn := m.appleConnect
	m.notice = infoNotice("connecting Apple Music…", "a browser window may open to sign in", "")
	return func() tea.Msg {
		return appleConnectMsg{err: fn(nil)}
	}
}

func (m Model) applyAppleConnect(msg appleConnectMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.notice = appleRetryNotice("Apple Music did not connect", msg.err)
		return m, nil
	}
	m.notice = okNotice("Apple Music connected", "tab to Apple Music and search", "")
	// A search that already failed for want of a session is worth rerunning.
	if m.search.lastQuery != "" && strings.EqualFold(m.search.restrict, "apple") {
		cmd := m.retrySearch()
		return m, cmd
	}
	return m, nil
}

// cycleSource advances the source selector and restricts the search.
func (m *Model) cycleSource(delta int) tea.Cmd {
	if len(m.sources) == 0 {
		return nil
	}
	names := make([]string, 0, len(m.sources)+1)
	names = append(names, "all")
	for _, s := range m.sources {
		names = append(names, sourceAlias(s.Name))
	}
	idx := 0
	for i, n := range names {
		if n == m.search.restrict {
			idx = i
			break
		}
	}
	idx = (idx + delta + len(names)) % len(names)
	m.search.restrict = names[idx]

	if m.sm != nil && m.search.restrict != "all" {
		m.sm.RestrictTo([]string{m.sourceLabel(m.search.restrict)})
	} else if m.sm != nil {
		m.sm.RestrictTo(nil)
	}
	if strings.EqualFold(m.search.restrict, "apple") {
		if m.appleOK == nil || !m.appleOK() {
			// Land them on the action instead of on an empty shelf.
			m.notice = appleConnectNotice(m.keys.Apple.key + " to sign in")
			return nil
		}
		// Entering the shelf refreshes it: liked and new are the account's own
		// and are not part of any search.
		m.focus = FocusList
		return m.refreshApple(m.search.term)
	}
	m.notice = okNotice("source: "+m.sourceLabel(m.search.restrict), "", "")
	return nil
}

func (m Model) sourceLabel(key string) string {
	if key == "all" {
		return "all"
	}
	for _, s := range m.sources {
		if strings.ToLower(s.Name) == key {
			return s.Name
		}
	}
	return key
}

// activeSource is the canonical source currently in effect: the /prefix typed in
// the query wins over the selector, because it is the more explicit of the two.
func (m Model) activeSource() string {
	if m.search.source != "" {
		return m.search.source
	}
	if canonical, ok := search.CanonicalSource(m.search.restrict); ok && canonical != "" {
		return canonical
	}
	if canonical, ok := search.CanonicalSource(m.defaultSource); ok {
		return canonical
	}
	return ""
}

func (m Model) panelLen() int {
	switch m.panel {
	case PanelPlaylists:
		if m.plLevel == 1 {
			if pl := m.currentPlaylist(); pl != nil {
				return len(pl.Tracks)
			}
			return 0
		}
		if m.playls != nil {
			return m.playls.Len()
		}
		return 0
	case PanelLibrary:
		return m.lib.len()
	case PanelDetails:
		return 0
	case PanelHelp:
		return len(m.helpEntries())
	case PanelSources:
		return sourceRows + sourceFields
	case PanelEQ:
		return 1 + eq.BandCount
	default:
		return 0
	}
}

// isLetterKey reports whether key is a single printable ASCII letter. In the
// main list those are text now; q and g/G are excluded by the caller.
func isLetterKey(key string) bool {
	if len(key) != 1 {
		return false
	}
	c := key[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func isPrintable(key string) bool {
	r := []rune(key)
	if len(r) != 1 {
		return false
	}
	return unicode.IsPrint(r[0]) && !unicode.IsControl(r[0])
}
