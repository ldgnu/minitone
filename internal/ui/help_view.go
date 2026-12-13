package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// The help overlay at 78×22 is a command menu, not a printed cheat sheet: the
// list comes from the KeyMap, j/k pick a row and enter runs the same action as
// the key. The compact fallback uses the same list in the body (panels.go).
const (
	helpModalW = 78
	helpModalH = 22
)

// openHelpMenu resets the menu and remembers where the keyboard was, so
// closing it returns to the screen that was open when `?` was pressed.
func (m *Model) openHelpMenu() {
	if m.panel != PanelHelp {
		m.focusBeforePanel = m.focus
	}
	m.panel = PanelHelp
	m.helpFilter = ""
	m.helpEditing = false
	m.helpCursorToFirst()
}

func (m *Model) closeHelpMenu() {
	m.panel = PanelNone
	m.focus = m.focusBeforePanel
	m.helpFilter = ""
	m.helpEditing = false
}

// handleHelpMenuKey is the modal's small state machine: j/k move, / filters,
// enter executes, esc clears the filter or closes, q closes.
func (m Model) handleHelpMenuKey(key string) (tea.Model, tea.Cmd) {
	k := m.keys

	if m.helpEditing {
		switch key {
		case k.Enter.key:
			// The filter is already live; enter just stops typing.
			m.helpEditing = false
			return m, nil
		case k.Esc.key:
			m.helpFilter = ""
			m.helpEditing = false
			m.helpCursorToFirst()
			return m, nil
		case backspaceKey:
			if r := []rune(m.helpFilter); len(r) > 0 {
				m.helpFilter = string(r[:len(r)-1])
			}
			m.helpCursorToFirst()
			return m, nil
		}
		if key == "space" {
			key = " "
		}
		if isPrintable(key) {
			m.helpFilter += key
			m.helpCursorToFirst()
		}
		return m, nil
	}

	switch key {
	case k.Esc.key:
		if m.helpFilter != "" {
			m.helpFilter = ""
			m.helpCursorToFirst()
			return m, nil
		}
		m.closeHelpMenu()
	case k.QuitKey.key, k.HelpKey.key, k.Help.key, k.HelpAlt.key:
		m.closeHelpMenu()
	case "/":
		m.helpEditing = true
	case "j", "down":
		m.moveHelpCursor(1)
	case "k", "up":
		m.moveHelpCursor(-1)
	case "g", "home":
		m.helpCursorToFirst()
	case "G", "end":
		m.helpCursorToLast()
	case k.Enter.key:
		if c, ok := m.helpSelectedCommand(); ok {
			return m, m.executeHelpCommand(c)
		}
	}
	return m, nil
}

// renderHelpModal returns exactly h lines of w cells: a bordered menu with the
// filter line, the group bar, the visible commands and the footer.
func (m Model) renderHelpModal(w, h int) []string {
	body := m.helpMenuInterior(maxInt(w-2, 1), maxInt(h-2, 0))
	return m.panelBoxLines("atajos", body, w, h, true)
}

// helpMenuInterior builds the menu body shared by the modal and the compact
// in-body panel.
func (m Model) helpMenuInterior(w, h int) []string {
	if w < 1 {
		w = 1
	}
	if h <= 0 {
		return nil
	}
	if h == 1 {
		return []string{m.helpFilterLine(w)}
	}
	if h == 2 {
		return []string{m.helpFilterLine(w), m.helpMenuFooter(w)}
	}

	lines := make([]string, 0, h)
	lines = append(lines, m.helpFilterLine(w))
	lines = append(lines, m.helpGroupBar(w))

	listH := h - 3 // filter + group bar + footer
	entries := m.helpEntries()
	if listH > 0 {
		if len(entries) == 0 {
			lines = append(lines, m.styles.Dimmed.Render(
				truncate(" sin comandos para «"+m.helpFilter+"»", w)))
		} else {
			start, end := window(m.panelCursor, len(entries), listH)
			// Keep the heading above the selected row visible when the window
			// starts on a command.
			if start > 0 && entries[start].cmd != nil && entries[start-1].heading != "" {
				start--
				if end > start {
					end--
				}
			}
			for i := start; i < end; i++ {
				lines = append(lines, m.helpEntryLine(entries[i], i == m.panelCursor, w))
			}
		}
	}
	for len(lines) < h-1 {
		lines = append(lines, "")
	}
	if len(lines) < h {
		lines = append(lines, m.helpMenuFooter(w))
	}
	if len(lines) > h {
		lines = lines[:h]
	}
	return lines
}

