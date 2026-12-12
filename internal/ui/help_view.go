package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// The help overlay at 78×22. Three columns of 24 cells answer "what can I
// press" without a scroll: transport, navigation, and the sources/lists. The
// small-terminal fallback is still the flat scrollable list in panels.go.
const (
	helpModalW = 78
	helpModalH = 22
)

// renderHelpModal returns exactly h lines of w cells: a bordered panel with
// the three columns and the way out.
func (m Model) renderHelpModal(w, h int) []string {
	cols := m.helpColumns()
	widths := [3]int{24, 24, 24}
	lines := [3][]string{
		m.helpColumnLines(cols[0], widths[0]),
		m.helpColumnLines(cols[1], widths[1]),
		m.helpColumnLines(cols[2], widths[2]),
	}

	body := make([]string, 0, maxInt(h-2, 1))
	footerRow := h - 5 // 17 of 20 interior rows at the reference size
	for row := 0; row < h-2; row++ {
		switch {
		case row == footerRow:
			body = append(body, m.styles.HintKey.Render(m.keys.Esc.key)+
				m.styles.Dimmed.Render(" cerrar · ")+
				m.styles.HintKey.Render(m.keys.HelpAlt.key)+
				m.styles.Dimmed.Render(" · . , < > \\ = texto en el filtro"))
		case row < 16:
			var b strings.Builder
			for i := 0; i < 3; i++ {
				if i > 0 {
					b.WriteString(" ")
				}
				b.WriteString(padCells(lineAt(lines[i], row), widths[i]))
			}
			body = append(body, b.String())
		default:
			body = append(body, "")
		}
	}
	return m.panelBoxLines("atajos", body, w, h, true)
}

// helpColumnLines renders one column: the group heading and key/label rows
// aligned to the longest key that still leaves room for the description.
func (m Model) helpColumnLines(rows []helpRow, w int) []string {
	keyW := 0
	for _, r := range rows {
		if r.desc == "" {
			continue
		}
		if n := lipgloss.Width(r.key); n > keyW && n <= 13 {
			keyW = n
		}
	}
	if keyW < 4 {
		keyW = 4
	}

	out := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.desc == "" {
			out = append(out, m.styles.Group.Render(truncate(r.key, w)))
			continue
		}
		line := padCells(m.styles.HintKey.Render(r.key), keyW) + " " +
			m.styles.HintText.Render(truncate(r.desc, maxInt(w-keyW-1, 4)))
		out = append(out, truncateWidth(line, w))
	}
	return out
}

// helpColumns is the three-column help from the design. Keys come from the
// real bindings; only ctrl+k is documented ahead of its implementation (fase
// 6), as the plan asks.
func (m Model) helpColumns() [3][]helpRow {
	k := m.keys
	return [3][]helpRow{
		{
			{"── reproducir ──", ""},
			{helpLabel(k.Space) + "/x/c", "play/pausa"},
			{"z/b", "prev/next"},
			{"n/p", "next/prev"},
			{"> / .", "siguiente"},
			{"< / ,", "anterior"},
			{helpLabel(k.Left) + "/" + helpLabel(k.Right), "seek ±5s"},
			{"shift+" + helpLabel(k.Left) + "/" + helpLabel(k.Right), "seek ±30s"},
			{k.Plus.key + "/" + k.Minus.key, "volumen"},
			{k.Mute.key + " / \\", "mute"},
			{"v", "stop"},
			{"── eq (" + k.EQ.key + ") ──", ""},
			{"←→", "±dB"},
			{"↑↓", "banda"},
			{"p", "preset"},
		},
		{
			{"── navegar ──", ""},
			{"escribí", "buscar"},
			{"/", "filtrar"},
			{k.Esc.key, "salir"},
			{k.Tab.key + "/shift+tab", "pestaña"},
			{"j/k " + helpLabel(k.Up) + helpLabel(k.Down), "mover"},
			{"v", "grilla"},
			{"g/G", "inicio/fin"},
			{k.Enter.key, "abrir"},
			{k.Album.key, "disco"},
			{k.Artist.key, "artista"},
			{k.QueueNext.key, "siguiente"},
			{k.QueueLast.key, "al final"},
			{"1–0", "pestañas"},
			{k.Player.key, "player"},
			{k.PlayerAlt.key, "player"},
		},
		{
			{"── fuentes y listas ──", ""},
			{k.Queue.key, "Cola"},
			{k.Library.key, "Biblioteca"},
			{k.Playlists.key, "Playlists"},
			{k.Apple.key, "Apple Music"},
			{k.Sources.key, "fuentes"},
			{k.EQ.key, "ecualizador"},
			{k.Rescan.key, "rescan"},
			{k.Favorite.key, "favorito"},
			{k.Details.key, "detalles"},
			{k.Delete.key, "quitar"},
			{k.ClearQueue.key, "vaciar cola"},
			{k.Enqueue.key + "/" + k.EnqueueAll.key, "agregar"},
			{k.Theme.key, "tema"},
			{m.keys.HelpKey.key + "/" + m.keys.HelpAlt.key, "ayuda"},
			{k.QuitKey.key, "salir"},
		},
	}
}

// overlayHelp covers the filter and body with the modal, leaving the header,
// the tab bar, the player and the footer visible. It is a character overlay,
// not a new screen: the zones underneath are already rendered.
func (m Model) overlayHelp(base string, w, h int) string {
	// Header + tabs above, player (3) + footer (1) below: the modal must not
	// eat the player, which is the one zone that never disappears.
	if w < helpModalW || h < helpModalH+6 {
		return base
	}
	modal := m.renderHelpModal(helpModalW, helpModalH)
	lines := strings.Split(base, "\n")
	left := (w - helpModalW) / 2
	for i, ml := range modal {
		row := 2 + i // under the header and the tab bar
		if row >= len(lines) {
			break
		}
		lines[row] = strings.Repeat(" ", left) + padCells(ml, helpModalW) +
			strings.Repeat(" ", maxInt(w-left-helpModalW, 0))
	}
	return strings.Join(lines, "\n")
}
