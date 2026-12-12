package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/player"
	"github.com/ldgnu/minitone/internal/queue"
	"github.com/ldgnu/minitone/internal/search"
	"github.com/ldgnu/minitone/internal/utils"
)

// Layout heights for the main screen, top to bottom: header, tabs, filter +
// counter, body (whatever is left), player and footer. The player is three
// rows — two on a compact terminal.
const (
	headerLines = 1
	tabLines    = 1
	searchLines = 1 // filter + result counter
	hintLines   = 1
	playerLines = 3 // 2 in compact mode
)

// compactWidth is below which secondary columns are dropped.
const (
	compactWidth  = 76
	compactHeight = 18
)

// compact reports whether the terminal is too small for the full layout.
func (m Model) compact() bool {
	return m.width < compactWidth || m.height < compactHeight
}

// View renders the whole screen in five stacked zones: header, tabs, filter,
// body (a list or a panel) and the persistent player, closed by the contextual
// footer. The player and the footer are never negotiated away: they are how the
// app tells you what it is doing and what you can do next.
func (m Model) View() string {
	w, h := m.width, m.height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}

	// Rows are claimed in priority order. The player bar and the hint line are
	// never negotiated away.
	playerH := playerLines
	if m.compact() {
		playerH = 2
	}
	if m.expanded() {
		// The big player is 11 rows and already contains its own spectrum;
		// nothing is drawn above it, so the body never shifts for a visualiser.
		playerH = bigPlayerLines
	}

	// header + tabs + filter are three fixed rows; the player takes its height
	// (three, two or eleven); the body keeps whatever is left.
	listH := h - headerLines - tabLines - searchLines - playerH - hintLines
	if listH < 1 {
		listH = 1
	}

	parts := []string{
		padBlock(m.renderHeader(), headerLines),
		padBlock(m.renderTabBar(w), tabLines),
		padBlock(m.renderFilter(w), searchLines),
		padBlock(m.renderTabContent(w, listH), listH),
		padBlock(m.renderPlayer(playerH), playerH),
		padBlock(m.renderHints(), hintLines),
	}

	// Final safety net: whatever the individual renderers produced, no line may
	// exceed the terminal width and no more lines than the terminal has may be
	// emitted. A narrow window must never wrap and destroy the layout.
	screen := clipBlock(lipgloss.JoinVertical(lipgloss.Left, parts...), w, h)

	// Help is a modal over the content, not another body: at 78x22 it covers
	// the filter and the list while the header, the player and the footer stay
	// visible. Small terminals and the expanded player keep the in-body
	// scrollable help instead: a 22-row modal cannot coexist with an 11-row
	// player on a 28-row screen.
	if m.panel == PanelHelp && !m.compact() && !m.expanded() {
		return m.overlayHelp(screen, w, h)
	}
	return screen
}

