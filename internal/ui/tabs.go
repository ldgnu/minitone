package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/search"
)

// The shell, after climat: **one pane**.
//
// climat's note is the whole reason for this file. A permanently visible second
// pane costs rows every moment nobody is reading it, and on a short window both
// panes end up too small to use. It also costs the user a question that never
// goes away — *which pane am I in?* — and every answer has to be learned. So
// there is one list, and everything else is a tab beside it: the queue, the
// favourites, Apple's shelves. Tabs are reached in one key and left the same
// way.
//
// The filter is the only mode. `/` (or just typing) puts the caret in the
// filter; `esc` takes it out. Nothing else is modal.

// appleTab is Apple's own shelf order, as exposed by the catalogue.
type appleTab int

const (
	appleTabSongs appleTab = iota
	appleTabAlbums
	appleTabPlaylists
	appleTabArtists
	appleTabLiked
	appleTabNew
)

type tab int

const (
	tabAll tab = iota
	tabSongs
	tabAlbums
	tabArtists
	tabPlaylists
	tabLiked
	tabNew
	tabQueue
	tabFavorites
	tabHistory
	tabCount
)

// tabSpec is the single source of truth for a tab: what it is called, which
// digit jumps to it, and where its rows come from. The bar, the keys and the
// footer all read this, so a tab cannot exist in the UI and be unreachable.
type tabSpec struct {
	label string
	digit string
	// apple is the shelf behind this tab, or nil when the tab is not Apple's.
	apple *appleTab
}

func appleTabPtr(t appleTab) *appleTab { return &t }

var tabs = [tabCount]tabSpec{
	tabAll:       {label: "Todo", digit: "1"},
	tabSongs:     {label: "Songs", digit: "2", apple: appleTabPtr(appleTabSongs)},
	tabAlbums:    {label: "Albums", digit: "3", apple: appleTabPtr(appleTabAlbums)},
	tabArtists:   {label: "Artists", digit: "4", apple: appleTabPtr(appleTabArtists)},
	tabPlaylists: {label: "Playlists", digit: "5", apple: appleTabPtr(appleTabPlaylists)},
	tabLiked:     {label: "Liked", digit: "6", apple: appleTabPtr(appleTabLiked)},
	tabNew:       {label: "Nuevo", digit: "7", apple: appleTabPtr(appleTabNew)},
	tabQueue:     {label: "Cola", digit: "8"},
	tabFavorites: {label: "Favs", digit: "9"},
	tabHistory:   {label: "Hist", digit: "0"},
}

// tabIsCatalog reports whether a tab is one of the three shelves that can be
// browsed as cover cards.
func tabIsCatalog(t tab) bool {
	return t == tabAlbums || t == tabPlaylists || t == tabArtists
}

func (m Model) tabIsCatalog() bool { return tabIsCatalog(m.tab) }

// isApple reports whether the active tab needs the catalogue.
func (m Model) tabIsApple() bool {
	return tabs[m.tab].apple != nil
}

// tabRows is what the one list is showing. One function, so the cursor, the
// renderer and "play what is selected" can never disagree about the list.
//
// On the local tabs (queue, favourites, history) the filter applies in memory:
// there is nothing to search, and a filter that does not narrow the list would
// make the counter lie. Todo is the search manager's job and Apple refreshes
// its catalogue with the same text, so neither is filtered twice.
func (m Model) tabRows() []models.Song {
	rows := m.tabRowsUnfiltered()
	if m.search.term == "" || m.tab == tabAll || m.tabIsApple() {
		return rows
	}
	return filterSongs(rows, m.search.term)
}

// tabTotalLen is how many rows the tab would show without the local filter.
func (m Model) tabTotalLen() int { return len(m.tabRowsUnfiltered()) }

func filterSongs(rows []models.Song, term string) []models.Song {
	term = strings.ToLower(strings.TrimSpace(term))
	if term == "" {
		return rows
	}
	out := make([]models.Song, 0, len(rows))
	for _, s := range rows {
		if strings.Contains(strings.ToLower(s.Title), term) ||
			strings.Contains(strings.ToLower(s.Artist), term) ||
			strings.Contains(strings.ToLower(s.Album), term) {
			out = append(out, s)
		}
	}
	return out
}

// resultSection is one labelled block in the Todo list. The flat cursor walks
// only the items; the headings are rendered between them.
type resultSection struct {
	name  string
	items []models.Song
}

