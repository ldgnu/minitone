package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/queue"
	"github.com/ldgnu/minitone/internal/search"
)

// The Welcome and idle-while-playing bodies. The empty Todo tab used to be a
// single line above half a screen of blank rows; both now use the body they
// are given: first-run guidance and the state of every source, or — once
// something is playing — a hero with the cover and what comes next.
//
// Nothing here invents data. A source that is not wired says so, the library
// reports its real count (or that it needs a scan), and the "seguir
// escuchando" list comes from the persisted history (falling back to the
// session queue). With neither, the section becomes the checklist of first
// actions instead of fake rows.

// nowPlaying reports whether the body should show the playing hero rather than
// the first-run welcome.
func (m Model) nowPlaying() bool {
	return playerStatus(m).Title != ""
}

// renderWelcome fills the empty Todo tab. The full layout needs height for the
// nine-row panels; below that it degrades to state + actions, never to a blank
// body.
func (m Model) renderWelcome(w, h int) string {
	switch {
	case w < 56:
		return m.renderWelcomeNarrow(w, h)
	case m.compact() || h < 17:
		return m.renderWelcomeCompact(w, h)
	default:
		return m.renderWelcomeFull(w, h)
	}
}

// renderWelcomeNarrow is the 40-column body: identity, then six lines that are
// all next actions, because there is no room to explain anything else.
func (m Model) renderWelcomeNarrow(w, h int) string {
	lines := []string{
		m.styles.Title.Render(" minitone"),
		m.styles.Dimmed.Render(truncate(" buscá y reproducí", w)),
		m.styles.Dimmed.Render(" escribí para buscar"),
		" " + m.keyLine("/youtube", "term"),
		" " + m.keyLine(m.keys.Enter.key, "reproduce"),
		" " + m.keyLine(m.keys.Enqueue.key, "agrega a la cola"),
		" " + m.keyLine(m.keys.HelpKey.key, "ayuda"),
		" " + m.keyLine(m.keys.Queue.key, "cola"),
	}
	return padBlockLines(lines, h)
}

// renderWelcomeCompact is the 64-column body: two hero rows, the state of up to
// four sources and the remaining rows for the most useful actions.
func (m Model) renderWelcomeCompact(w, h int) string {
	lines := []string{
		m.styles.Title.Render(" minitone"),
		m.styles.Dimmed.Render(truncate(" buscá y reproducí · youtube · radio · navidrome · local", w)),
	}
	for _, s := range m.sourcePanelLines(4) {
		lines = append(lines, " "+s)
	}
	actions := []string{
		m.styles.Dimmed.Render("escribí para buscar"),
		m.keyLine("/youtube", "lofi"),
		m.keyLine(m.keys.Queue.key, "cola"),
		m.keyLine(m.keys.Player.key, "player grande"),
		m.keyLine(m.keys.HelpKey.key, "ayuda"),
		m.keyLine(m.keys.Theme.key, "tema"),
	}
	for _, a := range actions {
		if len(lines) >= h {
			break
		}
		lines = append(lines, " "+a)
	}
	return padBlockLines(lines, h)
}

