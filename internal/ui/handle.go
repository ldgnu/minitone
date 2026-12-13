package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// handleKey is the single entry point for keyboard input.
//
// There is exactly one dispatcher (the old code had two, and the second one
// was unreachable). Context decides the meaning:
//
//	panel open   → panel keys
//	esc          → always "cancel / go back"
//	global keys  → playback + panel switches (ctrl combos, enter, space, arrows)
//	focus=search → every printable key is typed
//	focus=list   → single-key actions (f a d i c J K n p …); any other printable
//	               key falls back to typing, so a search term can still contain
//	               "s", "d", "n"…
func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	k := m.keys

	// ctrl+c always quits, whatever the context.
	if key == k.Quit.key {
		m.saveSession()
		return m, tea.Quit
	}

	// A pending destructive confirmation is resolved before any context: the
	// same key executes it, esc cancels and is consumed, any other key cancels
	// and then does its normal job.
	if m.confirm.kind != confirmNone {
		if m.confirm.active(time.Now()) && key == m.confirm.key {
			kind := m.confirm.kind
			m.confirm = confirmState{}
			m.runConfirm(kind)
			return m, nil
		}
		m.confirm = confirmState{}
		if key == k.Esc.key {
			return m, nil
		}
	}

	// The help filter is a literal text field: while it is open every key,
	// including ctrl+g/ctrl+e, belongs to it.
	if m.panel == PanelHelp && m.helpEditing {
		return m.handlePanelKey(key)
	}

	// ctrl+g toggles the source configuration panel from anywhere, including
	// over another panel: it is the one settings door.
	if key == k.Sources.key && m.panel != PanelSources {
		m.panelBeforeSources = m.panel
		m.panel = PanelSources
		m.panelCursor = 0
		m.srcEdit = sourceEdit{}
		return m, nil
	}

	if key == k.EQ.key && m.panel != PanelEQ {
		m.panelBeforeEQ = m.panel
		m.panel = PanelEQ
		m.eqDraft = m.eq
		m.eqCursor = 0
		return m, nil
	}

	// Panels are modal: Tab is the focus switch of the main view, so inside a
	// panel it does nothing. esc is the one way out, as before.
	if m.panel != PanelNone {
		return m.handlePanelKey(key)
	}

	handled, cmd, quit := m.handleGlobalKey(key)
	if quit {
		m.saveSession()
		return m, tea.Quit
	}
	if handled {
		return m, cmd
	}

	if key == k.Esc.key {
		return m, m.handleEscape()
	}

	// A retryable error takes precedence: r re-runs the action that failed
	// (search, Apple connect, library scan).
	if m.notice.active() && m.notice.retryable {
		if key == "r" && m.notice.retry != retrySession {
			return m, m.retryAction()
		}
		// "d" on the restored-session notice clears the stored session, so a
		// stale queue can be discarded with the same key that works elsewhere.
		if key == m.keys.Delete.key && m.notice.retry == retrySession {
			m.clearSession()
			return m, nil
		}
	}

	// In the main list a letter is always text: it focuses the filter and
	// inserts the rune, so typing can never delete or enqueue a row. q and g/G
	// are the documented exceptions and have already been handled above.
	if m.focus == FocusList && isLetterKey(key) && key != "g" && key != "G" {
		return m, m.handleSearchKey(key)
	}

	if m.focus == FocusList {
		return m.handleListKey(key)
	}
	return m, m.handleSearchKey(key)
}