// appleSectionsEnabled reports whether Todo should show Apple's grouped
// results. A /prefix or a non-Apple source restriction wins.
func (m Model) appleSectionsEnabled() bool {
	if m.tab != tabAll || m.search.term == "" {
		return false
	}
	if m.appleOK == nil || !m.appleOK() {
		return false
	}
	want := m.activeSource()
	return want == "" || want == search.SourceApple
}

func (m Model) appleSectionTotal() int {
	g := m.apple.groups
	songs := m.search.bySource[search.SourceApple]
	if len(songs) == 0 {
		songs = g.Songs
	}
	return len(g.Albums) + len(g.Artists) + len(g.Playlists) + len(songs)
}

// todoSections is the one ordered list Todo renders and tabRows flattens.
func (m Model) todoSections() []resultSection {
	apple := m.appleSectionsEnabled()
	out := make([]resultSection, 0, 8)
	if apple {
		g := m.apple.groups
		add := func(name string, items []models.Song) {
			if len(items) > 0 {
				out = append(out, resultSection{name: name, items: items})
			}
		}
		add("Discos", g.Albums)
		add("Artistas", g.Artists)
		add("Playlists", g.Playlists)
		songs := m.search.bySource[search.SourceApple]
		if len(songs) == 0 {
			songs = g.Songs
		}
		add("Canciones", songs)
	}
	for _, g := range m.search.groups() {
		if apple && g.Name == search.SourceApple {
			continue
		}
		out = append(out, resultSection{name: groupLabel(g.Name), items: g.Items})
	}
	return out
}

// artistRows is the flat list of an opened artist page: top songs first, then
// albums. The single cursor walks this slice.
func (m Model) artistRows() []models.Song {
	if m.apple.artist == nil {
		return nil
	}
	out := make([]models.Song, 0, len(m.apple.artistPage.Songs)+len(m.apple.artistPage.Albums))
	out = append(out, m.apple.artistPage.Songs...)
	out = append(out, m.apple.artistPage.Albums...)
	return out
}

func (m Model) artistSections() []resultSection {
	if m.apple.artist == nil {
		return nil
	}
	out := make([]resultSection, 0, 2)
	if len(m.apple.artistPage.Songs) > 0 {
		out = append(out, resultSection{name: "Temas", items: m.apple.artistPage.Songs})
	}
	if len(m.apple.artistPage.Albums) > 0 {
		out = append(out, resultSection{name: "Discos", items: m.apple.artistPage.Albums})
	}
	return out
}

// artistHeader shows the genre when there is one: two artists can share a name
// and this is the only disambiguation the data gives us.
func (m Model) artistHeader() string {
	name := m.apple.artistPage.Name
	if name == "" && m.apple.artist != nil {
		name = m.apple.artist.Title
	}
	genre := ""
	if len(m.apple.artistPage.Genres) > 0 {
		genre = m.apple.artistPage.Genres[0]
	} else if m.apple.artist != nil {
		genre = m.apple.artist.Artist
	}
	label := name
	if genre != "" {
		label += " · " + genre
	}
	n := len(m.apple.artistPage.Albums)
	return fmt.Sprintf("◂ %s · %d disco%s", label, n, plural(n))
}

// tabRowsUnfiltered is the complete list behind the active tab.
func (m Model) tabRowsUnfiltered() []models.Song {
	if m.apple.open != nil && (m.tabIsApple() || m.tab == tabAll) {
		// An opened album or playlist replaces the shelf until esc.
		return m.apple.tracks
	}
	switch m.tab {
	case tabSongs:
		return m.apple.groups.Songs
	case tabAlbums:
		return m.apple.groups.Albums
	case tabArtists:
		return m.apple.groups.Artists
	case tabPlaylists:
		return m.apple.groups.Playlists
	case tabLiked:
		return m.apple.groups.Liked
	case tabNew:
		return m.apple.groups.New
	case tabQueue:
		out := make([]models.Song, 0, m.queue.Len())
		for _, it := range m.queue.Items() {
			out = append(out, it.Song)
		}
		return out
	case tabFavorites:
		if m.favs == nil {
			return nil
		}
		return m.favs.Songs()
	case tabHistory:
		if m.hist == nil {
			return nil
		}
		return m.hist.Songs()
	}
	// tabAll: the ordered sections, flattened. The cursor and the renderer
	// both read this, so headings cannot make them disagree.
	var out []models.Song
	for _, sec := range m.todoSections() {
		out = append(out, sec.items...)
	}
	return out
}