func (m Model) helpFilterLine(w int) string {
	count := len(m.helpFilteredCommands())
	if m.helpEditing {
		line := m.styles.SearchBox.Render(" › " + m.helpFilter + "█")
		rest := m.styles.Dimmed.Render(fmt.Sprintf("  · %d", count))
		return truncateWidth(line+rest, w)
	}
	if m.helpFilter != "" {
		return truncateWidth(m.styles.Dimmed.Render(fmt.Sprintf(
			" / %s · %d comando%s", m.helpFilter, count, plural(count))), w)
	}
	return truncateWidth(m.styles.Dimmed.Render(fmt.Sprintf(
		" / filtrar · %d comandos", count)), w)
}

func (m Model) helpGroupBar(w int) string {
	groups := []commandGroup{groupPlayback, groupNavigate, groupSources, groupEQ}
	active := commandGroup("")
	if c, ok := m.helpSelectedCommand(); ok {
		active = c.group
	}
	parts := make([]string, 0, len(groups))
	for _, g := range groups {
		label := string(g)
		if g == active {
			parts = append(parts, m.styles.Group.Render(label))
			continue
		}
		parts = append(parts, m.styles.Dimmed.Render(label))
	}
	return truncateWidth(" "+strings.Join(parts, m.styles.Dimmed.Render(" · ")), w)
}

func (m Model) helpEntryLine(e helpMenuEntry, selected bool, w int) string {
	if e.cmd == nil {
		return m.styles.Group.Render(truncate("  ── "+string(e.heading)+" ──", w))
	}

	keyW := m.helpKeyWidth(w)
	applies := m.commandApplies(*e.cmd)
	keyStyle := m.styles.HintKey
	labelStyle := m.styles.HintText
	if !applies {
		keyStyle = m.styles.ChipOff
		labelStyle = m.styles.ChipOff
	}
	mark := "  "
	if selected {
		mark = m.styles.CursorMark.Render("▸ ")
		labelStyle = m.styles.Selected
		if !applies {
			labelStyle = m.styles.ChipOff
		}
	}
	keyCol := padCells(keyStyle.Render(truncate(e.cmd.displayKeys(), keyW)), keyW)
	labelW := maxInt(w-2-keyW-1, 4)
	label := labelStyle.Render(truncate(e.cmd.label, labelW))
	return truncateWidth(mark+keyCol+" "+label, w)
}

func (m Model) helpKeyWidth(w int) int {
	keyW := 4
	for _, c := range m.keys.commandCatalog() {
		if n := lipgloss.Width(c.displayKeys()); n > keyW {
			keyW = n
		}
	}
	limit := w - 10
	if limit < 4 {
		limit = 4
	}
	if keyW > limit {
		keyW = limit
	}
	if keyW > 19 {
		keyW = 19
	}
	return keyW
}

// helpMenuFooter spells out the menu controls. It keeps the old modal's
// "esc cerrar · ctrl+k" line so the menu and the main footer read the same.
func (m Model) helpMenuFooter(w int) string {
	if m.helpEditing {
		line := m.styles.HintKey.Render(m.keys.Enter.key) +
			m.styles.Dimmed.Render(" aplicar · ") +
			m.styles.HintKey.Render(m.keys.Esc.key) +
			m.styles.Dimmed.Render(" limpiar")
		return truncateWidth(" "+line, w)
	}
	line := m.styles.HintKey.Render(m.keys.Enter.key) +
		m.styles.Dimmed.Render(" ejecutar · ") +
		m.styles.HintKey.Render("/") +
		m.styles.Dimmed.Render(" filtrar · ") +
		m.styles.HintKey.Render(m.keys.Esc.key) +
		m.styles.Dimmed.Render(" cerrar · ") +
		m.styles.HintKey.Render(m.keys.HelpAlt.key)
	return truncateWidth(" "+line, w)
}

// renderHelpPanel is the compact fallback: the same menu, without the border,
// in the body. It returns exactly h lines.
func (m Model) renderHelpPanel(w, h int) string {
	if h <= 0 {
		return ""
	}
	lines := make([]string, 0, h)
	lines = append(lines, m.styles.PanelTitle.Render(truncate(" Comandos", w)))
	if h > 1 {
		lines = append(lines, m.helpMenuInterior(w, h-1)...)
	}
	if len(lines) > h {
		lines = lines[:h]
	}
	return strings.Join(lines, "\n")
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
