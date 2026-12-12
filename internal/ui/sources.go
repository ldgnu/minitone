package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ldgnu/minitone/internal/search"
)

// The ctrl+g sources panel: the one door to configuration. It lists every
// source (configured or not) and the four settings minitone can change without
// a generic settings system: the Navidrome endpoint and the local library
// paths. The panel edits a copy; SaveSources persists and hot-applies it.

type sourceEdit struct {
	active bool
	field  int
	buf    []rune
}

const (
	sourceRows   = 5
	sourceFields = 4
)

var sourceRowNames = [sourceRows]string{
	search.SourceYouTube,
	search.SourceRadio,
	search.SourceNavidrome,
	search.SourceLibrary,
	search.SourceApple,
}

var sourceFieldNames = [sourceFields]string{
	"navidrome_url",
	"navidrome_user",
	"navidrome_pass",
	"library_paths",
}

// configuredSourceNames is what the welcome shows: only sources that are
// actually usable. YouTube and Radio are always there; Navidrome needs a URL,
// the local library needs folders, Apple needs a live connection.
func (m Model) configuredSourceNames() []string {
	names := []string{search.SourceYouTube, search.SourceRadio}
	if m.srcCfg.NavidromeURL != "" {
		names = append(names, search.SourceNavidrome)
	}
	if m.libraryScanner != nil && len(m.libraryScanner.Dirs()) > 0 {
		names = append(names, search.SourceLibrary)
	}
	if m.appleOK != nil && m.appleOK() {
		names = append(names, search.SourceApple)
	}
	return names
}

// sourceStatusText is the panel/welcome wording. It never uses ✕: an
// unconfigured source is a state, not an error.
func (m Model) sourceStatusText(name string) string {
	switch name {
	case search.SourceYouTube:
		if m.ytdlpMissing {
			return "falta yt-dlp"
		}
		return "listo"
	case search.SourceRadio:
		return "listo"
	case search.SourceNavidrome:
		if m.srcCfg.NavidromeURL == "" {
			return "sin configurar"
		}
		if m.sourceByName(name) == nil {
			return "configurado · sin probar"
		}
	case search.SourceLibrary:
		if m.libraryScanner == nil || len(m.libraryScanner.Dirs()) == 0 {
			return "sin configurar"
		}
	case search.SourceApple:
		if m.appleOK == nil || !m.appleOK() {
			return "no conectado"
		}
		return "conectado"
	}
	status, _ := m.sourceStatus(name)
	return status
}

func (m Model) sourceByName(name string) *search.Source {
	for i := range m.sources {
		if m.sources[i].Name == name {
			return &m.sources[i]
		}
	}
	return nil
}

func (m Model) sourceAccessLine() string {
	return m.styles.Dimmed.Render("fuentes · ") + m.styles.HintKey.Render(m.keys.Sources.key)
}

// ── panel ───────────────────────────────────────────────────────────────────

func (m Model) renderSourcesPanel(w, h int) string {
	rows := make([]string, 0, sourceRows+sourceFields)
	for i, name := range sourceRowNames {
		rows = append(rows, m.sourceRowLine(name, i == m.panelCursor))
	}
	for f := 0; f < sourceFields; f++ {
		rows = append(rows, m.sourceFieldLine(w, f, sourceRows+f == m.panelCursor))
	}

	lines := []string{m.styles.PanelTitle.Render(" fuentes")}
	visible := h - 1
	if visible < 1 {
		visible = 1
	}
	start, end := window(m.panelCursor, len(rows), visible)
	for i := start; i < end; i++ {
		lines = append(lines, truncateWidth(rows[i], w))
	}
	return padBlockLines(lines, h)
}

func (m Model) sourceRowLine(name string, selected bool) string {
	mark := "  "
	style := m.styles.Item
	if selected {
		mark = m.styles.CursorMark.Render("▸ ")
		style = m.styles.Selected
	}
	return style.Render(mark+sourceAlias(name)) +
		m.styles.Dimmed.Render(" · "+m.sourceStatusText(name))
}

func (m Model) sourceFieldLine(w int, field int, selected bool) string {
	mark := "  "
	style := m.styles.Item
	if selected {
		mark = m.styles.CursorMark.Render("▸ ")
		style = m.styles.Selected
	}

	value := m.sourceFieldValue(field)
	if m.srcEdit.active && m.srcEdit.field == field {
		if field == 2 {
			if len(m.srcEdit.buf) == 0 {
				value = "▌"
			} else {
				value = "••••▌" // never draw the password
			}
		} else {
			value = truncateTail(string(m.srcEdit.buf)+"▌", maxInt(w/2, 8))
		}
	}

	line := style.Render(mark + sourceFieldNames[field])
	if value != "" {
		line += m.styles.Dimmed.Render("  " + value)
	}
	return line
}

