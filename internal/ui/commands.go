package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ldgnu/minitone/internal/models"
)

// commandGroup is the menu section a command belongs to. The order of the
// constants is the order the help menu and the old help columns used.
type commandGroup string

const (
	groupPlayback commandGroup = "reproducir"
	groupNavigate commandGroup = "navegar"
	groupSources  commandGroup = "fuentes y listas"
	groupEQ       commandGroup = "eq"
)

// command is one row of the help menu.
//
// The KeyMap stays the source of truth for the key and the label; this table
// only says which action the key runs, how aliases are displayed and where the
// row belongs. Both the menu and the compact in-body help read it, so a
// command cannot exist in one and be missing from the other.
type command struct {
	actions []action
	key     string // primary key, "" for an action with no binding
	keys    string // display override for aliases ("? / ctrl+k")
	label   string
	group   commandGroup
}

func (c command) displayKeys() string {
	if c.keys != "" {
		return c.keys
	}
	if c.key == "" {
		return ""
	}
	return helpLabel(binding{key: c.key})
}

func (c command) primary() action {
	if len(c.actions) == 0 {
		return actNone
	}
	return c.actions[0]
}

// commandCatalog is the single ordered command list. It covers every action in
// the KeyMap, grouped in the four sections the help overlay has always used.
func (k KeyMap) commandCatalog() []command {
	return []command{
		// ── reproducir ──
		{[]action{actPause}, k.Space.key, "space", "play/pausa", groupPlayback},
		{[]action{actPrev}, "", "< / , / ctrl+←", "anterior", groupPlayback},
		{[]action{actNext}, "", "> / . / ctrl+→", "siguiente", groupPlayback},
		{[]action{actSeekBack}, k.Left.key, "", "seek ±5s", groupPlayback},
		{[]action{actSeekFwd}, k.Right.key, "", "seek ±5s", groupPlayback},
		{[]action{actSeekBack30}, k.SeekBack30.key, "shift+←", "seek ±30s", groupPlayback},
		{[]action{actSeekFwd30}, k.SeekFwd30.key, "shift+→", "seek ±30s", groupPlayback},
		{[]action{actVolumeUp}, k.Plus.key, "", "volumen +", groupPlayback},
		{[]action{actVolumeDown}, k.Minus.key, "", "volumen -", groupPlayback},
		{[]action{actMute}, "\\", "\\", "mute", groupPlayback},
		{[]action{actStop}, "", "", "stop", groupPlayback},
		{[]action{actCycleRepeat}, k.Repeat.key, "", "repeat off → all → one", groupPlayback},
		{[]action{actToggleShuffle}, k.Shuffle.key, "", "shuffle", groupPlayback},

		// ── navegar ──
		{[]action{actPlay}, k.Enter.key, "", "abrir un disco o playlist · reproducir un tema", groupNavigate},
		{[]action{actEnqueue}, k.EnqueueChord.key, "", "agregar a la cola", groupNavigate},
		{[]action{actEnqueueAll}, "", "", "agregar todo lo de la lista", groupNavigate},
		{[]action{actQueueNext}, "", "", "siguiente", groupNavigate},
		{[]action{actQueueLast}, "", "", "al final", groupNavigate},
		{[]action{actGoAlbum}, k.AlbumChord.key, "", "ir al disco del tema", groupNavigate},
		{[]action{actGoArtist}, k.ArtistChord.key, "", "ir al artista del tema", groupNavigate},
		{[]action{actFavorite}, k.FavoriteMark.key, "", "marcar/desmarcar favorito", groupNavigate},
		{[]action{actDetails}, "", "", "detalles del tema", groupNavigate},
		{[]action{actDelete}, k.DeleteChord.key, "", "sacar el tema de la lista actual", groupNavigate},
		{[]action{actClearQueue}, "", "", "vaciar la cola (a propósito)", groupNavigate},
		{[]action{actMoveUp}, "", "", "mover en la cola (arriba)", groupNavigate},
		{[]action{actMoveDown}, "", "", "mover en la cola (abajo)", groupNavigate},
		{[]action{actPlayer}, k.Player.key, "ctrl+b / ctrl+x", "player grande + espectro", groupNavigate},
		{[]action{actToggleGrid}, "", "", "grilla de carátulas", groupNavigate},

		// ── fuentes y listas ──
		{[]action{actQueue}, k.Queue.key, "", "Cola", groupSources},
		{[]action{actFavorites}, k.Favorites.key, "", "Favoritos", groupSources},
		{[]action{actHistory}, k.History.key, "", "Historial", groupSources},
		{[]action{actLibrary}, k.Library.key, "", "Biblioteca", groupSources},
		{[]action{actPlaylists}, k.Playlists.key, "", "Playlists", groupSources},
		{[]action{actApple}, k.Apple.key, "", "Apple Music", groupSources},
		{[]action{actSources}, k.Sources.key, "", "fuentes", groupSources},
		{[]action{actRescan}, k.Rescan.key, "", "reescanear biblioteca", groupSources},
		{[]action{actCycleTheme}, k.Theme.key, "", "cambiar tema", groupSources},
		{[]action{actToggleVideo}, k.Video.key, "", "modo video", groupSources},
		{[]action{actHelpKey, actHelp}, k.HelpKey.key, "? / ctrl+k / ctrl+/", "esta ayuda", groupSources},
		{[]action{actQuit}, k.QuitKey.key, "q / ctrl+c", "salir", groupSources},

		// ── eq ──
		{[]action{actEQ}, k.EQ.key, "", "ecualizador de 10 bandas", groupEQ},
	}
}

