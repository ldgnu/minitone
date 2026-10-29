package ui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ldgnu/minitone/internal/player"
	"github.com/ldgnu/minitone/internal/spectrum"
	"github.com/ldgnu/minitone/internal/utils"
)

// The big player. climat (Slipmat's terminal client) is the reference: artwork,
// transport, queue and a real spectrum, all of it in text. Nothing here draws
// outside the terminal — no graphics protocol, no imitated GUI. The one thing
// taken from the GTK side is the layout order: cover on the left, where the
// music is on the right, queue beside it.

// spectrumFrame is how often the bars are repainted while the player is open.
// climat settled on ~24fps for the same reason: slower reads as a slideshow,
// faster only burns battery on a channel that already holds one frame.
const spectrumFrame = 42 * time.Millisecond

// spectrumBlocks are the eight fill levels of a bar, low to high.
var spectrumBlocks = []rune("▁▂▃▄▅▆▇█")

type spectrumTickMsg struct{}

// spectrumTick asks for the next repaint. It arms itself only while the player
// panel is open, so an idle TUI never wakes up for a spectrum nobody sees.
func (m *Model) spectrumTick() tea.Cmd {
	if m.spec == nil || m.panel != PanelPlayer {
		return nil
	}
	return tea.Tick(spectrumFrame, func(time.Time) tea.Msg { return spectrumTickMsg{} })
}

// drainSpectrum keeps the newest frame and throws the rest away: a visualiser
// that queues is a visualiser running late.
func (m *Model) drainSpectrum() {
	if m.spec == nil {
		return
	}
	for {
		select {
		case frame, ok := <-m.spec:
			if !ok {
				m.spec = nil
				return
			}
			m.bars = frame
		default:
			return
		}
	}
}

// openPlayer expands the player, fetching the cover if it is not cached yet.
func (m *Model) openPlayer() tea.Cmd {
	m.focusBeforePanel = m.focus
	m.panel = PanelPlayer
	var cmd tea.Cmd
	if url := artworkURL(m.lastSong.Thumbnail); url != "" {
		if _, ok := m.thumbs[url]; !ok {
			cmd = fetchThumb(url)
		}
	}
	return tea.Batch(cmd, m.spectrumTick())
}

// artworkURL turns Apple's template URL into a concrete cover.
//
// The catalogue sends "…/{w}x{h}bb.jpg" and expects the client to pick a size;
// asking for 320 is deliberate, because the cover is drawn in braille cells and
// anything larger is downloaded to be thrown away.
func artworkURL(tmpl string) string {
	if tmpl == "" {
		return ""
	}
	if !strings.Contains(tmpl, "{w}") && !strings.Contains(tmpl, "{h}") {
		return tmpl
	}
	return strings.NewReplacer("{w}", "320", "{h}", "320").Replace(tmpl)
}

// renderPlayerPanel draws the whole big-player view: cover and track on the
// left, the queue beside them, the spectrum along the floor.
func (m Model) renderPlayerPanel(w, h int) string {
	if w < 40 || h < 12 {
		// Too small to be a player: say so instead of drawing a broken one.
		return m.styles.Dimmed.Render(" window too small for the player · esc to close")
	}

	status := playerStatus(m)

	var b strings.Builder

	// ── header ──
	title := " now playing"
	if status.Source != "" {
		title += " · " + status.Source
	}
	b.WriteString(m.styles.PanelTitle.Render(truncate(title, w)))
	b.WriteString("\n")

	// The body gets everything the header and the spectrum leave behind.
	bodyH := h - 2
	queueW := w / 3
	if queueW < 16 {
		queueW = 16
	}
	mainW := w - queueW - 1
	if mainW < 20 {
		mainW, queueW = w, 0
	}

	artW, artH := coverSize(mainW, bodyH)
	art := strings.Split(m.coverArt(artW, artH), "\n")
	info := strings.Split(m.playerInfo(mainW-artW-2, bodyH, status), "\n")
	left := make([]string, 0, bodyH)
	for i := 0; i < bodyH; i++ {
		var a, f string
		if i < len(art) {
			a = art[i]
		}
		if i < len(info) {
			f = info[i]
		}
		pad := artW - lipglossWidth(a)
		if pad < 0 {
			pad = 0
		}
		line := a + strings.Repeat(" ", pad) + "  " + f
		left = append(left, truncateWidth(line, mainW))
	}

	var right []string
	if queueW > 0 {
		right = m.queueColumn(queueW, bodyH)
	}
	for i := 0; i < bodyH; i++ {
		var l, r string
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		pad := mainW - lipglossWidth(l)
		if pad < 0 {
			pad = 0
		}
		b.WriteString(l + strings.Repeat(" ", pad) + " " + truncateWidth(r, queueW))
		b.WriteString("\n")
	}

	b.WriteString(m.renderSpectrum(w))
	return b.String()
}