// renderWelcomeFull is the 100-column body: blank, hero, blank, three 32×9
// panels (98 cells plus the two gutters), blank and the resume/setup section.
func (m Model) renderWelcomeFull(w, h int) string {
	content := w - 2
	if content < 3 {
		content = 3
	}
	base := (content - 2) / 3
	rem := (content - 2) % 3
	widths := [3]int{base, base, base}
	for i := 0; i < rem; i++ {
		widths[i]++
	}

	boxes := [3][]string{
		m.welcomeBoxLines("empezar", m.startPanelLines(), widths[0], 9),
		m.welcomeBoxLines("tus fuentes", m.sourcePanelLines(7), widths[1], 9),
		m.welcomeBoxLines("atajos", m.shortcutPanelLines(), widths[2], 9),
	}

	lines := []string{
		"",
		m.styles.Title.Render(" minitone"),
		m.styles.Dimmed.Render(truncate(" buscá y reproducí · youtube · radio · navidrome · local", w)),
		"",
	}
	for row := 0; row < 9; row++ {
		var b strings.Builder
		b.WriteString(" ")
		for i := 0; i < 3; i++ {
			if i > 0 {
				b.WriteString(" ")
			}
			b.WriteString(lineAt(boxes[i], row))
		}
		b.WriteString(" ")
		lines = append(lines, b.String())
	}

	// The fourth block: what you were listening to, or the first steps.
	if len(lines) < h {
		lines = append(lines, "")
	}
	title, rows := m.resumeSection(h)
	if len(lines) < h {
		lines = append(lines, " "+m.styles.PanelTitle.Render(title))
	}
	for _, row := range rows {
		if len(lines) >= h-1 { // keep the last row for the action hint
			break
		}
		lines = append(lines, row)
	}
	if len(lines) < h {
		lines = append(lines, m.styles.Dimmed.Render(" enter reproduce · "+
			m.keys.Enqueue.key+" agrega · "+m.keys.HelpKey.key+" ayuda"))
	}
	return padBlockLines(lines, h)
}

// welcomeBoxLines draws a focused bordered panel (welcome and the library's
// active column).
func (m Model) welcomeBoxLines(title string, body []string, w, h int) []string {
	return m.panelBoxLines(title, body, w, h, true)
}

// panelBoxLines draws a bordered panel exactly w×h: rounded border, the title
// in the top rule and the body clipped/padded to the interior. No new colours:
// the rule uses Dimmed, the focused title PanelTitle and the rest Header.
func (m Model) panelBoxLines(title string, body []string, w, h int, focused bool) []string {
	if w < 4 || h < 3 {
		out := make([]string, h)
		for i := range out {
			out[i] = padCells(lineAt(body, i), w)
		}
		return out
	}
	innerW, innerH := w-2, h-2
	label := truncate(title, maxInt(0, innerW-4))
	rule := innerW - 3 - lipgloss.Width(label) // "─ " + label + " "
	if rule < 0 {
		rule = 0
	}

	titleStyle := m.styles.Header
	if focused {
		titleStyle = m.styles.PanelTitle
	}
	out := make([]string, 0, h)
	out = append(out, m.styles.Dimmed.Render("╭─ ")+
		titleStyle.Render(label)+
		m.styles.Dimmed.Render(" "+strings.Repeat("─", rule)+"╮"))
	for i := 0; i < innerH; i++ {
		out = append(out, m.styles.Dimmed.Render("│")+
			padCells(" "+lineAt(body, i), innerW)+
			m.styles.Dimmed.Render("│"))
	}
	out = append(out, m.styles.Dimmed.Render("╰"+strings.Repeat("─", innerW)+"╯"))
	return out
}

// keyLine is a shortcut plus what it does, in the two colours the theme gives
// keys and secondary text.
func (m Model) keyLine(key, label string) string {
	return m.styles.HintKey.Render(key) + m.styles.Dimmed.Render(" "+label)
}

// startPanelLines is the "empezar" panel: one sentence and the six keys that
// turn the empty screen into playback.
func (m Model) startPanelLines() []string {
	return []string{
		m.styles.Dimmed.Render("escribí un tema o artista"),
		m.keyLine("/youtube", "lofi"),
		m.keyLine("/radio", "jazz"),
		m.keyLine("/local", "flac"),
		m.keyLine(m.keys.Enter.key, "reproduce"),
		m.keyLine(m.keys.Enqueue.key, "agrega a la cola"),
		m.keyLine(m.keys.HelpKey.key, "ayuda completa"),
	}
}