// handleGlobalKey processes bindings that work everywhere. It reports whether
// the key was consumed, plus any command to run and whether to quit.
func (m *Model) handleGlobalKey(key string) (handled bool, cmd tea.Cmd, quit bool) {
	k := m.keys

	// "?" is checked before anything else: it is the portable help key and
	// must never end up in the query.
	if key == k.HelpKey.key && m.panel != PanelHelp {
		m.openHelpMenu()
		return true, nil, false
	}

	switch k.resolve(key) {
	case actPause:
		// Space is both "play/pause" and a character. While the search box is
		// focused it belongs to the query — otherwise "lofi girl" is
		// impossible to type.
		if m.focus == FocusSearch {
			return false, nil, false
		}
		return true, m.togglePause(), false
	case actSeekFwd:
		if m.player != nil {
			m.player.Seek(5)
		}
		return true, nil, false
	case actSeekBack:
		if m.player != nil {
			m.player.Seek(-5)
		}
		return true, nil, false
	case actSeekBack30:
		if m.player != nil {
			m.player.Seek(-30)
		}
		return true, nil, false
	case actSeekFwd30:
		if m.player != nil {
			m.player.Seek(30)
		}
		return true, nil, false
	case actVolumeUp:
		// "+" and "-" are characters too: they only control the volume when
		// they cannot be part of a search term.
		if m.focus == FocusSearch && m.search.query != "" {
			return false, nil, false
		}
		m.changeVolume(5)
		return true, nil, false
	case actVolumeDown:
		if m.focus == FocusSearch && m.search.query != "" {
			return false, nil, false
		}
		m.changeVolume(-5)
		return true, nil, false
	case actQueue:
		return true, m.switchTab(tabQueue), false
	case actFavorites:
		return true, m.switchTab(tabFavorites), false
	case actHistory:
		return true, m.switchTab(tabHistory), false
	case actLibrary:
		return true, m.openPanelCmd(PanelLibrary), false
	case actPlaylists:
		return true, m.openPanelCmd(PanelPlaylists), false
	case actEnqueue, actDelete, actGoAlbum, actGoArtist, actFavorite:
		// The row actions that moved to chords when letters became text.
		return true, m.runAction(k.resolve(key)), false
	case actHelp, actHelpKey:
		// "?" must not be swallowed by the search box: it is the help key that
		// works in every terminal (ctrl+/ is not reported by all of them).
		m.openHelpMenu()
		return true, nil, false
	case actCycleTheme:
		m.toggleTheme()
		return true, nil, false
	case actToggleVideo:
		m.toggleVideo()
		return true, nil, false
	case actCycleRepeat:
		m.cycleRepeat()
		return true, nil, false
	case actToggleShuffle:
		m.toggleShuffle()
		return true, nil, false
	case actApple:
		return true, m.connectApple(), false
	case actSources:
		if m.panel != PanelSources {
			m.panelBeforeSources = m.panel
		}
		m.panel = PanelSources
		m.panelCursor = 0
		m.srcEdit = sourceEdit{}
		return true, nil, false
	case actEQ:
		if m.panel != PanelEQ {
			m.panelBeforeEQ = m.panel
		}
		m.panel = PanelEQ
		m.eqDraft = m.eq
		m.eqCursor = 0
		return true, nil, false
	case actPlayer:
		// Growing in place, not opening a screen: the list stays where it was
		// and the player is still the same player, just taller.
		if m.bigPlayer {
			m.closePlayer()
			return true, nil, false
		}
		return true, m.openPlayer(), false
	case actRescan:
		m.startScanCmd()
		return true, nil, false
	}

	// Digits address the tabs, which is how climat makes a shelf one keypress
	// away without a menu. Only while browsing: in the filter they are text.
	if m.focus == FocusList && m.panel == PanelNone {
		if t, ok := tabByDigit(key); ok {
			return true, m.switchTab(t), false
		}
	}

	switch key {
	case k.Enter.key:
		return true, m.enterCmd(), false
	case k.Tab.key, "shift+tab":
		// Tab is the focus switch, not a tab switch: the digits 1-0 still
		// address the tabs. Both directions toggle because there are two panes.
		m.toggleFocus()
		return true, nil, false
	case "up":
		m.focus = FocusList
		m.moveTab(-1)
		mv, c := m.maybeFetchThumb()
		*m = mv
		return true, c, false
	case "down":
		m.focus = FocusList
		m.moveTab(1)
		mv, c := m.maybeFetchThumb()
		*m = mv
		return true, c, false
	case k.QuitKey.key:
		// "q" quits from the list and from an empty search box. Once a query
		// exists it becomes a letter again, so searching for anything starting
		// with "q" still works.
		if m.focus == FocusList || m.search.query == "" {
			return true, nil, true
		}
	}
	return false, nil, false
}

// togglePause pauses/resumes, or starts the queue when nothing is loaded.
func (m *Model) togglePause() tea.Cmd {
	if m.player == nil {
		return nil
	}
	if m.player.Status().Song.Empty() {
		if m.queue.Len() == 0 {
			m.notice = infoNotice("nothing to play", "search something and press enter", "")
			return nil
		}
		m.playToken++
		if item := m.queue.Current(); item != nil {
			return m.resolveAndPlay(item.Song)
		}
		return nil
	}
	if err := m.player.TogglePause(); err != nil {
		m.notice = errorNotice("mpv is not responding", errText(err), "esc cerrar")
	}
	return nil
}

