package ui

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ldgnu/minitone/internal/player"
	"github.com/ldgnu/minitone/internal/queue"
	"github.com/ldgnu/minitone/internal/spectrum"
	"github.com/ldgnu/minitone/internal/utils"
)

// The big player. climat (Slipmat's terminal client) is the reference: artwork,
// transport, queue and a real spectrum, all of it in text. Nothing here draws
// outside the terminal — no graphics protocol, no imitated GUI. The one thing
// taken from the GTK side is the layout order: cover on the left, where the
// music is on the right, queue beside it.

// The expanded player is a fixed 11-row block: rule, seven body rows (cover,
// info and queue), transport and two spectrum rows. Below 72×20 it does not
// grow at all; a taller bar there would eat the list it is supposed to sit
// above.
const (
	bigPlayerLines = 11
	bigPlayerMinW  = 72
	bigPlayerMinH  = 20

	// At 100 columns: cover 22 + gap 1 + info 46 + gap 1 + queue 28 = 98,
	// plus the two one-cell gutters.
	bigCoverCols = 22
	bigInfoCols  = 46
	bigQueueCols = 28
	bigBodyRows  = 7
	bigBandRows  = 2
)

// spectrumFrame is how often the bars are repainted while the player is open.
// climat settled on ~24fps for the same reason: slower reads as a slideshow,
// faster only burns battery on a channel that already holds one frame.
const spectrumFrame = 42 * time.Millisecond

// spectrumBlocks are the eight fill levels of a bar, low to high.
var spectrumBlocks = []rune("▁▂▃▄▅▆▇█")

type spectrumTickMsg struct{}

// spectrumStartedMsg carries the audio feed when the capture opens in the
// background. Dialing PulseAudio can take seconds, so it must not block a key.
type spectrumStartedMsg struct {
	ch  <-chan [spectrum.BANDS]float32
	err error
}

// canExpand reports whether the terminal has room for the expanded player.
func (m Model) canExpand() bool {
	return m.width >= bigPlayerMinW && m.height >= bigPlayerMinH
}

// expanded is the effective state: bigPlayer only draws when it fits, so a
// resize below the minimum folds the bar back instead of drawing a broken one.
func (m Model) expanded() bool {
	return m.bigPlayer && m.canExpand()
}

// spectrumTick asks for the next repaint. It arms itself only while the player
// panel is open, so an idle TUI never wakes up for a spectrum nobody sees. It
// follows bigPlayer rather than expanded() so a temporary resize below the
// minimum does not kill the chain for good when the window grows back.
func (m *Model) spectrumTick() tea.Cmd {
	if m.spec == nil || !m.bigPlayer {
		return nil
	}
	return tea.Tick(spectrumFrame, func(time.Time) tea.Msg { return spectrumTickMsg{} })
}

// startSpectrumCmd opens the audio monitor for the expanded player. It is a
// command, not a plain call, because the PulseAudio dial has a timeout and the
// TUI must stay responsive while it runs.
func (m *Model) startSpectrumCmd() tea.Cmd {
	if m.spec != nil || m.startSpectrum == nil {
		return nil
	}
	start := m.startSpectrum
	return func() tea.Msg {
		ch, err := start()
		return spectrumStartedMsg{ch: ch, err: err}
	}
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

// openPlayer grows the player bar in place, fetching the cover and opening the
// audio capture if they are not ready yet.
func (m *Model) openPlayer() tea.Cmd {
	if !m.canExpand() {
		m.notice = warnNotice("player grande necesita 72×20", "ampliá la terminal", "")
		return nil
	}
	m.bigPlayer = true

	var cmds []tea.Cmd
	if url := artworkURL(m.lastSong.Thumbnail); url != "" {
		if _, ok := m.thumbs[url]; !ok {
			cmds = append(cmds, fetchThumb(url))
		}
	}
	if m.spec == nil {
		cmds = append(cmds, m.startSpectrumCmd())
	} else {
		cmds = append(cmds, m.spectrumTick())
	}
	return tea.Batch(cmds...)
}

// closePlayer folds the bar back to its fixed height. The last frame is cleared
// and the capture released, so no frozen bars survive the collapse.
func (m *Model) closePlayer() {
	m.bigPlayer = false
	m.bars = [spectrum.BANDS]float32{}
	if m.specOwned {
		if m.stopSpectrum != nil {
			m.stopSpectrum()
		}
		m.spec = nil
		m.specOwned = false
	}
}

// thumbSize is the cover size requested from template URLs (Apple). The cover
// is drawn in braille cells, so 320 is already more pixels than are used;
// anything larger is downloaded to be thrown away.
const thumbSize = 320

// thumbURL expands a template URL to a concrete size. The expanded URL is also
// the cache key, so two sizes are two entries and never collide.
func thumbURL(raw string, size int) string {
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "{w}") && !strings.Contains(raw, "{h}") {
		return raw
	}
	s := itoa(size)
	return strings.NewReplacer("{w}", s, "{h}", s).Replace(raw)
}