// sourcePanelLines lists the real state of every source, problems first. The
// list is capped at max and completed with the next scanning/player actions
// instead of blank interior rows.
func (m Model) sourcePanelLines(max int) []string {
	lines := make([]string, 0, max)
	add := func(s string) {
		if len(lines) < max {
			lines = append(lines, s)
		}
	}

	if m.mpvMissing {
		add(m.styles.Error.Render("✕ ") + m.styles.Dimmed.Render("mpv · instalá mpv"))
	}
	if m.ytdlpMissing {
		add(m.styles.Error.Render("✕ ") + m.styles.Dimmed.Render("yt-dlp · instalá yt-dlp"))
	}
	for _, name := range []string{
		search.SourceYouTube, search.SourceRadio, search.SourceNavidrome, search.SourceLibrary,
	} {
		add(m.sourcePanelLine(name))
	}
	if m.appleOK != nil {
		status := "listo"
		if !m.appleOK() {
			status = "ctrl+a conectar"
		}
		add(m.styles.Item.Render("apple") + m.styles.Dimmed.Render(" · "+status))
	}
	for _, a := range []struct{ key, label string }{
		{m.keys.Rescan.key, "rescanear biblioteca"},
		{m.keys.Player.key, "player grande"},
		{m.keys.HelpKey.key, "ayuda"},
	} {
		add(m.keyLine(a.key, a.label))
	}
	return lines
}

// sourcePanelLine is one source with its short name and current state.
func (m Model) sourcePanelLine(name string) string {
	alias := sourceAlias(name)
	status, ok := m.sourceStatus(name)
	if !ok {
		return m.styles.Error.Render("✕ ") + m.styles.Dimmed.Render(alias+" · "+status)
	}
	return m.styles.Item.Render(alias) + m.styles.Dimmed.Render(" · "+status)
}

// sourceStatus resolves what a source can do right now from the model's real
// state, never from a guess. ok means "ready"; a false value always carries the
// concrete action that fixes it.
func (m Model) sourceStatus(name string) (string, bool) {
	var src *search.Source
	for i := range m.sources {
		if m.sources[i].Name == name {
			src = &m.sources[i]
			break
		}
	}

	if name == search.SourceLibrary {
		if m.libraryScanner == nil {
			return "ctrl+s configurar", false
		}
		if m.libraryScanner.Scanning() {
			return "escaneando…", true
		}
		if len(m.libraryScanner.Dirs()) == 0 {
			return "ctrl+s configurar", false
		}
		n := m.libraryScanner.Len()
		if n == 0 {
			return "0 temas · ctrl+s", false
		}
		return fmt.Sprintf("%d temas", n), true
	}

	if src == nil {
		return "sin configurar", false
	}
	if !src.Enabled {
		if src.Hint != "" {
			return src.Hint, false
		}
		return "sin configurar", false
	}
	if name == search.SourceYouTube && m.ytdlpMissing {
		return "instalá yt-dlp", false
	}
	return "listo", true
}

// shortcutPanelLines is the "atajos" panel, generated from the real bindings so
// the panel cannot document a key that does not exist.
func (m Model) shortcutPanelLines() []string {
	return []string{
		m.keyLine(m.keys.HelpKey.key, "ayuda completa"),
		m.keyLine(m.keys.Help.key, "ayuda"),
		m.keyLine(m.keys.Player.key, "player grande"),
		m.keyLine(m.keys.Queue.key, "cola"),
		m.keyLine(m.keys.Theme.key, "tema"),
		m.keyLine(m.keys.Library.key, "biblioteca"),
		m.keyLine(m.keys.Apple.key, "apple music"),
	}
}