// enterCmd plays the highlighted result, or drills into the library.
func (m *Model) enterCmd() tea.Cmd {
	if m.panel == PanelLibrary {
		m.enterLibrary()
		return nil
	}
	if m.apple.artist != nil && m.apple.open == nil {
		return m.activateArtistRow()
	}
	// One pane: enter always acts on the row the cursor is on. In Todo,
	// collection and artist rows need the routed path; plain songs still use
	// the loose-result policy below.
	if m.panel == PanelNone {
		if m.tab != tabAll || m.apple.open != nil {
			return m.activateTab()
		}
		if sel := m.selectedTabSong(); sel != nil && sel.Kind != "" && sel.Kind != "song" {
			return m.activateTab()
		}
	}
	if cmd := m.playSelected(); cmd != nil {
		return cmd
	}
	if m.queue.Len() > 0 {
		m.focus = FocusList
		m.notice = infoNotice("nothing selected", "press n to play the queue", "")
	}
	return nil
}

// openPanelCmd opens (or closes) an overlay panel and returns a command.
func (m *Model) openPanelCmd(p Panel) tea.Cmd {
	if m.panel == p {
		m.panel = PanelNone
		return nil
	}
	switch p {
	case PanelPlaylists:
		if m.playls == nil || m.playls.Len() == 0 {
			m.notice = infoNotice("no playlists yet", "they are created from taste_genres/artists on start", "")
			return nil
		}
		m.plLevel = 0
		m.plIndex = 0
	case PanelLibrary:
		m.startScanCmd()
	}

	m.focusBeforePanel = m.focus
	m.panel = p
	m.panelCursor = 0
	if p == PanelLibrary {
		m.lib.open = true
		m.lib.reset()
		m.refreshLibrarySections()
	}
	return nil
}

// startScanCmd launches a library rescan without blocking the UI.
func (m *Model) startScanCmd() {
	if m.libraryScanner == nil {
		return
	}
	m.notice = infoNotice("scanning library…", "the app stays usable while it runs", "")
	_ = m.startScan()
}

func (m *Model) refreshLibrarySections() {
	if m.libraryScanner != nil {
		m.lib.sections = m.libraryScanner.Groups()
		m.lib.status = scanStatusText(m.libraryScanner.Status())
	}
}

// handleEscape implements the single "back" behaviour, most specific first.
//
// Each case returns immediately so dismissing an error does not also move the
// focus: one esc, one effect.
func (m *Model) handleEscape() tea.Cmd {
	switch {
	case m.panel == PanelLibrary && m.lib.level != libSections:
		m.lib.reset()
		return nil
	case m.panel != PanelNone:
		m.lib.open = false
		m.panel = PanelNone
		m.focus = m.focusBeforePanel
		return nil
	case m.apple.open != nil:
		// Backing out of a record is one step, before leaving the list: esc
		// always undoes exactly the last thing you did and returns to the
		// artist page or the results cursor it was opened from.
		m.apple.open = nil
		m.apple.tracks = nil
		if m.apple.artist != nil {
			m.tabPos = 0
			return nil
		}
		m.tabPos = m.apple.returnPos
		m.clampTabPos()
		return nil
	case m.apple.artist != nil:
		m.apple.artist = nil
		m.apple.artistPage = AppleArtistPage{}
		m.apple.artistPos = 0
		m.tabPos = m.apple.returnPos
		m.clampTabPos()
		return nil
	case m.notice.active() && m.notice.kind == noticeError:
		m.notice = notice{}
		return nil
	case m.focus == FocusList:
		m.focus = FocusSearch
		return nil
	case m.focus == FocusSearch:
		// Leave the query exactly as it is; the filter is one box, not a mode.
		m.focus = FocusList
		return nil
	}
	m.focus = FocusSearch
	return nil
}

// handleSearchKey: printable keys extend the query, backspace shortens it.
func (m *Model) handleSearchKey(key string) tea.Cmd {
	if key == backspaceKey {
		return m.backspace()
	}
	if !isPrintable(key) {
		return nil
	}
	m.focus = FocusSearch
	m.search.query += key
	return m.triggerSearch()
}

// backspace removes the last character of the query and re-searches.
func (m *Model) backspace() tea.Cmd {
	if m.search.query == "" {
		return nil
	}
	r := []rune(m.search.query)
	m.search.query = string(r[:len(r)-1])
	return m.triggerSearch()
}