// helpFilteredCommands returns the catalogue narrowed by the menu filter.
func (m Model) helpFilteredCommands() []command {
	all := m.keys.commandCatalog()
	q := strings.ToLower(strings.TrimSpace(m.helpFilter))
	if q == "" {
		return all
	}
	out := make([]command, 0, len(all))
	for _, c := range all {
		hay := strings.ToLower(c.label + " " + c.displayKeys() + " " + string(c.group))
		if strings.Contains(hay, q) {
			out = append(out, c)
		}
	}
	return out
}

// helpMenuEntry is a rendered menu line: a group heading or a command.
type helpMenuEntry struct {
	heading commandGroup
	cmd     *command
}

func (m Model) helpEntries() []helpMenuEntry {
	cmds := m.helpFilteredCommands()
	out := make([]helpMenuEntry, 0, len(cmds)+4)
	last := commandGroup("")
	for i := range cmds {
		if cmds[i].group != last {
			out = append(out, helpMenuEntry{heading: cmds[i].group})
			last = cmds[i].group
		}
		out = append(out, helpMenuEntry{cmd: &cmds[i]})
	}
	return out
}

func (m Model) helpSelectedCommand() (command, bool) {
	entries := m.helpEntries()
	if m.panelCursor < 0 || m.panelCursor >= len(entries) || entries[m.panelCursor].cmd == nil {
		return command{}, false
	}
	return *entries[m.panelCursor].cmd, true
}

func (m *Model) helpCursorToFirst() {
	entries := m.helpEntries()
	for i, e := range entries {
		if e.cmd != nil {
			m.panelCursor = i
			return
		}
	}
	m.panelCursor = 0
}

func (m *Model) helpCursorToLast() {
	entries := m.helpEntries()
	for i := len(entries) - 1; i >= 0; i-- {
		if entries[i].cmd != nil {
			m.panelCursor = i
			return
		}
	}
	m.panelCursor = 0
}

// moveHelpCursor moves to the next selectable row, skipping group headings.
func (m *Model) moveHelpCursor(delta int) {
	entries := m.helpEntries()
	if len(entries) == 0 {
		m.panelCursor = 0
		return
	}
	i := m.panelCursor
	for {
		i += delta
		if i < 0 || i >= len(entries) {
			return
		}
		if entries[i].cmd != nil {
			m.panelCursor = i
			return
		}
	}
}

// commandApplies reports whether a command makes sense on the screen under the
// menu. The menu keeps every row visible (it is also the documentation) but
// draws the unavailable ones dim and refuses to run them, so a destructive key
// cannot fire from a context where it would be a no-op or the wrong target.
func (m Model) commandApplies(c command) bool {
	a := c.primary()
	list := m.focus == FocusList
	sel := m.selectedTabSong() != nil

	switch a {
	case actPlay:
		return sel
	case actEnqueue, actQueueNext, actQueueLast:
		return list && sel
	case actEnqueueAll:
		return list && m.tab == tabAll && m.search.total() > 0
	case actFavorite:
		return list && (sel || !m.currentSong().Missing())
	case actDetails:
		return list && sel
	case actDelete:
		if !list {
			return false
		}
		return (m.tab == tabQueue || m.tab == tabFavorites || m.tab == tabHistory) && len(m.tabRows()) > 0
	case actClearQueue:
		return list && m.queue != nil && m.queue.Len() > 0
	case actMoveUp, actMoveDown:
		return list && m.tab == tabQueue && m.queue != nil && m.queue.Len() > 1
	case actGoAlbum:
		return list && m.jumpField(func(s models.Song) string { return s.Album }) != ""
	case actGoArtist:
		return list && m.jumpField(artistOfSong) != ""
	case actPause, actStop, actSeekBack, actSeekFwd, actSeekBack30, actSeekFwd30, actVolumeUp, actVolumeDown:
		return m.player != nil
	case actApple:
		return m.appleConnect != nil
	case actRescan:
		return m.libraryScanner != nil
	case actPlaylists:
		return m.playls != nil && m.playls.Len() > 0
	case actToggleGrid:
		return m.tabIsCatalog() && m.apple.open == nil
	}
	return true
}