// coverSize picks the biggest box that still leaves the text readable.
func coverSize(w, h int) (int, int) {
	cols := w / 3
	if cols > 34 {
		cols = 34
	}
	if cols < 8 {
		cols = 8
	}
	rows := h
	if rows > 14 {
		rows = 14
	}
	if rows < 4 {
		rows = 4
	}
	return cols, rows
}

// coverArt renders the cached cover in braille, or a placeholder when there is
// nothing to draw yet.
func (m Model) coverArt(cols, rows int) string {
	url := artworkURL(m.lastSong.Thumbnail)
	if img, ok := m.thumbs[url]; ok && img != nil {
		return brailleImage(img, cols, rows)
	}
	label := truncate("♪ "+m.lastSong.Title, cols)
	pad := (cols - lipglossWidth(label)) / 2
	if pad < 0 {
		pad = 0
	}
	lines := make([]string, rows)
	for i := range lines {
		if i == rows/2 {
			lines[i] = strings.Repeat(" ", pad) + m.styles.Dimmed.Render(label)
			continue
		}
		lines[i] = strings.Repeat(" ", cols)
	}
	return strings.Join(lines, "\n")
}

// playerInfo is the right column: who, what, how far, how loud.
func (m Model) playerInfo(w, h int, status playStatus) string {
	if w < 12 {
		return ""
	}
	var lines []string
	add := func(s string) {
		if len(lines) < h {
			lines = append(lines, s)
		}
	}

	add(m.styles.Title.Render(truncate(status.Title, w)))
	if status.Artist != "" {
		add(m.styles.Item.Render(truncate(status.Artist, w)))
	}
	if status.Album != "" {
		add(m.styles.Dimmed.Render(truncate(status.Album, w)))
	}
	add("")
	add(m.progressLine(w, status))
	add(utils.FormatDuration(int(status.Elapsed)) + " / " + utils.FormatDuration(int(status.Duration)))
	add("")
	add("vol  " + m.renderVolumeBar(minInt(w-6, 20)))
	return strings.Join(lines, "\n")
}

// progressLine is the transport bar, independent of the persistent one.
func (m Model) progressLine(w int, status playStatus) string {
	barW := w
	filled := 0
	if status.Duration > 0 {
		ratio := status.Elapsed / status.Duration
		if ratio > 1 {
			ratio = 1
		}
		filled = int(ratio * float64(barW))
	}
	if filled > barW {
		filled = barW
	}
	if filled < 0 {
		filled = 0
	}
	style := m.styles.ProgressFilled
	if status.Paused {
		style = m.styles.ProgressEmpty
	}
	return style.Render(strings.Repeat("█", filled)) +
		m.styles.ProgressEmpty.Render(strings.Repeat("░", barW-filled))
}