// artworkURL is the standard size for the hero and the big player.
func artworkURL(tmpl string) string { return thumbURL(tmpl, thumbSize) }

// renderPlayerPanel draws the expanded player: a "now playing" rule, seven rows
// of cover/info/queue, the transport line and the spectrum along the floor.
func (m Model) renderPlayerPanel(w, h int) string {
	if w < 40 || h < bigPlayerLines {
		return m.styles.Dimmed.Render(" player grande necesita 72×20")
	}

	status := playerStatus(m)
	lines := []string{m.playerRuleLine(w)}

	// The reference widths are for 100 columns; between the minimum and that
	// size, keep the proportions and give the remainder to the info column.
	inner := w - 2
	coverW, infoW, queueW := bigCoverCols, bigInfoCols, bigQueueCols
	if coverW+infoW+queueW+2 != inner {
		coverW = inner * bigCoverCols / 98
		queueW = inner * bigQueueCols / 98
		infoW = inner - coverW - queueW - 2
	}
	if coverW < 12 {
		coverW = 12
	}
	if infoW < 16 {
		infoW = 16
	}
	if queueW < 12 {
		queueW = 12
	}

	cover := strings.Split(m.coverArt(coverW, bigBodyRows), "\n")
	info := m.playerInfoLines(infoW, status)
	queue := m.queueColumn(queueW, bigBodyRows)
	for i := 0; i < bigBodyRows; i++ {
		lines = append(lines, " "+
			padCells(lineAt(cover, i), coverW)+" "+
			padCells(lineAt(info, i), infoW)+" "+
			padCells(lineAt(queue, i), queueW)+" ")
	}

	lines = append(lines, m.playerTransportLine(w, status))
	for _, row := range m.spectrumRows(w-2, bigBandRows) {
		lines = append(lines, " "+row+" ")
	}
	return strings.Join(lines, "\n")
}

// playerRuleLine is the first row of the expanded player: a progress-coloured
// rule that names the mode, with the way out on the right.
func (m Model) playerRuleLine(w int) string {
	right := m.styles.Dimmed.Render("ctrl+b cerrar ")
	label := " ─ now playing "
	rule := w - lipgloss.Width(label) - lipgloss.Width(right) - 1
	if rule < 0 {
		rule = 0
	}
	left := m.styles.ProgressFilled.Render(label + strings.Repeat("─", rule))
	return fitTwo(left, right, w)
}

// playerInfoLines is the middle column: title, artist, album, provenance, and
// the volume/mode strip, always exactly bigBodyRows lines so the body below
// never shifts when a field is empty.
func (m Model) playerInfoLines(w int, status playStatus) []string {
	if status.Title == "" {
		// The expanded player is the startup default, so it also has to explain
		// an empty player instead of showing a cover placeholder and nothing.
		return []string{
			m.styles.Dimmed.Render(" ■ nothing playing"),
			"",
			"",
			"",
			"",
			m.styles.Dimmed.Render(" escribí para buscar · " + m.keys.HelpKey.key + " ayuda"),
			"",
		}
	}

	lines := make([]string, 0, bigBodyRows)
	add := func(s string) {
		if len(lines) < bigBodyRows {
			lines = append(lines, s)
		}
	}

	add(m.styles.Title.Render(truncate(status.Title, w)))
	add(m.styles.Item.Render(truncate(status.Artist, w)))
	add(m.styles.Dimmed.Render(truncate(status.Album, w)))

	meta := make([]string, 0, 3)
	if src := sourceLabel(m.currentSong().Source); src != "" {
		meta = append(meta, src)
	}
	if q := qualityString(m.currentSong()); q != "" {
		meta = append(meta, q)
	}
	if m.favs != nil && m.currentSong().Title != "" && m.favs.Contains(m.currentSong()) {
		meta = append(meta, "★")
	}
	add(m.styles.Dimmed.Render(truncate(strings.Join(meta, " · "), w)))

	add("")

	vol := m.volume()
	volLine := "vol " + m.renderVolumeBar(minInt(w-6, 20)) + " " + itoa(vol) + "%"
	add(truncateWidth(m.styles.Dimmed.Render(volLine), w))

	modes := make([]string, 0, 3)
	if m.queue.Shuffle() {
		modes = append(modes, "⇄")
	}
	switch m.queue.Repeat() {
	case queue.RepeatAll:
		modes = append(modes, "↻ all")
	case queue.RepeatOne:
		modes = append(modes, "↻1")
	}
	modes = append(modes, "cola "+itoa(m.queue.Len()))
	add(m.styles.Dimmed.Render(truncate(strings.Join(modes, "  "), w)))

	return lines
}