// runAction is the menu's dispatcher. It mirrors the action switches behind
// handleGlobalKey/handleListKey, but without the "is this a printable key?"
// questions: a menu command always means its action.
func (m *Model) runAction(a action) tea.Cmd {
	switch a {
	case actPlay:
		return m.enterCmd()
	case actPause:
		return m.togglePause()
	case actStop:
		m.stop()
	case actNext:
		return m.playNext()
	case actPrev:
		return m.playPrev()
	case actEnqueue:
		m.enqueueSelected()
	case actEnqueueAll:
		m.enqueueAll()
	case actQueueNext:
		m.queueNextSelected()
	case actQueueLast:
		m.queueLastSelected()
	case actGoAlbum:
		return m.jumpToAlbum()
	case actGoArtist:
		return m.jumpToArtist()
	case actFavorite:
		m.toggleFavorite()
	case actDetails:
		m.showDetails()
	case actDelete:
		if m.tab == tabQueue {
			m.requestRemoveFromTab()
		} else {
			m.removeFromTab()
		}
	case actClearQueue:
		m.requestClearQueueWith(m.keys.DeleteChord.key)
	case actMoveUp:
		m.moveQueueItem(-1)
	case actMoveDown:
		m.moveQueueItem(1)
	case actVolumeUp:
		m.changeVolume(5)
	case actVolumeDown:
		m.changeVolume(-5)
	case actMute:
		m.toggleMute()
	case actSeekFwd:
		if m.player != nil {
			m.player.Seek(5)
		}
	case actSeekBack:
		if m.player != nil {
			m.player.Seek(-5)
		}
	case actSeekFwd30:
		if m.player != nil {
			m.player.Seek(30)
		}
	case actSeekBack30:
		if m.player != nil {
			m.player.Seek(-30)
		}
	case actCycleTheme:
		m.toggleTheme()
	case actCycleRepeat:
		m.cycleRepeat()
	case actToggleShuffle:
		m.toggleShuffle()
	case actToggleVideo:
		m.toggleVideo()
	case actToggleGrid:
		if m.tabIsCatalog() && m.apple.open == nil {
			m.grid = !m.grid
		}
	case actQueue:
		return m.switchTab(tabQueue)
	case actFavorites:
		return m.switchTab(tabFavorites)
	case actHistory:
		return m.switchTab(tabHistory)
	case actLibrary:
		return m.openPanelCmd(PanelLibrary)
	case actPlaylists:
		return m.openPanelCmd(PanelPlaylists)
	case actHelp, actHelpKey:
		m.openHelpMenu()
	case actApple:
		return m.connectApple()
	case actPlayer:
		if m.bigPlayer {
			m.closePlayer()
			return nil
		}
		return m.openPlayer()
	case actSources:
		if m.panel != PanelSources {
			m.panelBeforeSources = m.panel
		}
		m.panel = PanelSources
		m.panelCursor = 0
		m.srcEdit = sourceEdit{}
	case actEQ:
		if m.panel != PanelEQ {
			m.panelBeforeEQ = m.panel
		}
		m.panel = PanelEQ
		m.eqDraft = m.eq
		m.eqCursor = 0
	case actRescan:
		m.startScanCmd()
	case actQuit:
		m.saveSession()
		return tea.Quit
	}
	return nil
}

// executeHelpCommand closes the menu, restores the screen that was open and
// runs the command there. It refuses rows the command bar marked unavailable.
func (m *Model) executeHelpCommand(c command) tea.Cmd {
	if !m.commandApplies(c) {
		return nil
	}
	m.closeHelpMenu()
	return m.runAction(c.primary())
}