// padBlock trims a rendered zone to exactly h lines, padding with empty lines
// so the fixed grid keeps its rows even when the zone has little to say.
//
// A block built with a trailing newline ends with one empty element too many:
// it is dropped here instead of becoming a phantom row once JoinVertical adds
// its own separator.
func padBlock(s string, h int) string {
	if h <= 0 {
		return ""
	}
	lines := strings.Split(s, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

// clipBlock trims a rendered block to w columns and h rows.
func clipBlock(s string, w, h int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for i, line := range lines {
		lines[i] = truncateWidth(line, w)
	}
	return strings.Join(lines, "\n")
}

// ── header ──────────────────────────────────────────────────────────────────

// renderHeader is the brand plus a breadcrumb of where you are. The theme name
// used to live here; it is gone because ctrl+t already announces the change with
// okNotice, and the right-hand side is more useful as context.
func (m Model) renderHeader() string {
	brand := m.styles.Header.Render("♫ minitone")
	if m.favs != nil && m.favs.Len() > 0 {
		brand += m.styles.Dimmed.Render(fmt.Sprintf(" ★%d", m.favs.Len()))
	}

	segs := m.breadcrumb()
	if len(segs) == 0 {
		return fitTwo(brand, "", m.width)
	}

	// Room left for the trail once the brand and its separator are placed.
	room := m.width - lipgloss.Width(brand) - 3
	if room < 8 {
		return fitTwo(brand, "", m.width)
	}

	trail := m.renderTrail(segs)
	if lipgloss.Width(trail) > room {
		// Collapse to the current segment: an ancestor you cannot read is noise.
		trail = m.styles.Dimmed.Render("‹ ") +
			m.styles.Header.Render(truncate(segs[len(segs)-1], room-2))
	}
	return fitTwo(brand+m.styles.Dimmed.Render(" › ")+trail, "", m.width)
}

// breadcrumb is the trail, oldest first: where you are and, when there is one,
// the thing inside it.
func (m Model) breadcrumb() []string {
	switch m.panel {
	case PanelLibrary:
		return []string{"Biblioteca", m.libraryCrumb()}
	case PanelPlaylists:
		return []string{"Playlists"}
	case PanelDetails:
		return []string{"Detalles"}
	case PanelHelp:
		return []string{"Ayuda"}
	}
	if m.tab != tabAll {
		if m.tabIsApple() && m.apple.open != nil {
			return []string{tabs[m.tab].label, m.apple.open.DisplayTitle()}
		}
		return []string{tabs[m.tab].label}
	}
	if m.search.term != "" {
		return []string{tabs[m.tab].label, "“" + m.search.term + "”"}
	}
	return []string{tabs[m.tab].label}
}

// renderTrail joins the breadcrumb: ancestors dimmed, the current segment in
// the header colour.
func (m Model) renderTrail(segs []string) string {
	parts := make([]string, len(segs))
	for i, s := range segs {
		if i == len(segs)-1 {
			parts[i] = m.styles.Header.Render(s)
			continue
		}
		parts[i] = m.styles.Dimmed.Render(s)
	}
	return strings.Join(parts, m.styles.Dimmed.Render(" › "))
}

// libraryCrumb names the current library level for the breadcrumb.
func (m Model) libraryCrumb() string {
	switch m.lib.level {
	case libNames:
		if m.lib.cursor >= 0 && m.lib.cursor < len(m.lib.names) {
			return m.lib.names[m.lib.cursor]
		}
		return "—"
	case libTracks:
		return fmt.Sprintf("%d temas", len(m.lib.items))
	}
	if m.lib.cursor >= 0 && m.lib.cursor < len(m.lib.sections) {
		return m.lib.sections[m.lib.cursor].Name
	}
	return "Local"
}

// ── spinner ─────────────────────────────────────────────────────────────────

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (m Model) spinner() string {
	if len(spinnerFrames) == 0 {
		return ""
	}
	return spinnerFrames[m.spinnerFrame%len(spinnerFrames)]
}

// ── search box ──────────────────────────────────────────────────────────────

func (m Model) renderSearch() string {
	q := m.search.query

	prefix := "› "
	if m.focus == FocusList {
		prefix = "  "
	}
	if src := m.search.source; src != "" {
		// Show the friendly alias, not a truncated source name: "/local" and
		// "/libr" are confusing side by side with "/library".
		prefix = "/" + sourceAlias(src) + " "
	}

	cursor := "▌"
	if m.focus == FocusSearch {
		cursor = "█"
	}
	line := prefix + q + cursor

	// Keep the tail of the query visible when it does not fit.
	if lipgloss.Width(line) > m.width {
		runes := []rune(line)
		for len(runes) > 0 && lipgloss.Width(string(runes)) > m.width {
			runes = runes[1:]
		}
		line = string(runes)
	}

	style := m.styles.SearchBox
	if m.focus == FocusList {
		style = m.styles.SearchBoxDim
	}

	// Right side: what is actually visible (search totals, the local "N de M"
	// filter count, or the Apple shelf size). The counter is clipped as a
	// whole by fitTwo, which shortens the query instead of the number.
	if right := m.searchCounter(); right != "" {
		return fitTwo(style.Render(line), right, m.width)
	}
	return style.Width(m.width).Render(line)
}

// ── body (results or panel) ─────────────────────────────────────────────────

// ── player (always visible) ─────────────────────────────────────────────────

// renderPlayer draws the persistent bottom bar. It is a fixed grid: three rows
// (two on a compact terminal) in every state, so starting or stopping playback
// never reflows the list above.
//
//	P1  ▶ ★ Midnight City — M83                          1:42 / 4:04
//	P2  ███████████████████░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░
//	P3  vol ▮▮▮▮▮▯▯▯ 72%  ⇄  ↻1  queue 12  youtube
//
// With nothing playing P1 says so and P3 teaches the first move; P2 is still
// the (empty) progress track, because a hole would read as a missing row.
func (m Model) renderPlayer(height int) string {
	if m.expanded() {
		return m.renderPlayerPanel(m.width, height)
	}
	w := m.width
	if height <= 0 {
		return ""
	}

	var status player.Status
	if m.player != nil {
		status = m.player.Status()
	}
	video := m.player != nil && m.player.VideoPlaying()
	idle := !video && status.Song.Empty()

	// P1: state, title and clock on a single line. The title is clipped last,
	// so the clock never gets pushed out of the bar.
	first := ""
	switch {
	case video:
		title := m.player.VideoTitle()
		if title == "" {
			title = "video"
		}
		first = fitTwo(" 🎬 "+title, m.styles.Dimmed.Render("video mode"), w)
	case idle:
		first = m.styles.Dimmed.Render(truncate(" ■ nothing playing", w))
	default:
		first = m.playerTitleLine(w, status)
	}

	if height == 1 {
		return first
	}

	if height == 2 {
		// Compact: the progress bar shares the second row with the essentials.
		second := ""
		switch {
		case video:
			second = m.styles.Dimmed.Width(w).Render(truncateWidth(" "+m.compactMeta(w), w))
		case idle:
			second = m.playerIdleHint(w)
		default:
			second = m.playerCompactLine(w, status)
		}
		return first + "\n" + second
	}

	// P2 is the transport, P3 the status strip. A silent third row would let
	// the body drift up and down whenever playback starts; never allow it.
	second := ""
	if !video {
		second = m.playerProgressLine(w, status)
	}
	third := m.playerMetaLine(w)
	if idle {
		third = m.playerIdleHint(w)
	} else if video {
		third = m.styles.Dimmed.Width(w).Render(truncateWidth(" "+m.playerMeta(), w))
	}
	return first + "\n" + second + "\n" + third
}

// playerTitleLine is P1 while something is playing: state glyph, favourite
// star, title and artist on the left; position and duration on the right.
func (m Model) playerTitleLine(w int, status player.Status) string {
	song := m.currentSong()
	title := song.DisplayTitle()
	if title == "" {
		title = status.Song.Title
	}
	artist := song.Artist
	if artist == "" {
		artist = status.Song.Artist
	}

	star := ""
	if m.favs != nil && song.Title != "" && m.favs.Contains(song) {
		star = "★ "
	}

	right := "live"
	if status.Duration > 0 {
		right = fmt.Sprintf("%s / %s",
			utils.FormatDuration(int(status.Elapsed)),
			utils.FormatDuration(int(status.Duration)))
	}

	// One line, always: the state glyph and the star are fixed, the title owns
	// what the clock leaves, and the artist only gets the remainder.
	mark := m.styles.ProgressFilled.Render(" " + status.State.Icon() + " ")
	if star != "" {
		mark += m.styles.ProgressKnob.Render(star)
	}
	room := w - lipgloss.Width(right) - 2 - lipgloss.Width(mark)
	if room < 0 {
		room = 0
	}
	titleText := truncate(title, room)
	left := mark + m.styles.Player.Render(titleText)

	if artist != "" {
		rest := room - lipgloss.Width(titleText) - 3 // " — "
		if rest > 0 {
			left += m.styles.Dimmed.Render(" — " + truncate(artist, rest))
		}
	}
	return fitTwo(left, m.styles.Dimmed.Render(right), w)
}

// playerProgressLine is P2: one gutted, full-width track. It is drawn at zero
// too, so an idle bar still reads as a player instead of a blank band.
func (m Model) playerProgressLine(w int, status player.Status) string {
	if w < 6 {
		return ""
	}
	return " " + m.renderProgress(w-2, progressRatio(status)) + " "
}

// playerCompactLine is P2 on a compact terminal: progress plus volume and the
// essentials on the same row.
func (m Model) playerCompactLine(w int, status player.Status) string {
	meta := m.compactMeta(w)
	barW := w - lipgloss.Width(meta) - 3
	if barW < 8 {
		barW = 8
	}
	return fitTwo(" "+m.renderProgress(barW, progressRatio(status)),
		m.styles.Dimmed.Render(meta), w)
}

// playerMetaLine is P3, padded to the full width so it never leaves a ragged
// last row.
func (m Model) playerMetaLine(w int) string {
	return m.styles.Dimmed.Width(w).Render(truncateWidth(" "+m.playerMeta(), w))
}

// playerIdleHint fills the idle bar's last row with the first useful action.
func (m Model) playerIdleHint(w int) string {
	hint := "escribí para buscar · " + m.keys.HelpKey.key + " ayuda"
	return m.styles.Dimmed.Width(w).Render(truncateWidth(" "+hint, w))
}

// qualityString is the codec and bitrate the source told us about, in the
// player bar's compact form: "opus 130k", "aac 256k", "flac".
func qualityString(song models.Song) string {
	parts := make([]string, 0, 2)
	if song.Format != "" {
		parts = append(parts, song.Format)
	}
	if song.Bitrate > 0 {
		parts = append(parts, itoa(song.Bitrate)+"k")
	}
	return strings.Join(parts, " ")
}

// qualityMeta is source plus quality for contexts wide enough to name both.
func (m Model) qualityMeta() string {
	song := m.currentSong()
	src := sourceLabel(song.Source)
	q := qualityString(song)
	switch {
	case src != "" && q != "":
		return src + " · " + q
	case src != "":
		return src
	default:
		return q
	}
}

// playerMeta is the status strip: volume, shuffle, repeat, queue and the
// source plus quality. Two spaces separate the fields so a dense row still scans.
func (m Model) playerMeta() string {
	parts := m.playerMetaParts()
	if q := m.qualityMeta(); q != "" {
		parts = append(parts, q)
	}
	return strings.Join(parts, "  ")
}

// compactMeta is the compact status strip. The source is never shown at this
// width, only the codec/bitrate; the modes, the queue and finally the quality
// are dropped until the progress bar still has room. Volume and its percentage
// always stay.
func (m Model) compactMeta(w int) string {
	parts := m.playerMetaParts()
	if q := qualityString(m.currentSong()); q != "" {
		parts = append(parts, q)
	}
	for len(parts) > 1 && w-lipgloss.Width(strings.Join(parts, "  "))-3 < 8 {
		parts = append(parts[:1], parts[2:]...)
	}
	return strings.Join(parts, "  ")
}

// playerMetaParts is the ordered status list, minus the source.
func (m Model) playerMetaParts() []string {
	parts := []string{"vol " + m.renderVolumeBar(8) + " " + itoa(m.volume()) + "%"}
	if m.queue.Shuffle() {
		parts = append(parts, "⇄")
	}
	switch m.queue.Repeat() {
	case queue.RepeatAll:
		parts = append(parts, "↻ all")
	case queue.RepeatOne:
		parts = append(parts, "↻1")
	}
	return append(parts, "queue "+itoa(m.queue.Len()))
}

func (m Model) volume() int {
	if m.player != nil {
		return m.player.Volume()
	}
	return 70
}

func progressRatio(status player.Status) float64 {
	if status.Duration <= 0 {
		return 0
	}
	return status.Elapsed / status.Duration
}

func (m Model) renderProgress(w int, ratio float64) string {
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	filled := int(ratio * float64(w))
	if filled > w {
		filled = w
	}
	if filled < 0 {
		filled = 0
	}

	if filled > 0 && m.player != nil && m.player.Status().State == player.StatePlaying {
		// A knob makes the position obvious without any animation.
		return m.styles.ProgressFilled.Render(strings.Repeat("█", filled-1)) +
			m.styles.ProgressKnob.Render("█") +
			m.styles.ProgressEmpty.Render(strings.Repeat("░", w-filled))
	}
	return m.styles.ProgressFilled.Render(strings.Repeat("█", filled)) +
		m.styles.ProgressEmpty.Render(strings.Repeat("░", w-filled))
}

// renderVolumeBar is a tiny 8-cell volume meter.
func (m Model) renderVolumeBar(w int) string {
	if w < 4 {
		w = 4
	}
	vol := 70
	if m.player != nil {
		vol = m.player.Volume()
	}
	filled := vol * w / 100
	if filled > w {
		filled = w
	}
	if filled < 0 {
		filled = 0
	}
	return m.styles.VolumeOn.Render(strings.Repeat("▮", filled)) +
		m.styles.VolumeOff.Render(strings.Repeat("▯", w-filled))
}

// ── hints / notices ─────────────────────────────────────────────────────────

// renderHints shows either the active notice (with its action) or the most
// relevant shortcuts for the current view. Never the full key list: the footer
// follows the focus and drops hints as the terminal narrows.
func (m Model) renderHints() string {
	if m.confirm.active(time.Now()) {
		return m.renderConfirm()
	}
	if m.notice.active() {
		return m.renderNotice()
	}
	hints := m.hintsFor()
	if max := maxHints(m.width); len(hints) > max {
		hints = hints[:max]
	}

	// Hints are whole units: a hint either fits or is dropped. Cutting one in
	// half ("esc sali") is worse than showing one fewer, because the footer is
	// the only place the keys are explained.
	sep := m.styles.Dimmed.Render(" · ")
	line := " "
	used := 1
	count := 0
	for _, h := range hints {
		part := m.styles.HintKey.Render(h.key) + " " + m.styles.HintText.Render(h.label)
		need := lipgloss.Width(part)
		if count > 0 {
			need += 3 // " · "
		}
		if used+need > m.width {
			break
		}
		if count > 0 {
			line += sep
			used += 3
		}
		line += part
		used += lipgloss.Width(part)
		count++
	}
	if count == 0 {
		return m.styles.Dimmed.Width(m.width).Render("")
	}
	return m.styles.Dimmed.Width(m.width).Render(line)
}

// renderConfirm is the inline destructive confirmation. It replaces the hints
// while armed, exactly like a notice, and spells out the key that executes it.
func (m Model) renderConfirm() string {
	line := fmt.Sprintf("! %s · %s de nuevo · esc cancela", m.confirm.text, m.confirm.key)
	return m.styles.NoticeWarn.Width(m.width).Render(
		truncateWidth(" "+truncate(line, m.width-1), m.width))
}

// maxHints is how many hints fit at a given width: fewer cells, fewer hints.
func maxHints(w int) int {
	switch {
	case w >= compactWidth:
		return 6
	case w >= 56:
		return 4
	default:
		return 3
	}
}

func (m Model) renderNotice() string {
	style := m.styles.Notice
	icon := "·"
	switch m.notice.kind {
	case noticeWarn:
		style = m.styles.NoticeWarn
		icon = "!"
	case noticeError:
		style = m.styles.NoticeError
		icon = "✗"
	}

	detail := m.notice.detail
	if detail == "" {
		detail = m.notice.action
	}
	left := fmt.Sprintf(" %s %s", icon, m.notice.text)
	if detail != "" {
		left += " — " + detail
	}
	if m.notice.action != "" && detail != m.notice.action {
		left += "  " + m.notice.action
	}
	return style.Width(m.width).Render(truncateWidth(left, m.width))
}

// ── text helpers ────────────────────────────────────────────────────────────

// fitTwo places left and right on one line, padded to exactly w cells.
//
// The padding is emitted plain (unstyled) on purpose: a styled filler would
// paint the terminal background across the line and break the "clean terminal"
// look. Long left-hand text is clipped rather than allowed to push the right
// side off screen.
func fitTwo(left, right string, w int) string {
	if w <= 0 {
		return ""
	}
	lw, rw := lipgloss.Width(left), lipgloss.Width(right)
	if lw+rw+1 > w {
		avail := w - rw - 1
		if avail < 4 {
			return truncateWidth(right, w)
		}
		left = truncate(left, avail)
		lw = lipgloss.Width(left)
	}
	gap := w - lw - rw
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right
}

// truncate shortens a plain string to w display cells, adding an ellipsis.
func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	runes := []rune(s)
	for len(runes) > 0 && lipgloss.Width(string(runes))+1 > w {
		runes = runes[:len(runes)-1]
	}
	if len(runes) == 0 {
		return strings.Repeat(" ", w)
	}
	return string(runes) + "…"
}

// truncateWidth clips an already-styled string to w display cells.
func truncateWidth(s string, w int) string {
	if lipgloss.Width(s) <= w {
		return s
	}
	// Cut conservatively on runes, keeping ANSI sequences intact.
	var b strings.Builder
	width := 0
	inEscape := false
	for _, r := range s {
		if r == '\x1b' {
			inEscape = true
		}
		if inEscape {
			b.WriteRune(r)
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEscape = false
			}
			continue
		}
		cw := lipgloss.Width(string(r))
		if width+cw > w {
			break
		}
		b.WriteRune(r)
		width += cw
	}
	return b.String()
}

// sourceAlias returns the short, user-facing name for a source ("local",
// "youtube"), used in the search box and the source selector.
func sourceAlias(name string) string {
	switch name {
	case search.SourceYouTube:
		return "youtube"
	case search.SourceRadio:
		return "radio"
	case search.SourceNavidrome:
		return "navidrome"
	case search.SourceLibrary:
		return "local"
	case search.SourceApple:
		return "apple"
	case search.SourceFavorites:
		return "fav"
	default:
		return strings.ToLower(name)
	}
}

func sourceLabel(s models.SourceType) string {
	switch s {
	case models.SourceYouTube:
		return "youtube"
	case models.SourceRadio:
		return "radio"
	case models.SourceNavidrome:
		return "navidrome"
	case models.SourceLocal:
		return "local"
	case "":
		return ""
	default:
		return string(s)
	}
}

func itoa(n int) string { return fmt.Sprintf("%d", n) }

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
