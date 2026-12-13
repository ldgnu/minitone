package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/search"
	"github.com/ldgnu/minitone/internal/utils"
)

// ── search results (2.2) ────────────────────────────────────────────────────

// renderSearchBody groups the results by source: a header per group, one row
// per song with its metadata right-aligned, and the failed source at the
// bottom. Group headers are not selectable; the cursor still walks the flat
// list the rest of the model uses.
func (m Model) renderSearchBody(w, h int) string {
	sections := m.todoSections()
	if len(sections) == 0 {
		if m.search.running {
			return m.renderSearching(w, h)
		}
		return m.renderNoResults(w, h)
	}

	var rows []string
	flat := 0
	cursor := m.tabCursor()
	selected := -1
	for _, sec := range sections {
		rows = append(rows, m.searchSectionHeader(sec.name, len(sec.items), w))
		for _, s := range sec.items {
			isSel := m.focus == FocusList && flat == cursor
			rows = append(rows, m.searchRow(s, isSel, w))
			if isSel {
				selected = len(rows) - 1
			}
			flat++
		}
	}
	if fails := m.search.failuresList(); len(fails) > 0 {
		rows = append(rows, m.searchFailureRow(fails, w))
	}

	if h < 1 {
		h = 1
	}
	start := 0
	if selected >= h {
		start = selected - h + 1
	}
	if max := len(rows) - h; start > max {
		start = max
	}
	if start < 0 {
		start = 0
	}
	end := start + h
	if end > len(rows) {
		end = len(rows)
	}

	var b strings.Builder
	for i := start; i < end; i++ {
		b.WriteString(truncateWidth(rows[i], w))
		b.WriteString("\n")
	}
	return b.String()
}

// renderAppleArtist is the opened artist page: one header with the disc count,
// then the Temas and Discos sections over a single flat cursor.
func (m Model) renderAppleArtist(w, h int) string {
	rows := []string{" " + m.styles.PanelTitle.Render(truncate(m.artistHeader(), maxInt(w-1, 1)))}
	sections := m.artistSections()
	flat := 0
	selected := 0
	for _, sec := range sections {
		rows = append(rows, m.searchSectionHeader(sec.name, len(sec.items), w))
		for _, s := range sec.items {
			isSel := m.focus == FocusList && flat == m.apple.artistPos
			rows = append(rows, m.searchRow(s, isSel, w))
			if isSel {
				selected = len(rows) - 1
			}
			flat++
		}
	}
	if len(sections) == 0 {
		msg := "sin temas ni discos"
		if m.apple.artistLoading {
			msg = "cargando artista…"
		}
		rows = append(rows, " "+m.styles.Dimmed.Render(truncate(msg, maxInt(w-1, 1))))
	}

	if h < 1 {
		h = 1
	}
	start := 0
	if selected >= h {
		start = selected - h + 1
	}
	if max := len(rows) - h; start > max {
		start = max
	}
	if start < 0 {
		start = 0
	}
	end := start + h
	if end > len(rows) {
		end = len(rows)
	}
	var b strings.Builder
	for i := start; i < end; i++ {
		b.WriteString(truncateWidth(rows[i], w))
		b.WriteString("\n")
	}
	return b.String()
}

// searchSectionHeader is the H2 line of a section: ▸ Discos (2) or ▸ YouTube (4).
func (m Model) searchSectionHeader(name string, count, w int) string {
	label := "▸ " + name
	line := " " + m.styles.Group.Render(label) +
		m.styles.Dimmed.Render(fmt.Sprintf(" (%d)", count))
	return truncateWidth(line, w)
}