// tabCursor is the cursor of the active list. The queue tab keeps its own
// position in the queue, so switching tabs does not move the playing track.
func (m Model) tabCursor() int {
	if m.tab == tabQueue {
		return m.queue.Cursor()
	}
	return m.tabPos
}

// tabListLen is how many rows the active tab holds, without building them.
func (m Model) tabListLen() int { return len(m.tabRows()) }

func (m *Model) setTabCursor(n int) {
	if m.tab == tabQueue {
		return // the queue cursor belongs to playback, not to browsing
	}
	m.tabPos = n
}

func (m Model) selectedTabSong() *models.Song {
	rows := m.tabRows()
	c := m.tabCursor()
	if c < 0 || c >= len(rows) {
		return nil
	}
	s := rows[c]
	return &s
}

// scopeAlias is the search restriction the active tab implies. Only "Todo"
// searches every source; the Apple shelves are not a source filter but a
// separate shelf, and the other tabs do not search at all.
func (m Model) tabScope() string {
	if m.tab == tabAll {
		return ""
	}
	return "apple"
}

// switchTab moves the one pane to another tab and loads what it needs.
func (m *Model) switchTab(to tab) tea.Cmd {
	if to == m.tab {
		return nil
	}
	m.tab = to
	m.tabPos = 0
	if !tabIsCatalog(to) {
		m.grid = false
	}
	m.apple.open = nil
	m.apple.tracks = nil
	m.notice = notice{}

	// The filter is shared by every tab: it is the same box at the top.
	m.search.restrict = m.tabScope()

	if m.tabIsApple() {
		if m.appleOK == nil || !m.appleOK() {
			m.notice = appleConnectNotice(m.keys.Apple.key + " to sign in")
			return nil
		}
		return m.refreshApple(m.search.term)
	}
	if m.tab == tabAll {
		if m.search.term != "" {
			return m.triggerSearch()
		}
		return nil
	}
	return nil
}

// tabByDigit maps "1".."9","0" to a tab.
func tabByDigit(key string) (tab, bool) {
	for i, spec := range tabs {
		if spec.digit == key {
			return tab(i), true
		}
	}
	return 0, false
}

// ── render ──────────────────────────────────────────────────────────────────

// renderFilter is the one text box: a catalogue search on the Todo tab, and a
// filter over what is already loaded on every other. Same box, same caret —
// only what Enter does with it changes.
func (m Model) renderFilter(w int) string { return m.renderSearch() }

// searchCounter is the right-hand side of the filter row. It always reports
// what is actually visible: the live search totals on Todo, "N de M" when a
// local tab is filtered, and the catalogue size on the Apple shelves.
func (m Model) searchCounter() string {
	switch {
	case m.apple.open != nil && (m.tab == tabAll || m.tabIsApple()):
		if n := len(m.apple.tracks); n > 0 {
			return m.styles.Dimmed.Render(fmt.Sprintf("%d tema%s", n, plural(n)))
		}
		return ""

	case m.tabIsApple():
		if n := m.tabListLen(); n > 0 {
			return m.styles.Dimmed.Render(fmt.Sprintf("%d tema%s", n, plural(n)))
		}
		return ""

	case m.tab != tabAll:
		visible, total := m.tabListLen(), m.tabTotalLen()
		if visible == 0 && total == 0 {
			return ""
		}
		if m.search.term != "" && visible != total {
			return m.styles.Dimmed.Render(fmt.Sprintf("%d de %d", visible, total))
		}
		return m.styles.Dimmed.Render(fmt.Sprintf("%d tema%s", visible, plural(visible)))
	}

	// Todo: the live state of the source fan-out.
	if fails := m.search.failuresList(); len(fails) > 0 && !m.search.running {
		name := sourceAlias(fails[0].Source)
		if len(fails) > 1 {
			name = fmt.Sprintf("%d fuentes", len(fails))
		}
		return m.styles.Error.Render("✕ " + name + " · r reintentar")
	}
	if m.search.running {
		if line := m.sourceStatusLine(); line != "" {
			return line
		}
	}
	if n := m.todoResultCount(); n > 0 {
		groups := m.todoSourceCount()
		return m.styles.Dimmed.Render(fmt.Sprintf("%d resultado%s · %d fuente%s",
			n, plural(n), groups, plural(groups)))
	}
	return ""
}

func (m Model) todoResultCount() int {
	if m.appleSectionsEnabled() {
		return len(m.tabRowsUnfiltered())
	}
	return m.search.total()
}