// handleListKey: navigation plus the single-key actions.
func (m Model) handleListKey(key string) (tea.Model, tea.Cmd) {
	// One cursor for one pane, whatever the tab: the old per-group cursor
	// meant the list you saw and the row that was selected could disagree.
	switch key {
	case "j", "down":
		m.moveTab(1)
		return m.maybeFetchThumb()
	case "k", "up":
		m.moveTab(-1)
		return m.maybeFetchThumb()
	case "g":
		m.jumpTab(0)
		return m, nil
	case "G":
		m.jumpTab(-1)
		return m, nil
	}

	// climat's transport letters, plus cliamp's: z/b step, x plays/pauses and v
	// stops. The punctuation aliases (> . < , \) live here, not in the global
	// keymap, on purpose: with the caret in the filter they are text; list focus
	// is what turns them into transport. Shift+arrows are global because they
	// are not characters.
	switch key {
	case "z", "<", ",":
		return m, m.playPrev()
	case "b", ">", ".":
		return m, m.playNext()
	case "x", "c":
		return m, m.togglePause()
	case "\\":
		m.toggleMute()
		return m, nil
	case "v":
		// In the catalogue shelves v is the covers/rows toggle; everywhere else
		// it keeps the original stop action.
		if m.tabIsCatalog() && m.apple.open == nil {
			m.grid = !m.grid
			return m, nil
		}
		m.stop()
		return m, nil
	case "/":
		m.focus = FocusSearch
		return m, nil
	}

	// Escape is the documented way back to typing from the list; any
	// printable key that is not a shortcut also falls through to the box.
	if act, ok := m.keys.browseActions()[key]; ok {
		switch act {
		case actEnqueue:
			m.enqueueSelected()
			return m, nil
		case actEnqueueAll:
			m.enqueueAll()
			return m, nil
		case actQueueNext:
			m.queueNextSelected()
			return m, nil
		case actQueueLast:
			m.queueLastSelected()
			return m, nil
		case actGoAlbum:
			return m, m.jumpToAlbum()
		case actGoArtist:
			return m, m.jumpToArtist()
		case actFavorite:
			m.toggleFavorite()
			return m, nil
		case actDetails:
			m.showDetails()
			return m, nil
		case actDelete:
			if m.tab == tabQueue {
				m.requestRemoveFromTab()
			} else {
				m.removeFromTab()
			}
			return m, nil
		case actClearQueue:
			m.requestClearQueueWith(m.keys.DeleteChord.key)
			return m, nil
		case actMoveUp:
			m.moveQueueItem(-1)
			return m, nil
		case actMoveDown:
			m.moveQueueItem(1)
			return m, nil
		case actNext:
			return m, m.playNext()
		case actPrev:
			return m, m.playPrev()
		case actMute:
			m.toggleMute()
			return m, nil
		case actStop:
			m.stop()
			return m, nil
		}
		return m, nil
	}

	// Anything else printable means "I am typing": fall back to the search box.
	if isPrintable(key) {
		m.focus = FocusSearch
		m.search.query += key
		return m, m.triggerSearch()
	}
	return m, nil
}

// stop stops playback without advancing the queue.
func (m *Model) stop() {
	if m.player == nil {
		return
	}
	_ = m.player.Stop()
	m.playToken++ // discard any in-flight resolve
	m.notice = okNotice("stopped", "", "")
}

// moveQueueItem moves the playing track up/down in the queue.
func (m *Model) moveQueueItem(delta int) {
	cur := m.queue.Cursor()
	if cur < 0 {
		m.notice = infoNotice("queue is empty", "add songs with a", "")
		return
	}
	target := cur + delta
	if target < 0 || target >= m.queue.Len() {
		return
	}
	if m.queue.Move(cur, target) {
		m.notice = okNotice("moved in queue", "", "")
	}
}

// tab has one job at a time, in this order:
//
//  1. if the search box has focus and there is something to browse, enter the
//     results list;
//  2. otherwise cycle the source group;
//  3. with a single (or no) group, cycle the source filter.
//
// Step 1 matters: tab must always be a predictable "move into the results".
// toggleFocus moves the keyboard between the filter and the list.
func (m *Model) toggleFocus() {
	if m.focus == FocusSearch {
		m.focus = FocusList
		return
	}
	m.focus = FocusSearch
}