// groupLabel is the display name of a source group. The source names are
// lowercase identifiers; these are the names a person reads.
func groupLabel(name string) string {
	switch name {
	case search.SourceYouTube:
		return "YouTube"
	case search.SourceRadio:
		return "Radio"
	case search.SourceNavidrome:
		return "Navidrome"
	case search.SourceApple:
		return "Apple"
	case search.SourceLibrary:
		return "Library"
	case search.SourceFavorites:
		return "Favorites"
	}
	if name == "" {
		return "?"
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

// searchRow is one result: a two-cell mark, the title, and the metadata flush
// against the right edge.
func (m Model) searchRow(song models.Song, selected bool, w int) string {
	mark := "  "
	style := m.styles.Item
	if selected {
		mark = m.styles.CursorMark.Render("▸ ")
		style = m.styles.Selected
	}

	meta := m.searchMeta(song)
	titleW := w - lipgloss.Width(mark) - lipgloss.Width(meta) - 2
	if titleW < 8 {
		titleW = 8
	}
	left := style.Render(mark + truncate(song.DisplayTitle(), titleW))
	if meta == "" {
		return truncateWidth(left, w)
	}
	return fitTwo(left, m.styles.Source.Render(meta), w)
}

// searchMeta is the right-hand column: artist · album · duration when there is
// room, artist · duration on a compact screen, and just the duration on a
// narrow one. Capped at M = min(38, W/3).
func (m Model) searchMeta(song models.Song) string {
	limit := 5
	if m.width >= 56 {
		limit = minInt(38, m.width/3)
	}

	if m.width < 56 {
		if song.Duration <= 0 {
			return ""
		}
		return truncate(utils.FormatDuration(song.Duration), limit)
	}

	parts := make([]string, 0, 4)
	if song.Artist != "" && song.Artist != song.Title {
		parts = append(parts, song.Artist)
	}
	if !m.compact() && song.Album != "" {
		parts = append(parts, song.Album)
	}
	if song.Duration > 0 {
		parts = append(parts, utils.FormatDuration(song.Duration))
	}
	return truncate(strings.Join(parts, " · "), limit)
}

// searchFailureRow is the last line of a body that had a failed source. It is
// not a group of its own: there is nothing to select.
func (m Model) searchFailureRow(fails []search.SourceError, w int) string {
	name := sourceAlias(fails[0].Source)
	if len(fails) > 1 {
		name = fmt.Sprintf("%d fuentes", len(fails))
	}
	line := " " + m.styles.Error.Render("✕ ") +
		m.styles.Dimmed.Render(name+" · r reintentar")
	return truncateWidth(line, w)
}

// renderSearching is the one centered line shown while the sources stream.
func (m Model) renderSearching(w, h int) string {
	pending := len(m.search.pendingSources())
	if pending == 0 {
		pending = 1
	}
	line := fmt.Sprintf("%s buscando “%s” · %d fuente%s",
		m.spinner(), m.search.term, pending, plural(pending))
	pad := (w - lipgloss.Width(line)) / 2
	if pad < 0 {
		pad = 0
	}
	lines := []string{strings.Repeat(" ", pad) + m.styles.Dimmed.Render(truncateWidth(line, w))}
	return padBlockLines(lines, h)
}

// renderNoResults is the three-line empty state: what happened, what to try,
// and the way out.
func (m Model) renderNoResults(w, h int) string {
	term := m.search.term
	lines := []string{
		" " + m.styles.Title.Render(truncate(fmt.Sprintf("sin resultados para “%s”", term), w-1)),
		" " + m.styles.Dimmed.Render(truncate(fmt.Sprintf(
			"probá otra ortografía o /youtube %s · /radio %s · /local %s · /apple %s",
			term, term, term, term), w-1)),
	}
	third := "esc limpia el filtro"
	if len(m.search.failuresList()) > 0 {
		third = "r reintentar · esc limpiar"
	}
	lines = append(lines, " "+m.styles.Dimmed.Render(truncate(third, w-1)))
	return padBlockLines(lines, h)
}

// ── queue (2.4) ─────────────────────────────────────────────────────────────

// renderQueueBody is the queue tab: a header with the size, total time and
// position, then one indexed row per track, the playing one marked with ♪.
func (m Model) renderQueueBody(w, h int) string {
	if m.queue == nil || m.queue.Len() == 0 {
		return padBlockLines([]string{
			" " + m.styles.PanelTitle.Render("Cola · 0 temas"),
			" " + m.styles.Dimmed.Render("la cola está vacía"),
			" " + m.styles.Dimmed.Render(m.keys.Enter.key+" sobre un tema lo agrega"),
			" " + m.styles.Dimmed.Render("1 Todo · "+m.keys.Enqueue.key+" agrega sin salir"),
		}, h)
	}

	items := m.queue.Items()
	cur := m.queue.Cursor()
	total := 0
	for _, it := range items {
		if it.Song.Duration > 0 {
			total += it.Song.Duration
		}
	}

	head := fmt.Sprintf("Cola · %d tema%s", len(items), plural(len(items)))
	if total > 0 {
		head += " · " + utils.FormatDuration(total)
	}
	head += fmt.Sprintf(" · %d/%d", cur+1, len(items))

	lines := []string{" " + m.styles.PanelTitle.Render(head)}
	start, end := window(cur, len(items), maxInt(h-1, 1))
	for i := start; i < end && len(lines) < h; i++ {
		lines = append(lines, m.queueRow(items[i].Song, i, i == cur, w))
	}
	return padBlockLines(lines, h)
}

// queueRow is gutter + index + mark + title + right metadata.
func (m Model) queueRow(song models.Song, i int, current bool, w int) string {
	mark := "  "
	titleStyle := m.styles.Item
	if current {
		mark = m.styles.ProgressFilled.Render("♪ ")
		titleStyle = m.styles.Selected
	}

	meta := m.searchMeta(song)
	prefix := " " + m.styles.Dimmed.Render(fmt.Sprintf("%3d ", i+1)) + mark
	titleW := w - lipgloss.Width(prefix) - lipgloss.Width(meta) - 1
	if titleW < 8 {
		titleW = 8
	}
	left := prefix + titleStyle.Render(truncate(song.DisplayTitle(), titleW))
	if meta == "" {
		return truncateWidth(left, w)
	}
	return fitTwo(left, m.styles.Source.Render(meta), w)
}
