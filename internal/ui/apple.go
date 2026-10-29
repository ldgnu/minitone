package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ldgnu/minitone/internal/models"
)

// The Apple section is not a search box with a source filter: it is its own
// shelf, because Apple's catalogue has shelves. Songs, Albums, Playlists,
// Artists, Liked and New are six different questions with six different
// answers, and a single flat result list answers none of them well.
//
// It lives inside the results area rather than in a panel so the search box
// keeps working: typing narrows the shelf you are looking at, and the tab strip
// is one keypress away from the next shelf.

// AppleGroups is everything the Apple section can show, one slice per tab.
//
// It is exported because the app layer fills it in: the UI holds no music
// client, and it should not learn how one works to draw a list.
type AppleGroups struct {
	Songs     []models.Song
	Albums    []models.Song
	Playlists []models.Song
	Artists   []models.Song
	Liked     []models.Song
	New       []models.Song
}

// appleTab identifies a shelf. The order is the order on screen.
type appleTab int

const (
	appleTabSongs appleTab = iota
	appleTabAlbums
	appleTabPlaylists
	appleTabArtists
	appleTabLiked
	appleTabNew
	appleTabCount
)

var appleTabNames = [appleTabCount]string{
	"songs", "albums", "playlists", "artists", "liked", "new",
}

// appleFetchTimeout bounds one shelf refresh. The engine talks to Apple over
// CDP, so "slow" is normal and "hung" has to be somebody else's problem.
const appleFetchTimeout = 25 * time.Second

type appleState struct {
	tab     appleTab
	groups  AppleGroups
	cursor  int
	loading bool
	err     error
	// request discards answers that belong to a query the user already left.
	request int

	// open is the album or playlist whose tracks fill the list instead of the
	// tab. nil means "we are looking at a shelf".
	open   *models.Song
	tracks []models.Song
}

// rows is what the list is showing right now: an opened collection's tracks,
// or the active shelf.
func (a appleState) rows() []models.Song {
	if a.open != nil {
		return a.tracks
	}
	switch a.tab {
	case appleTabAlbums:
		return a.groups.Albums
	case appleTabPlaylists:
		return a.groups.Playlists
	case appleTabArtists:
		return a.groups.Artists
	case appleTabLiked:
		return a.groups.Liked
	case appleTabNew:
		return a.groups.New
	default:
		return a.groups.Songs
	}
}

func (a appleState) selected() *models.Song {
	rows := a.rows()
	if a.cursor < 0 || a.cursor >= len(rows) {
		return nil
	}
	s := rows[a.cursor]
	return &s
}

// clampCursor keeps the cursor inside the list after a shelf shrinks.
func (a *appleState) clampCursor() {
	n := len(a.rows())
	switch {
	case n == 0:
		a.cursor = 0
	case a.cursor >= n:
		a.cursor = n - 1
	case a.cursor < 0:
		a.cursor = 0
	}
}

type appleGroupsMsg struct {
	request int
	groups  AppleGroups
	err     error
}

type appleTracksMsg struct {
	request int
	song    models.Song
	tracks  []models.Song
	err     error
}

// ── wiring ──────────────────────────────────────────────────────────────────

// appleSelected reports whether the Apple shelf is the active source.
//
// Both spellings are checked because the selector stores the alias ("apple")
// while a /prefix search stores whatever the user typed, and both routes have
// to land here.
func (m Model) appleSelected() bool {
	for _, s := range []string{m.search.restrict, m.search.source} {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "apple" || s == "applemusic" || s == "apple music" {
			return true
		}
	}
	return false
}

// refreshApple reloads the shelves for term. A term narrows songs, albums,
// playlists and artists; liked and new are the account's own and ignore it.
func (m *Model) refreshApple(term string) tea.Cmd {
	if m.appleGroups == nil {
		return nil
	}
	m.apple.request++
	req := m.apple.request
	m.apple.loading = true
	m.apple.err = nil
	fn := m.appleGroups
	ctx, cancel := context.WithTimeout(context.Background(), appleFetchTimeout)
	return func() tea.Msg {
		defer cancel()
		g, err := fn(ctx, term)
		return appleGroupsMsg{request: req, groups: g, err: err}
	}
}

// openAppleCollection loads the tracks of an album or playlist.
func (m *Model) openAppleCollection(song models.Song) tea.Cmd {
	if m.appleTracks == nil {
		return nil
	}
	m.apple.request++
	req := m.apple.request
	m.apple.loading = true
	fn := m.appleTracks
	kind, id := song.Kind, song.SourceID
	ctx, cancel := context.WithTimeout(context.Background(), appleFetchTimeout)
	return func() tea.Msg {
		defer cancel()
		tracks, err := fn(ctx, kind, id)
		return appleTracksMsg{request: req, song: song, tracks: tracks, err: err}
	}
}

func (m Model) applyAppleGroups(msg appleGroupsMsg) (tea.Model, tea.Cmd) {
	if msg.request != m.apple.request {
		return m, nil // a later query already replaced this one
	}
	m.apple.loading = false
	m.apple.groups = msg.groups
	m.apple.err = msg.err
	m.apple.clampCursor()
	return m, nil
}

func (m Model) applyAppleTracks(msg appleTracksMsg) (tea.Model, tea.Cmd) {
	if msg.request != m.apple.request {
		return m, nil
	}
	m.apple.loading = false
	if msg.err != nil {
		m.notice = warnNotice("could not open "+msg.song.DisplayTitle(), errText(msg.err), "")
		return m, nil
	}
	opened := msg.song
	m.apple.open = &opened
	m.apple.tracks = msg.tracks
	m.apple.cursor = 0
	m.focus = FocusList
	m.notice = notice{}
	return m, nil
}