func (m Model) todoSourceCount() int {
	if !m.appleSectionsEnabled() {
		return len(m.search.groups())
	}
	n := 0
	if m.appleSectionTotal() > 0 {
		n++
	}
	for _, g := range m.search.groups() {
		if g.Name != search.SourceApple {
			n++
		}
	}
	return n
}

// sourceStatusLine is the live per-source state shown on the counter while the
// fan-out runs: "apple ⋯ · youtube ✓ 4 · radio ✕". It uses only the existing
// dimmed/error styles, and the canonical source order so the line does not
// jump around as answers arrive.
func (m Model) sourceStatusLine() string {
	names := m.sourceStatusOrder()
	if len(names) == 0 {
		return ""
	}
	parts := make([]string, 0, len(names))
	for _, name := range names {
		alias := sourceAlias(name)
		appleGrouped := name == search.SourceApple && m.appleSectionsEnabled()
		switch {
		case m.search.pending[name], appleGrouped && m.apple.loading:
			parts = append(parts, m.styles.Dimmed.Render(alias+" ⋯"))
		case m.search.failures[name] != nil:
			parts = append(parts, m.styles.Error.Render(alias+" ✕"))
		case appleGrouped:
			parts = append(parts, m.styles.Dimmed.Render(
				fmt.Sprintf("%s ✓ %d", alias, m.appleSectionTotal())))
		default:
			n := len(m.search.bySource[name])
			parts = append(parts, m.styles.Dimmed.Render(fmt.Sprintf("%s ✓ %d", alias, n)))
		}
	}
	return strings.Join(parts, m.styles.Dimmed.Render(" · "))
}

// sourceStatusOrder lists the sources of the current search in display order.
func (m Model) sourceStatusOrder() []string {
	active := m.activeSourceNames()
	if len(active) == 0 {
		return nil
	}
	want := make(map[string]bool, len(active))
	for _, name := range active {
		want[name] = true
	}
	out := make([]string, 0, len(active))
	for _, name := range search.SourceOrder() {
		if want[name] {
			out = append(out, name)
			delete(want, name)
		}
	}
	// A configured source the catalogue does not know still gets a state.
	for _, name := range active {
		if want[name] {
			out = append(out, name)
			delete(want, name)
		}
	}
	return out
}

// renderTabBar is the row of tabs. The active one carries the accent; the rest
// are dimmed but fully readable, because a tab you cannot read is a tab you do
// not know exists.
func (m Model) renderTabBar(w int) string {
	// Narrow terminal: the full bar cannot fit and a half-drawn one is noise.
	// Show where you are and how much is left, which is the same information.
	if w < 56 {
		active := tabs[m.tab]
		return truncate(m.styles.ChipActive.Render(" ← "+active.label+" → ")+
			m.styles.Dimmed.Render(fmt.Sprintf("%d/%d", int(m.tab)+1, int(tabCount))), w)
	}
	var b strings.Builder
	for i, spec := range tabs {
		label := spec.digit + " " + spec.label
		if tab(i) == m.tab {
			b.WriteString(m.styles.ChipActive.Render(" " + label + " "))
			continue
		}
		b.WriteString(m.styles.Dimmed.Render(" " + label))
	}
	if m.tabIsApple() && m.apple.loading {
		b.WriteString(m.styles.Dimmed.Render(" loading…"))
	}
	return truncateWidth(b.String(), w)
}

// renderTabContent draws the one list: an opened collection's header when there
// is one, then the rows.
func (m Model) renderTabContent(w, h int) string {
	// Modal overlays (help, details, the library scanner, playlists) cover the
	// list. Everything that is just another list is a tab instead.
	if m.panel != PanelNone {
		return m.renderOverlay(w, h)
	}
	// The empty Todo tab is the landing screen, not a blank list: first-run
	// guidance when nothing plays, the hero when something does.
	if m.tab == tabAll && m.search.term == "" && len(m.tabRows()) == 0 {
		if m.nowPlaying() {
			return m.renderWelcomePlaying(w, h)
		}
		return m.renderWelcome(w, h)
	}
	// An opened collection takes over Todo too, not only the Apple tabs.
	if m.apple.open != nil && (m.tabIsApple() || m.tab == tabAll) {
		header := m.styles.PanelTitle.Render(truncate(
			fmt.Sprintf("◂ %s · %d tracks · esc vuelve", m.apple.open.DisplayTitle(), len(m.apple.tracks)), w)) + "\n"
		return header + m.renderRows(w, maxInt(h-1, 1), m.apple.tracks, m.tabPos)
	}
	if m.apple.artist != nil {
		return m.renderAppleArtist(w, h)
	}
	if m.tab == tabAll {
		return m.renderSearchBody(w, h)
	}
	if m.tab == tabQueue {
		return m.renderQueueBody(w, h)
	}
	if m.grid && m.tabIsCatalog() && m.apple.open == nil {
		return m.renderCoverGrid(w, h)
	}
	return m.renderRows(w, h, m.tabRows(), m.tabCursor())
}

