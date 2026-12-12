package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ldgnu/minitone/internal/eq"
)

// ctrl+e opens the 10-band equalizer. The cursor covers the preamp (slot 0)
// and the ten bands (1..10); edits live in eqDraft until enter applies and
// persists them. esc throws the draft away.
func (m Model) renderEQPanel(w, h int) string {
	rows := make([]string, 0, 1+eq.BandCount)
	rows = append(rows, m.eqRow("preamp", m.eqDraft.Preamp, m.eqCursor == 0, w))
	for i, hz := range eq.Frequencies {
		rows = append(rows, m.eqRow(fmt.Sprintf("%d Hz", hz), m.eqDraft.Gains[i], m.eqCursor == i+1, w))
	}

	lines := []string{m.styles.PanelTitle.Render(" ecualizador")}
	visible := h - 2 // title + preset line
	if visible < 1 {
		visible = 1
	}
	start, end := window(m.eqCursor, len(rows), visible)
	for i := start; i < end; i++ {
		lines = append(lines, truncateWidth(rows[i], w))
	}

	preset := m.eqDraft.Preset
	if preset == "" {
		preset = "flat"
	}
	lines = append(lines, m.styles.Dimmed.Render(" preset: ")+m.styles.HintKey.Render(preset))
	return padBlockLines(lines, h)
}

func (m Model) eqRow(label string, gain int, selected bool, w int) string {
	mark := "  "
	style := m.styles.Item
	if selected {
		mark = m.styles.CursorMark.Render("▸ ")
		style = m.styles.Selected
	}

	const labelW = 8
	text := truncate(label, labelW)
	text += strings.Repeat(" ", maxInt(labelW-lipglossWidth(text), 0))
	value := fmt.Sprintf("%+d dB", gain)
	if gain == 0 {
		value = "0 dB"
	}
	value = fmt.Sprintf("%6s", value)

	barW := w - 2 - labelW - 6 - 2
	if barW < 5 {
		barW = 5
	}
	if barW%2 == 0 {
		barW--
	}
	return style.Render(mark+text) + m.styles.Dimmed.Render(value) + " " + m.eqBar(gain, barW)
}

// eqBar is a bipolar meter: the centre is 0 dB, boosts fill to the right and
// cuts fill to the left.
func (m Model) eqBar(gain, w int) string {
	if w < 5 {
		w = 5
	}
	half := w / 2
	n := gain * half / eq.MaxDB
	var b strings.Builder
	for i := 0; i < half; i++ {
		b.WriteString(m.eqCell(n < 0 && i >= half+n))
	}
	b.WriteString(m.styles.Dimmed.Render("│"))
	for i := 0; i < half; i++ {
		b.WriteString(m.eqCell(n > 0 && i < n))
	}
	return b.String()
}

func (m Model) eqCell(on bool) string {
	if on {
		return m.styles.ProgressFilled.Render("█")
	}
	return m.styles.ProgressEmpty.Render("░")
}

func (m Model) handleEQPanelKey(key string) (tea.Model, tea.Cmd) {
	k := m.keys
	switch key {
	case "left", "h":
		m.adjustEQ(1)
	case "right", "l":
		m.adjustEQ(-1)
	case "up", "k":
		if m.eqCursor > 0 {
			m.eqCursor--
		}
	case "down", "j":
		if m.eqCursor < eq.BandCount {
			m.eqCursor++
		}
	case "p":
		p := eq.Next(m.eqDraft.Preset)
		m.eqDraft.Preset = p.Name
		m.eqDraft.Gains = p.Gains
		m.eqDraft.Preamp = p.Preamp
	case k.Enter.key:
		return m.saveEQPanel()
	case k.Esc.key, k.EQ.key:
		m.panel = m.panelBeforeEQ
		m.eqDraft = m.eq
	}
	return m, nil
}

func (m *Model) adjustEQ(delta int) {
	if m.eqCursor == 0 {
		m.eqDraft.Preamp = clampEQ(m.eqDraft.Preamp + delta)
		return
	}
	i := m.eqCursor - 1
	if i < 0 || i >= eq.BandCount {
		return
	}
	m.eqDraft.Gains[i] = clampEQ(m.eqDraft.Gains[i] + delta)
	m.eqDraft.Preset = "custom"
}

func clampEQ(v int) int {
	if v < eq.MinDB {
		return eq.MinDB
	}
	if v > eq.MaxDB {
		return eq.MaxDB
	}
	return v
}

func (m Model) saveEQPanel() (tea.Model, tea.Cmd) {
	m.eq = m.eqDraft
	if m.player != nil {
		m.player.SetEQ(m.eq.Gains, m.eq.Preamp)
	}
	if m.saveEQ != nil {
		if err := m.saveEQ(m.eq); err != nil {
			m.notice = errorNotice("no pude guardar el eq", errText(err), "")
			return m, nil
		}
	}
	m.notice = okNotice("eq: "+m.eq.Preset, "", "")
	return m, nil
}