// resumeSection is the bottom block: recent listens when there are any, else
// the queue of this session, else the first-run checklist. It returns full
// lines (leading gutter included) so the caller only has to append them.
func (m Model) resumeSection(h int) (string, []string) {
	if m.hist != nil {
		items := m.hist.Items()
		if len(items) > 0 {
			out := make([]string, 0, len(items))
			for _, e := range items {
				out = append(out, " "+m.welcomeSongRow(e.Song, m.width-2))
			}
			return "seguir escuchando", out
		}
	}
	if m.queue != nil && m.queue.Len() > 0 {
		items := m.queue.Items()
		out := make([]string, 0, len(items))
		for _, it := range items {
			out = append(out, " "+m.welcomeSongRow(it.Song, m.width-2))
		}
		return "seguir escuchando", out
	}
	return "para empezar", []string{
		m.styles.Dimmed.Render(" escribí un tema y enter lo reproduce"),
		" " + m.keyLine("1", "Todo · 2–7 Apple · 8 Cola · 9 Favs"),
		" " + m.keyLine(m.keys.Enqueue.key, "agrega a la cola sin salir"),
		" " + m.keyLine(m.keys.Rescan.key, "escanea la biblioteca local"),
		" " + m.keyLine(m.keys.HelpKey.key, "abre la ayuda completa"),
	}
}

// welcomeSongRow is one secondary list row: title in the list colour, the
// artist in the dimmed one.
func (m Model) welcomeSongRow(song models.Song, w int) string {
	title := song.DisplayTitle()
	meta := song.Artist
	if meta == title {
		meta = ""
	}
	if metaW := lipgloss.Width(meta); metaW > w/2 {
		meta = truncate(meta, w/2)
	}
	titleW := w - lipgloss.Width(meta) - 3
	if titleW < 8 {
		titleW = 8
	}
	line := m.styles.Item.Render(truncate(title, titleW))
	if meta != "" {
		line += m.styles.Source.Render(" · " + meta)
	}
	return truncateWidth(line, w)
}

// ── playing idle (2.3A) ─────────────────────────────────────────────────────

// renderWelcomePlaying is the body while something plays and nobody is
// searching: the hero and what comes next.
func (m Model) renderWelcomePlaying(w, h int) string {
	if w >= 88 && h >= 14 {
		return m.renderPlayingHeroWide(w, h)
	}
	return m.renderPlayingHeroText(w, h)
}

// renderPlayingHeroWide puts a 20×8 braille cover beside the track info: title
// (H1) on body row 3, artist, album, source, volume and the queue length.
func (m Model) renderPlayingHeroWide(w, h int) string {
	content := w - 2
	coverW, coverH := 20, 8
	infoW := content - coverW - 2

	cover := strings.Split(m.coverArt(coverW, coverH), "\n")
	info := m.heroInfoLines(infoW, playerStatus(m))

	lines := []string{"", ""}
	for i := 0; i < coverH; i++ {
		lines = append(lines, " "+padCells(lineAt(cover, i), coverW)+"  "+
			padCells(lineAt(info, i), infoW)+" ")
	}

	lines = append(lines, " "+m.styles.PanelTitle.Render("a continuación"))
	upcoming := m.upcomingLines(8)
	if len(upcoming) == 0 {
		lines = append(lines, m.styles.Dimmed.Render(
			" no hay más en la cola · "+m.keys.Enqueue.key+" agrega desde una lista"))
	}
	for _, row := range upcoming {
		if len(lines) >= h-2 {
			break
		}
		lines = append(lines, " "+row)
	}
	if len(lines) < h {
		lines = append(lines, "")
	}
	if len(lines) < h {
		lines = append(lines, m.styles.Dimmed.Render(" enter reproduce · "+
			m.keys.Enqueue.key+" agrega · "+m.keys.Player.key+" player grande"))
	}
	if len(lines) < h {
		lines = append(lines, m.styles.Dimmed.Render(" "+
			m.keys.Queue.key+" cola · "+m.keys.HelpKey.key+" ayuda"))
	}
	return padBlockLines(lines, h)
}