// renderOverlay draws the modal panel that is open, at the content size.
//
// Panels take (w,h) and return a block, so the shell can hand them the content
// rectangle and keep the tab bar, the player and the footer in place.
func (m Model) renderOverlay(w, h int) string {
	inner := m
	inner.width = w
	switch m.panel {
	case PanelPlaylists:
		return inner.renderPlaylistsPanel(w, h)
	case PanelLibrary:
		return inner.renderLibraryPanel(w, h)
	case PanelDetails:
		return inner.renderDetailsPanel(w, h)
	case PanelHelp:
		return inner.renderHelpPanel(w, h)
	case PanelSources:
		return inner.renderSourcesPanel(w, h)
	case PanelEQ:
		return inner.renderEQPanel(w, h)
	}
	return m.renderRows(w, h, m.tabRows(), m.tabCursor())
}

// renderRows is the list. It scrolls to keep the cursor visible and marks the
// selected row, which is the only "where am I" the single pane needs.
func (m Model) renderRows(w, h int, songs []models.Song, cursor int) string {
	if len(songs) == 0 {
		return m.emptyState(w)
	}
	if cursor < 0 {
		cursor = 0
	}
	if cursor >= len(songs) {
		cursor = len(songs) - 1
	}
	if h < 1 {
		h = 1
	}
	start := 0
	if cursor >= h {
		start = cursor - h + 1
	}
	end := start + h
	if end > len(songs) {
		end = len(songs)
	}

	playing := ""
	if st := playerStatus(m); st.Title != "" {
		playing = st.Title + "|" + st.Artist
	}

	var b strings.Builder
	for i := start; i < end; i++ {
		s := songs[i]
		mark := "  "
		style := m.styles.Item
		if i == cursor && m.focus == FocusList {
			mark = m.styles.CursorMark.Render("▸ ")
			style = m.styles.Selected
		}
		meta := s.Artist
		switch {
		case s.Kind == "song" && s.Album != "":
			meta = s.Artist + " · " + s.Album
		case (s.Kind == "playlist" || s.Kind == "album") && s.TrackCount > 0:
			meta = fmt.Sprintf("%d temas", s.TrackCount)
		case s.Kind == "artist":
			meta = s.Genre
		}
		badge := ""
		switch {
		case s.Kind == "album":
			badge = m.styles.Source.Render(" ◈")
		case s.Kind == "playlist":
			badge = m.styles.Source.Render(" ≡")
		case s.Kind == "artist":
			badge = m.styles.Source.Render(" ☺")
		case s.Duration > 0:
			badge = m.styles.Source.Render(" " + durationClock(s.Duration))
		}
		if playing == s.Title+"|"+s.Artist {
			mark = m.styles.CursorMark.Render("♪ ")
		}
		titleW := w - lipglossWidth(mark) - lipglossWidth(badge) - lipglossWidth(meta) - 3
		if titleW < 8 {
			titleW = 8
		}
		line := style.Render(mark + truncate(s.DisplayTitle(), titleW))
		if badge != "" {
			line += " " + badge
		}
		if meta != "" {
			line += m.styles.Source.Render(" " + truncate(meta, maxInt(0, w-lipglossWidth(line)-1)))
		}
		b.WriteString(truncateWidth(line, w))
		b.WriteString("\n")
	}
	return b.String()
}

// emptyState says what the tab is waiting for instead of showing a blank box.
func (m Model) emptyState(w int) string {
	msg := "nada por acá"
	switch {
	case m.tab == tabAll && m.search.term == "":
		msg = "escribí para buscar en YouTube, radio y tu biblioteca"
	case m.tab == tabAll:
		msg = "sin resultados"
	case m.tabIsApple() && (m.appleOK == nil || !m.appleOK()):
		msg = "Apple Music sin conectar · " + m.keys.Apple.key + " para iniciar sesión"
	case m.tab == tabPlaylists:
		msg = "no hay playlists en tu biblioteca · " + m.keys.Apple.key + " reconectar"
	case m.tab == tabAlbums:
		msg = "no hay álbumes en tu biblioteca · " + m.keys.Apple.key + " reconectar"
	case m.tab == tabQueue:
		msg = "la cola está vacía · enter en cualquier tema para agregarlo"
	}
	return m.styles.Dimmed.Render(truncate(" "+msg, w))
}