func (m Model) sourceFieldValue(field int) string {
	switch field {
	case 0:
		return m.srcCfg.NavidromeURL
	case 1:
		return m.srcCfg.NavidromeUser
	case 2:
		if m.srcCfg.NavidromePass != "" {
			return "••••"
		}
		return ""
	case 3:
		return strings.Join(m.srcCfg.LibraryPaths, ":")
	}
	return ""
}

func truncateTail(s string, w int) string {
	if w <= 0 {
		return ""
	}
	for len([]rune(s)) > 0 && lipglossWidth(s) > w {
		r := []rune(s)
		s = string(r[1:])
	}
	return s
}

// ── input ───────────────────────────────────────────────────────────────────

func (m Model) handleSourcesPanelKey(key string) (tea.Model, tea.Cmd) {
	k := m.keys

	if m.srcEdit.active {
		switch key {
		case k.Enter.key:
			return m.commitSourceEdit()
		case k.Esc.key:
			m.srcEdit = sourceEdit{}
			return m, nil
		case backspaceKey:
			if n := len(m.srcEdit.buf); n > 0 {
				m.srcEdit.buf = m.srcEdit.buf[:n-1]
			}
			return m, nil
		}
		if isPrintable(key) {
			m.srcEdit.buf = append(m.srcEdit.buf, []rune(key)...)
		}
		return m, nil
	}

	n := m.panelLen()
	switch key {
	case "up", "k":
		m.panelCursor = clampIndex(m.panelCursor-1, n)
	case "down", "j":
		m.panelCursor = clampIndex(m.panelCursor+1, n)
	case "home", "g":
		m.panelCursor = 0
	case "end", "G":
		m.panelCursor = maxInt(n-1, 0)
	case k.Enter.key:
		if m.panelCursor >= sourceRows {
			m.startSourceEdit(m.panelCursor - sourceRows)
		}
	case k.Apple.key:
		return m, m.connectApple()
	case k.Sources.key, k.Esc.key:
		m.panel = m.panelBeforeSources
		m.srcEdit = sourceEdit{}
	}
	return m, nil
}

func (m *Model) startSourceEdit(field int) {
	if field < 0 || field >= sourceFields {
		return
	}
	m.srcEdit = sourceEdit{active: true, field: field}
	switch field {
	case 0:
		m.srcEdit.buf = []rune(m.srcCfg.NavidromeURL)
	case 1:
		m.srcEdit.buf = []rune(m.srcCfg.NavidromeUser)
	case 2:
		// Empty on purpose: the stored password is kept unless something new
		// is typed.
	case 3:
		m.srcEdit.buf = []rune(strings.Join(m.srcCfg.LibraryPaths, ":"))
	}
}

func (m Model) commitSourceEdit() (tea.Model, tea.Cmd) {
	field := m.srcEdit.field
	val := string(m.srcEdit.buf)
	switch field {
	case 0:
		m.srcCfg.NavidromeURL = strings.TrimSpace(val)
	case 1:
		m.srcCfg.NavidromeUser = strings.TrimSpace(val)
	case 2:
		if val != "" {
			m.srcCfg.NavidromePass = val
		}
	case 3:
		m.srcCfg.LibraryPaths = splitSourcePaths(val)
	}
	m.srcEdit = sourceEdit{}

	msg := "configuración guardada"
	if m.saveSources != nil {
		var err error
		msg, err = m.saveSources(m.srcCfg)
		if err != nil {
			m.notice = errorNotice("no pude guardar la config", errText(err), "")
			return m, nil
		}
	}
	if msg == "" {
		msg = "configuración guardada"
	}

	var cmd tea.Cmd
	if field == 3 && m.libraryScanner != nil {
		cmd = m.startScan()
		msg += " · escaneando biblioteca…"
	}
	m.notice = okNotice(msg, "", "")
	if m.sm != nil {
		m.sources = m.sm.Describe()
	}
	return m, cmd
}

func splitSourcePaths(s string) []string {
	out := make([]string, 0, 4)
	for _, p := range strings.Split(s, ":") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