// playerTransportLine is the row above the spectrum: elapsed on the left,
// duration on the right, and the seek bar between them.
func (m Model) playerTransportLine(w int, status playStatus) string {
	elapsed := utils.FormatDuration(int(status.Elapsed))
	duration := utils.FormatDuration(int(status.Duration))

	ratio := 0.0
	if status.Duration > 0 {
		ratio = status.Elapsed / status.Duration
	}

	barW := w - lipgloss.Width(elapsed) - lipgloss.Width(duration) - 4
	if barW < 8 {
		barW = 8
	}
	line := " " + m.styles.ProgressFilled.Render(elapsed) + " " +
		m.renderProgress(barW, ratio) + " " +
		m.styles.Dimmed.Render(duration) + " "
	return padCells(line, w)
}

// queueColumn is what comes next, in the order it will play.
func (m Model) queueColumn(w, rows int) []string {
	if w < 10 {
		return nil
	}
	out := []string{m.styles.PanelTitle.Render(truncate("a continuación", w))}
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
		if meta := items[i].Song.Artist; meta != "" {
			line += " · " + meta
		}
		out = append(out, truncateWidth(style.Render(line), w))
	}
	if len(out) == 1 {
		out = append(out, m.styles.Dimmed.Render("la cola está vacía"))
	}
	return out
}

// spectrumRows folds the 96 analysed bands into the columns available and draws
// `rows` stacked rows of blocks. Max, not average: averaging hides the peaks
// that make a spectrum read as music instead of as a wall.
func (m Model) spectrumRows(w, rows int) []string {
	out := make([]string, rows)
	if w < 2 || rows < 1 {
		return out
	}
	grid := make([][]rune, rows)
	for r := range grid {
		grid[r] = make([]rune, w)
		for x := range grid[r] {
			grid[r][x] = ' '
		}
	}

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
		level := int(peak * float32(rows*len(spectrumBlocks)))
		if level > rows*len(spectrumBlocks) {
			level = rows * len(spectrumBlocks)
		}
		for r := 0; r < rows; r++ {
			// Sub-cells available in this row, counted from the floor up.
			cell := level - (rows-1-r)*len(spectrumBlocks)
			switch {
			case cell <= 0:
			case cell >= len(spectrumBlocks):
				grid[r][x] = '█'
			default:
				grid[r][x] = spectrumBlocks[cell-1]
			}
		}
	}

	for r := range grid {
		out[r] = m.styles.ProgressFilled.Render(string(grid[r]))
	}
	return out
}

// padCells makes s exactly w display cells wide, clipping styled text first.
func padCells(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = truncateWidth(s, w)
	if gap := w - lipgloss.Width(s); gap > 0 {
		s += strings.Repeat(" ", gap)
	}
	return s
}

// lineAt is a bounds-safe slice read for the fixed-height columns.
func lineAt(lines []string, i int) string {
	if i < 0 || i >= len(lines) {
		return ""
	}
	return lines[i]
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

// playStatus is the snapshot the big player draws from, so a render never
// takes the player lock three times for the same frame.
type playStatus struct {
	Title, Artist, Album, Source string
	Elapsed, Duration            float64
	Bitrate                      int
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
	st.Bitrate = s.Bitrate
	st.Paused = s.State != player.StatePlaying
	if st.Title == "" {
		st.Title = m.lastSong.Title
		st.Artist = m.lastSong.Artist
		st.Album = m.lastSong.Album
	}
	if st.Bitrate == 0 {
		st.Bitrate = m.lastSong.Bitrate
	}
	return st
}

func lipglossWidth(s string) int { return lipgloss.Width(s) }