// jumpToAlbum opens the Albums shelf filtered by the selected row's album, or
// the playing track's when the selected row has none. It changes the tab and
// the filter without any new endpoint.
func (m *Model) jumpToAlbum() tea.Cmd {
	album := m.jumpField(func(s models.Song) string { return s.Album })
	if album == "" {
		m.notice = infoNotice("ese tema no tiene álbum", "probá con otro tema", "")
		return nil
	}
	return m.openFilteredAppleTab(tabAlbums, album)
}

// jumpToArtist is the same jump for Artists. Artist rows keep the name in
// Title, not Artist, so that case is normalised here.
func (m *Model) jumpToArtist() tea.Cmd {
	artist := m.jumpField(artistOfSong)
	if artist == "" {
		m.notice = infoNotice("ese tema no tiene artista", "probá con otro tema", "")
		return nil
	}
	// Apple songs carry no artist id, so ctrl+y has to search by name. The
	// first exact artist is opened; homonyms get a notice.
	if m.appleArtist != nil && m.artistJumpIsApple() {
		return m.searchAppleArtist(artist)
	}
	return m.openFilteredAppleTab(tabArtists, artist)
}

func (m Model) artistJumpIsApple() bool {
	if sel := m.selectedTabSong(); sel != nil && artistOfSong(*sel) != "" {
		return sel.Source == models.SourceApple
	}
	return m.currentSong().Source == models.SourceApple
}

// openFilteredAppleTab switches to an Apple shelf with the filter set. It also
// handles pressing the jump while already on that tab: switchTab refuses to
// reload the current tab, but the filter and the list must still follow.
func (m *Model) openFilteredAppleTab(target tab, term string) tea.Cmd {
	m.search.source = ""
	m.search.query = term
	m.search.term = term
	if m.tab != target {
		return m.switchTab(target)
	}

	m.tabPos = 0
	m.apple.open = nil
	m.apple.tracks = nil
	m.search.restrict = m.tabScope()
	if m.appleOK == nil || !m.appleOK() {
		m.notice = appleConnectNotice(m.keys.Apple.key + " to sign in")
		return nil
	}
	return m.refreshApple(term)
}

func artistOfSong(s models.Song) string {
	if s.Kind == "artist" {
		return s.Title
	}
	return s.Artist
}

// jumpField prefers the selected row and falls back to the playing track.
func (m Model) jumpField(field func(models.Song) string) string {
	if sel := m.selectedTabSong(); sel != nil {
		if v := strings.TrimSpace(field(*sel)); v != "" {
			return v
		}
	}
	if cur := m.currentSong(); !cur.Missing() {
		return strings.TrimSpace(field(cur))
	}
	return ""
}

// activateArtistRow is enter inside an open artist page: an album opens its
// tracks, a top song plays with the same loose-result policy as elsewhere.
func (m *Model) activateArtistRow() tea.Cmd {
	rows := m.artistRows()
	if m.apple.artistPos < 0 || m.apple.artistPos >= len(rows) {
		return nil
	}
	song := rows[m.apple.artistPos]
	if song.Kind == "album" {
		return m.openAppleCollection(song)
	}
	m.playToken++
	m.queue.AddUnique(song)
	m.setQueueCursorTo(song)
	return tea.Batch(m.resolveAndPlay(song), m.autoplayCmd())
}

// activateTab is enter: play the song, open the collection, or dive into an
// artist with a search for their name.
func (m *Model) activateTab() tea.Cmd {
	song := m.selectedTabSong()
	if song == nil {
		return nil
	}
	switch song.Kind {
	case "album", "playlist":
		return m.openAppleCollection(*song)
	case "artist":
		if song.Source == models.SourceApple && m.appleArtist != nil {
			return m.openAppleArtist(*song)
		}
		return m.jumpToArtist()
	}
	// Inside an opened Apple album or playlist, enter means "play this
	// collection from here", not "append one more loose track".
	if m.apple.open != nil && (m.tabIsApple() || m.tab == tabAll) {
		if len(m.apple.tracks) > 0 {
			return m.playCollection(*song, m.apple.tracks, m.tabPos)
		}
	}
	m.playToken++
	m.queue.AddUnique(*song)
	m.setQueueCursorTo(*song)
	return tea.Batch(m.resolveAndPlay(*song), m.autoplayCmd())
}