// renderPlayingHeroText is the no-cover hero (W < 88 or a short body): title,
// artist, album/source, then what comes next.
func (m Model) renderPlayingHeroText(w, h int) string {
	st := playerStatus(m)
	song := m.currentSong()

	lead := 2
	if h < 12 {
		lead = 0
	}
	lines := make([]string, 0, h)
	for i := 0; i < lead && len(lines) < h; i++ {
		lines = append(lines, "")
	}

	meta := sourceLabel(song.Source)
	if st.Bitrate > 0 {
		meta += " · " + itoa(st.Bitrate) + "k"
	}
	if m.favs != nil && song.Title != "" && m.favs.Contains(song) {
		meta += " · ★"
	}

	lines = append(lines,
		m.styles.Title.Render(" "+truncate(st.Title, w-1)),
		m.styles.Item.Render(" "+truncate(st.Artist, w-1)),
		m.styles.Dimmed.Render(" "+truncate(st.Album, w-1)),
		m.styles.Dimmed.Render(" "+truncate(meta, w-1)),
		"",
		" "+m.styles.PanelTitle.Render("a continuación"),
	)

	upcoming := m.upcomingLines(6)
	if len(upcoming) == 0 {
		lines = append(lines, m.styles.Dimmed.Render(
			" no hay más en la cola · "+m.keys.Enqueue.key+" agrega"))
	}
	for _, row := range upcoming {
		if len(lines) >= h-1 {
			break
		}
		lines = append(lines, " "+row)
	}
	if len(lines) < h {
		lines = append(lines, m.styles.Dimmed.Render(" enter reproduce · "+
			m.keys.Enqueue.key+" agrega · "+m.keys.HelpKey.key+" ayuda"))
	}
	return padBlockLines(lines, h)
}

// heroInfoLines is the eight-row info column beside the cover: title, artist,
// album, provenance, breathing room, volume/modes and the queue length.
func (m Model) heroInfoLines(w int, st playStatus) []string {
	song := m.currentSong()

	meta := make([]string, 0, 3)
	if src := sourceLabel(song.Source); src != "" {
		meta = append(meta, src)
	}
	if st.Bitrate > 0 {
		meta = append(meta, itoa(st.Bitrate)+"k")
	}
	if m.favs != nil && song.Title != "" && m.favs.Contains(song) {
		meta = append(meta, "★")
	}

	vol := m.volume()
	modes := []string{"vol " + m.renderVolumeBar(minInt(w-6, 20)) + " " + itoa(vol) + "%"}
	if m.queue.Shuffle() {
		modes = append(modes, "⇄")
	}
	switch m.queue.Repeat() {
	case queue.RepeatAll:
		modes = append(modes, "↻ all")
	case queue.RepeatOne:
		modes = append(modes, "↻1")
	}

	return []string{
		m.styles.Title.Render(truncate(st.Title, w)),
		m.styles.Item.Render(truncate(st.Artist, w)),
		m.styles.Dimmed.Render(truncate(st.Album, w)),
		m.styles.Dimmed.Render(truncate(strings.Join(meta, " · "), w)),
		"",
		truncateWidth(m.styles.Dimmed.Render(strings.Join(modes, "  ")), w),
		m.styles.Dimmed.Render(truncate("cola · "+itoa(m.queue.Len())+" temas", w)),
		"",
	}
}

// upcomingLines is the queue after the current item, so "a continuación" never
// repeats the song already playing.
func (m Model) upcomingLines(max int) []string {
	if m.queue == nil {
		return nil
	}
	items := m.queue.Items()
	start := m.queue.Cursor() + 1
	if start < 0 {
		start = 0
	}
	if start > len(items) {
		start = len(items)
	}
	out := make([]string, 0, max)
	for i := start; i < len(items) && len(out) < max; i++ {
		out = append(out, m.welcomeSongRow(items[i].Song, m.width-2))
	}
	return out
}

// padBlockLines clips or pads a body block to exactly h rows.
func padBlockLines(lines []string, h int) string {
	if h <= 0 {
		return ""
	}
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}