// queueColumn is what comes next, in the order it will play.
func (m Model) queueColumn(w, rows int) []string {
	if w < 10 {
		return nil
	}
	out := []string{m.styles.PanelTitle.Render(truncate(" up next", w))}
	items := m.queue.Items()
	cur := m.queue.Cursor()
	start := cur
	if start < 0 {
		start = 0
	}
	if start > len(items) {
		start = len(items)
	}
	for i := start; i < len(items) && len(out) < rows; i++ {
		mark := "  "
		style := m.styles.Item
		if i == cur {
			mark = "▸ "
			style = m.styles.Selected
		}
		line := mark + items[i].Song.DisplayTitle()
		meta := items[i].Song.Artist
		if meta != "" {
			line += " · " + meta
		}
		out = append(out, truncateWidth(style.Render(line), w))
	}
	if len(out) == 1 {
		out = append(out, m.styles.Dimmed.Render(" (empty)"))
	}
	return out
}

// renderSpectrum folds the 96 analysed bands into the columns available and
// draws one row of blocks. Max, not average: averaging hides the peaks that
// make a spectrum read as music instead of as a wall.
func (m Model) renderSpectrum(w int) string {
	if m.spec == nil && m.bars == ([spectrum.BANDS]float32{}) {
		return ""
	}
	if w < 2 {
		return ""
	}
	var b strings.Builder
	for x := 0; x < w; x++ {
		from := x * spectrum.BANDS / w
		to := (x + 1) * spectrum.BANDS / w
		if to <= from {
			to = from + 1
		}
		if to > spectrum.BANDS {
			to = spectrum.BANDS
		}
		peak := float32(0)
		for i := from; i < to; i++ {
			if m.bars[i] > peak {
				peak = m.bars[i]
			}
		}
		if peak < 0 {
			peak = 0
		}
		idx := int(peak * float32(len(spectrumBlocks)-1))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(spectrumBlocks) {
			idx = len(spectrumBlocks) - 1
		}
		b.WriteRune(spectrumBlocks[idx])
	}
	return m.styles.ProgressFilled.Render(b.String())
}

// playStatus is the snapshot the big player draws from, so a render never
// takes the player lock three times for the same frame.
type playStatus struct {
	Title, Artist, Album, Source string
	Elapsed, Duration            float64
	Paused                       bool
}

func playerStatus(m Model) playStatus {
	st := playStatus{}
	if m.player == nil {
		return st
	}
	s := m.player.Status()
	st.Title = s.Song.Title
	st.Artist = s.Song.Artist
	st.Album = s.Song.Album
	st.Source = s.Song.Source
	st.Elapsed = s.Elapsed
	st.Duration = s.Duration
	st.Paused = s.State != player.StatePlaying
	if st.Title == "" {
		st.Title = m.lastSong.Title
		st.Artist = m.lastSong.Artist
		st.Album = m.lastSong.Album
	}
	return st
}

func lipglossWidth(s string) int { return lipgloss.Width(s) }

// handlePlayerPanelKey drives transport without leaving the big player.
//
// It is deliberately close to the keys you already know: space, n/p, arrows and
// +/- do here exactly what they do in the list, so the panel adds a view and
// not a second set of habits.
func (m Model) handlePlayerPanelKey(key string) (tea.Model, tea.Cmd) {
	k := m.keys
	switch key {
	case k.Esc.key:
		m.panel = PanelNone
		m.focus = m.focusBeforePanel
		return m, nil
	case k.Space.key:
		return m, m.togglePause()
	case k.NextKey.key:
		return m, m.playNext()
	case k.PrevKey.key:
		return m, m.playPrev()
	case k.Stop.key:
		m.stop()
		return m, nil
	case k.Left.key:
		if m.player != nil {
			m.player.Seek(-5)
		}
		return m, nil
	case k.Right.key:
		if m.player != nil {
			m.player.Seek(5)
		}
		return m, nil
	case k.Plus.key:
		m.changeVolume(5)
		return m, nil
	case k.Minus.key:
		m.changeVolume(-5)
		return m, nil
	case k.Mute.key:
		m.toggleMute()
		return m, nil
	}
	return m, nil
}