// ── keys ────────────────────────────────────────────────────────────────────

// handleAppleKey drives the shelf. It returns handled=false for anything it
// does not own, so the normal list keys (queue, favorites, playback…) keep
// working while an Apple shelf is on screen.
func (m Model) handleAppleKey(key string) (tea.Model, tea.Cmd, bool) {
	switch key {
	case "j", "down":
		m.apple.cursor++
		m.apple.clampCursor()
		return m, nil, true
	case "k", "up":
		m.apple.cursor--
		m.apple.clampCursor()
		return m, nil, true
	case "]", "tab":
		if m.apple.open == nil {
			m.apple.tab = (m.apple.tab + 1) % appleTabCount
			m.apple.cursor = 0
			return m, nil, true
		}
	case "[":
		if m.apple.open == nil {
			m.apple.tab = (m.apple.tab + appleTabCount - 1) % appleTabCount
			m.apple.cursor = 0
			return m, nil, true
		}
	case "esc":
		if m.apple.open != nil {
			// Back out of the collection before leaving the list, so esc always
			// undoes exactly one step.
			m.apple.open = nil
			m.apple.tracks = nil
			m.apple.cursor = 0
			return m, nil, true
		}
	case "enter":
		return m.activateApple()
	case "a":
		if s := m.apple.selected(); s != nil {
			m.queue.Add(*s)
			m.notice = okNotice("queued: "+s.DisplayTitle(), "", "")
			return m, nil, true
		}
	case "A":
		rows := m.apple.rows()
		for _, s := range rows {
			m.queue.Add(s)
		}
		if len(rows) > 0 {
			m.notice = okNotice(fmt.Sprintf("queued %d tracks", len(rows)), "", "")
			return m, nil, true
		}
	}
	return m, nil, false
}

// activateApple is what enter does on the shelf: play a song, open an album or
// playlist, and treat an artist as "show me their songs" (the catalogue has no
// artist page here, and pretending otherwise would be a dead end).
func (m Model) activateApple() (tea.Model, tea.Cmd, bool) {
	song := m.apple.selected()
	if song == nil {
		return m, nil, true
	}
	switch song.Kind {
	case "album", "playlist":
		return m, m.openAppleCollection(*song), true
	case "artist":
		m.apple.tab = appleTabSongs
		m.apple.cursor = 0
		m.search.query = song.Title
		m.focus = FocusSearch
		return m, m.triggerSearch(), true
	}

	m.playToken++
	m.queue.Add(*song)
	m.queue.SetCursor(m.queue.Len() - 1)
	m.focus = FocusList
	return m, m.resolveAndPlay(*song), true
}

// ── render ──────────────────────────────────────────────────────────────────

// appleRows turns the active shelf into list rows.
func (m Model) appleRows() []listRow {
	songs := m.apple.rows()
	rows := make([]listRow, 0, len(songs))
	for _, s := range songs {
		meta := s.Artist
		switch s.Kind {
		case "album":
			meta = s.Artist
		case "playlist":
			meta = s.Artist
		case "artist":
			meta = s.Genre
		default:
			if s.Album != "" {
				meta = s.Artist + " · " + s.Album
			}
		}
		badge := ""
		switch s.Kind {
		case "album":
			badge = m.styles.Source.Render(" ◈")
		case "playlist":
			badge = m.styles.Source.Render(" ≡")
		case "artist":
			badge = m.styles.Source.Render(" ☺")
		default:
			if s.Duration > 0 {
				badge = m.styles.Source.Render(" " + clock(s.Duration))
			}
		}
		rows = append(rows, listRow{title: s.DisplayTitle(), meta: meta, badge: badge})
	}
	return rows
}

// renderAppleResults draws the shelf: a tab strip, then the list.
func (m Model) renderAppleResults(w, h int) string {
	title := m.appleTitle(w)
	return m.renderListPanel(w, h, title, m.appleRows(), m.apple.cursor)
}

// appleTitle is the line above the list: the tab strip, or the name of the
// collection that was opened.
func (m Model) appleTitle(w int) string {
	if opened := m.apple.open; opened != nil {
		return fmt.Sprintf("◂ %s · %d tracks", opened.DisplayTitle(), len(m.apple.tracks))
	}
	var b strings.Builder
	b.WriteString("Apple Music ")
	for i, name := range appleTabNames {
		if appleTab(i) == m.apple.tab {
			b.WriteString(m.styles.ChipActive.Render(" " + name + " "))
			continue
		}
		b.WriteString(m.styles.Dimmed.Render(" " + name + " "))
	}
	if m.apple.loading {
		b.WriteString(m.styles.Dimmed.Render(" loading…"))
	}
	return truncateWidth(b.String(), w)
}

// clock formats seconds as m:ss for the row badge.
func clock(seconds int) string {
	if seconds < 0 {
		seconds = 0
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

// appleHints is the footer shown while a shelf is on screen: the tab keys are
// only discoverable if they are written down somewhere.
func (m Model) appleHints() []hint {
	if m.apple.open != nil {
		return []hint{
			{m.keys.Enter.key, "play"},
			{m.keys.Enqueue.key, "queue"},
			{m.keys.EnqueueAll.key, "queue all"},
			{m.keys.Esc.key, "back"},
		}
	}
	return []hint{
		{"j/k", "move"},
		{m.keys.Enter.key, "play / open"},
		{"[ ]", "tab"},
		{m.keys.EnqueueAll.key, "queue all"},
	}
}
