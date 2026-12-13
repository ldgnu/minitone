package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ldgnu/minitone/internal/models"
)

// Apple Music's data, with no opinion about how it is drawn: the tabs decide
// what to show (see tabs.go), and this file only knows how to load it.

// AppleGroups is everything the Apple shelves hold, one slice per shelf.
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

// appleFetchTimeout bounds one shelf refresh. The engine talks to Apple over
// CDP, so "slow" is normal and "hung" has to be somebody else's problem.
const appleFetchTimeout = 25 * time.Second

// AppleArtistPage is what the Apple page shows for one artist.
type AppleArtistPage struct {
	Name   string
	Genres []string
	Art    string
	Albums []models.Song
	Songs  []models.Song
}

type appleState struct {
	groups  AppleGroups
	loading bool
	err     error
	// request discards answers that belong to a tab the user already left.
	request int

	// open is the album or playlist whose tracks fill the list instead of the
	// shelf. nil means "we are looking at a tab".
	open   *models.Song
	tracks []models.Song
	// returnPos is the results cursor before opening a collection, so esc
	// lands exactly where the user left the results.
	returnPos int

	// artist is the opened artist page. open/tracks sit above it: esc from an
	// album returns to the artist, and esc again to the results.
	artist        *models.Song
	artistPage    AppleArtistPage
	artistPos     int
	artistLoading bool
	artistErr     error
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

type appleArtistMsg struct {
	request int
	song    models.Song
	page    AppleArtistPage
	err     error
}

type appleArtistSearchMsg struct {
	name    string
	artists []models.Song
	err     error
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

// openAppleArtist opens an artist page in place. The request counter is shared
// with the shelves and collections so a late answer cannot replace a page the
// user already left.
func (m *Model) openAppleArtist(song models.Song) tea.Cmd {
	if m.appleArtist == nil || song.SourceID == "" {
		return nil
	}
	if m.apple.artist == nil {
		m.apple.returnPos = m.tabPos
	}
	m.apple.request++
	req := m.apple.request
	m.apple.artist = &song
	m.apple.artistPage = AppleArtistPage{}
	m.apple.artistPos = 0
	m.apple.artistLoading = true
	m.apple.artistErr = nil
	m.apple.open = nil
	m.apple.tracks = nil
	fn := m.appleArtist
	ctx, cancel := context.WithTimeout(context.Background(), appleFetchTimeout)
	return func() tea.Msg {
		defer cancel()
		page, err := fn(ctx, song.SourceID)
		return appleArtistMsg{request: req, song: song, page: page, err: err}
	}
}

// searchAppleArtist finds an artist by name. ctrl+y carries no artist id, so
// the catalogue answers with one or more artists and the first is opened.
func (m *Model) searchAppleArtist(name string) tea.Cmd {
	if m.appleGroups == nil {
		return nil
	}
	fn := m.appleGroups
	ctx, cancel := context.WithTimeout(context.Background(), appleFetchTimeout)
	return func() tea.Msg {
		defer cancel()
		g, err := fn(ctx, name)
		return appleArtistSearchMsg{name: name, artists: g.Artists, err: err}
	}
}

func (m Model) applyAppleArtistSearch(msg appleArtistSearchMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil && len(msg.artists) == 0 {
		m.notice = warnNotice("Apple Music", errText(msg.err), "")
		return m, nil
	}
	var exact []models.Song
	for _, a := range msg.artists {
		if a.Kind == "artist" && strings.EqualFold(a.Title, msg.name) {
			exact = append(exact, a)
		}
	}
	if len(exact) == 0 {
		for _, a := range msg.artists {
			if a.Kind == "artist" {
				exact = append(exact, a)
			}
		}
	}
	if len(exact) == 0 {
		cmd := m.openFilteredAppleTab(tabArtists, msg.name)
		return m, cmd
	}
	if len(exact) > 1 {
		m.notice = infoNotice(fmt.Sprintf("%d artistas con ese nombre", len(exact)),
			"abriendo el primero", "")
	}
	cmd := m.openAppleArtist(exact[0])
	return m, cmd
}

func (m Model) applyAppleArtist(msg appleArtistMsg) (tea.Model, tea.Cmd) {
	if msg.request != m.apple.request {
		return m, nil
	}
	m.apple.artistLoading = false
	m.apple.artistErr = msg.err
	if msg.err != nil && msg.page.Name == "" && len(msg.page.Albums) == 0 && len(msg.page.Songs) == 0 {
		m.notice = errorNotice("Apple Music", errText(msg.err), "esc cerrar")
		return m, nil
	}
	opened := msg.song
	m.apple.artist = &opened
	m.apple.artistPage = msg.page
	m.apple.artistPos = 0
	m.apple.open = nil
	m.apple.tracks = nil
	m, cmd := m.maybeFetchThumb()
	return m, cmd
}

func (m Model) applyAppleGroups(msg appleGroupsMsg) (tea.Model, tea.Cmd) {
	if msg.request != m.apple.request {
		return m, nil // a later refresh already replaced this one
	}
	m.apple.loading = false
	m.apple.groups = msg.groups
	m.apple.err = msg.err
	if msg.err != nil && m.apple.groups.Songs == nil && m.apple.groups.Liked == nil {
		m.notice = errorNotice("Apple Music", errText(msg.err), "esc cerrar")
	}
	m.clampTabPos()
	m, cmd := m.maybeFetchThumb()
	return m, cmd
}

func (m Model) applyAppleTracks(msg appleTracksMsg) (tea.Model, tea.Cmd) {
	if msg.request != m.apple.request {
		return m, nil
	}
	m.apple.loading = false
	if msg.err != nil {
		m.notice = errorNotice("no pude abrir "+msg.song.DisplayTitle(), errText(msg.err), "esc cerrar")
		return m, nil
	}
	if m.apple.open == nil && m.apple.artist == nil {
		m.apple.returnPos = m.tabPos
	}
	opened := msg.song
	m.apple.open = &opened
	m.apple.tracks = msg.tracks
	m.tabPos = 0
	m.notice = notice{}
	m, cmd := m.maybeFetchThumb()
	return m, cmd
}

// clampTabPos keeps the cursor inside the list after a tab shrinks or a filter
// narrows it.
func (m *Model) clampTabPos() {
	rows := m.tabRows()
	if m.tab == tabQueue {
		return
	}
	switch {
	case len(rows) == 0:
		m.tabPos = 0
	case m.tabPos >= len(rows):
		m.tabPos = len(rows) - 1
	case m.tabPos < 0:
		m.tabPos = 0
	}
}

// durationClock formats seconds as m:ss for row badges.
func durationClock(seconds int) string {
	if seconds < 0 {
		seconds = 0
	}
	mins := seconds / 60
	secs := seconds % 60
	return fmt.Sprintf("%d:%02d", mins, secs)
}
