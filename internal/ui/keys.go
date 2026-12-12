package ui

import "strings"

// backspaceKey is the key name Bubble Tea reports for backspace.
const backspaceKey = "backspace"

// action is one logical command. Keeping actions named (instead of scattering
// raw key strings) is what makes the contextual help and the keybindings
// config honest: the footer and `?` are generated from this table.
type action string

const (
	actNone          action = ""
	actPlay          action = "play"
	actPause         action = "pause"
	actStop          action = "stop"
	actNext          action = "next"
	actPrev          action = "prev"
	actEnqueue       action = "enqueue"
	actEnqueueAll    action = "enqueue-all"
	actQueueNext     action = "queue-next"
	actQueueLast     action = "queue-last"
	actGoAlbum       action = "go-album"
	actGoArtist      action = "go-artist"
	actFavorite      action = "favorite"
	actDetails       action = "details"
	actDelete        action = "delete"
	actClearQueue    action = "clear-queue"
	actMoveUp        action = "move-up"
	actMoveDown      action = "move-down"
	actVolumeUp      action = "volume-up"
	actVolumeDown    action = "volume-down"
	actMute          action = "mute"
	actSeekFwd       action = "seek-forward"
	actSeekBack      action = "seek-back"
	actSeekFwd30     action = "seek-forward-30"
	actSeekBack30    action = "seek-back-30"
	actCycleTheme    action = "theme"
	actCycleRepeat   action = "repeat"
	actToggleShuffle action = "shuffle"
	actToggleVideo   action = "video"
	actQueue         action = "queue"
	actFavorites     action = "favorites"
	actHistory       action = "history"
	actLibrary       action = "library"
	actPlaylists     action = "playlists"
	actHelp          action = "help"
	actHelpKey       action = "help-key"
	actRescan        action = "rescan"
	actApple         action = "apple"
	actPlayer        action = "player"
	actSources       action = "sources"
	actEQ            action = "eq"
	actQuit          action = "quit"
)

// binding is a key plus a short label for the help/footer.
type binding struct {
	key  string
	help string
}

// KeyMap resolves key names to actions.
//
// Browse-mode single-key actions are listed separately from the global ctrl
// bindings so typing a query is never hijacked, and so the same action can be
// reached both ways (e.g. ctrl+j / Tab).
type KeyMap struct {
	// global bindings work in every context
	Enter      binding
	Esc        binding
	Tab        binding
	Space      binding
	Left       binding
	Right      binding
	SeekBack30 binding
	SeekFwd30  binding
	Up         binding
	Down       binding
	Plus       binding
	Minus      binding
	Queue      binding
	Favorites  binding
	History    binding
	Library    binding
	Playlists  binding
	Help       binding
	HelpKey    binding
	HelpAlt    binding
	PlayerAlt  binding
	Quit       binding
	QuitKey    binding
	Theme      binding
	Video      binding
	Repeat     binding
	Shuffle    binding
	Rescan     binding
	Apple      binding
	Player     binding
	Sources    binding
	EQ         binding

	// browse-mode single-key actions
	Enqueue    binding
	EnqueueAll binding
	QueueNext  binding
	QueueLast  binding
	Album      binding
	Artist     binding
	Favorite   binding
	Details    binding
	Delete     binding
	ClearQueue binding
	MoveUp     binding
	MoveDown   binding
	NextKey    binding
	PrevKey    binding
	Mute       binding
	Stop       binding
}

// NewKeyMap returns the default bindings.
func NewKeyMap() KeyMap {
	return KeyMap{
		Enter:      binding{"enter", "play selected"},
		Esc:        binding{"esc", "back"},
		Tab:        binding{"tab", "focus search / list"},
		Space:      binding{" ", "play / pause"},
		Left:       binding{"left", "seek -5s"},
		Right:      binding{"right", "seek +5s"},
		SeekBack30: binding{"shift+left", "seek -30s"},
		SeekFwd30:  binding{"shift+right", "seek +30s"},
		Up:         binding{"up", "up"},
		Down:       binding{"down", "down"},
		Plus:       binding{"+", "volume +"},
		Minus:      binding{"-", "volume -"},
		Queue:      binding{"ctrl+j", "queue"},
		Favorites:  binding{"ctrl+f", "favorites"},
		History:    binding{"ctrl+h", "history"},
		Library:    binding{"ctrl+l", "library"},
		Playlists:  binding{"ctrl+p", "playlists"},
		Help:       binding{"ctrl+/", "help"},
		// "?" is the portable one: ctrl+/ is not reported by every terminal.
		HelpKey: binding{"?", "help"},
		// ctrl+k is the modern muscle-memory binding; all three open the same
		// modal.
		HelpAlt: binding{"ctrl+k", "help"},
		// ctrl+x is the cliamp muscle-memory alias for the big player.
		PlayerAlt: binding{"ctrl+x", "big player"},
		Quit:      binding{"ctrl+c", "quit"},
		QuitKey:   binding{"q", "quit"},
		Theme:     binding{"ctrl+t", "theme"},
		Video:     binding{"ctrl+v", "video"},
		Repeat:    binding{"ctrl+r", "repeat"},
		Shuffle:   binding{"ctrl+u", "shuffle"},
		Rescan:    binding{"ctrl+s", "rescan library"},
		Apple:     binding{"ctrl+a", "apple music"},
		Player:    binding{"ctrl+b", "big player"},
		Sources:   binding{"ctrl+g", "sources"},
		EQ:        binding{"ctrl+e", "equalizer"},

		Enqueue:    binding{"a", "add to queue"},
		EnqueueAll: binding{"A", "add all results"},
		// A is already enqueue-all, so the album/artist jumps take the next
		// free uppercase keys: D for "disco" and R for "artista".
		Album:     binding{"D", "go to album"},
		Artist:    binding{"R", "go to artist"},
		QueueNext: binding{"N", "play next"},
		QueueLast: binding{"E", "queue last"},
		Favorite:  binding{"f", "favorite"},
		Details:   binding{"i", "details"},
		Delete:    binding{"d", "remove"},
		// cliamp's c is pause, and pause is what a hand reaches for; clearing
		// the queue is destructive and gets a deliberate chord.
		ClearQueue: binding{"X", "clear queue"},
		MoveUp:     binding{"J", "move up"},
		MoveDown:   binding{"K", "move down"},
		NextKey:    binding{"n", "next"},
		PrevKey:    binding{"p", "previous"},
		Mute:       binding{"m", "mute"},
		Stop:       binding{"s", "stop"},
	}
}

// Apply overrides bindings from config ({"queue": "ctrl+q"}).
func (k *KeyMap) Apply(overrides map[string]string) {
	if len(overrides) == 0 {
		return
	}
	set := func(b *binding, name string) {
		if v, ok := overrides[name]; ok && strings.TrimSpace(v) != "" {
			b.key = strings.ToLower(strings.TrimSpace(v))
		}
	}
	set(&k.Enter, "enter")
	set(&k.Esc, "esc")
	set(&k.Tab, "tab")
	set(&k.Space, "play_pause")
	set(&k.Left, "seek_back")
	set(&k.Right, "seek_forward")
	set(&k.SeekBack30, "seek_back_30")
	set(&k.SeekFwd30, "seek_forward_30")
	set(&k.Plus, "volume_up")
	set(&k.Minus, "volume_down")
	set(&k.Queue, "queue")
	set(&k.Favorites, "favorites")
	set(&k.History, "history")
	set(&k.Library, "library")
	set(&k.Playlists, "playlists")
	set(&k.Help, "help")
	set(&k.HelpKey, "help")
	set(&k.HelpAlt, "help_alt")
	set(&k.PlayerAlt, "player_alt")
	set(&k.Theme, "theme")
	set(&k.Video, "video")
	set(&k.Repeat, "repeat")
	set(&k.Shuffle, "shuffle")
	set(&k.Enqueue, "enqueue")
	set(&k.EnqueueAll, "enqueue_all")
	set(&k.QueueNext, "queue_next")
	set(&k.QueueLast, "queue_last")
	set(&k.Album, "go_album")
	set(&k.Artist, "go_artist")
	set(&k.Favorite, "favorite")
	set(&k.Details, "details")
	set(&k.Delete, "delete")
	set(&k.ClearQueue, "clear_queue")
	set(&k.MoveUp, "move_up")
	set(&k.MoveDown, "move_down")
	set(&k.NextKey, "next")
	set(&k.PrevKey, "prev")
	set(&k.Mute, "mute")
	set(&k.Stop, "stop")
	set(&k.Rescan, "rescan")
	set(&k.Apple, "apple")
	set(&k.Player, "player")
	set(&k.Sources, "sources")
	set(&k.EQ, "eq")
}

// resolve maps a key name to an action, using the configured bindings.
func (k KeyMap) resolve(key string) action {
	pairs := []struct {
		b binding
		a action
	}{
		{k.Enter, actPlay},
		{k.Esc, actNone}, // handled separately: it means "cancel"
		{k.Tab, actNone}, // context dependent
		{k.Space, actPause},
		{k.Left, actSeekBack},
		{k.Right, actSeekFwd},
		{k.SeekBack30, actSeekBack30},
		{k.SeekFwd30, actSeekFwd30},
		{k.Plus, actVolumeUp},
		{k.Minus, actVolumeDown},
		{k.Queue, actQueue},
		{k.Favorites, actFavorites},
		{k.History, actHistory},
		{k.Library, actLibrary},
		{k.Playlists, actPlaylists},
		{k.Help, actHelp},
		{k.HelpKey, actHelpKey},
		{k.HelpAlt, actHelp},
		{k.Quit, actQuit},
		{k.Theme, actCycleTheme},
		{k.Video, actToggleVideo},
		{k.Repeat, actCycleRepeat},
		{k.Shuffle, actToggleShuffle},
		{k.Rescan, actRescan},
		{k.Apple, actApple},
		{k.Player, actPlayer},
		{k.PlayerAlt, actPlayer},
		{k.Sources, actSources},
		{k.EQ, actEQ},
	}
	for _, p := range pairs {
		if p.b.key == key {
			return p.a
		}
	}
	return actNone
}

// browseActions are the single-key actions available in list focus.
func (k KeyMap) browseActions() map[string]action {
	return map[string]action{
		k.Enqueue.key:    actEnqueue,
		k.EnqueueAll.key: actEnqueueAll,
		k.QueueNext.key:  actQueueNext,
		k.QueueLast.key:  actQueueLast,
		k.Album.key:      actGoAlbum,
		k.Artist.key:     actGoArtist,
		k.Favorite.key:   actFavorite,
		k.Details.key:    actDetails,
		k.Delete.key:     actDelete,
		k.ClearQueue.key: actClearQueue,
		k.MoveUp.key:     actMoveUp,
		k.MoveDown.key:   actMoveDown,
		k.NextKey.key:    actNext,
		k.PrevKey.key:    actPrev,
		k.Mute.key:       actMute,
		k.Stop.key:       actStop,
		"j":              actNone, // navigation, handled separately
		"k":              actNone,
	}
}

// hint is one "[key] label" pair for the contextual footer.
type hint struct {
	key   string
	label string
}

// hintsFor returns the most relevant hints for the current context.
//
// Deliberately short and ordered by priority: the footer trims the tail when
// the terminal is narrow (see maxHints), so the first hints are the ones that
// stay. The full list lives behind `?`.
func (m Model) hintsFor() []hint {
	k := m.keys
	if m.panel != PanelNone {
		return m.panelHints()
	}

	if m.notice.active() {
		return m.noticeHints()
	}

	// The footer is how the app teaches itself: the keys that matter right now,
	// always on screen, never behind a menu. Both modes say what they are for.
	switch m.focus {
	case FocusSearch:
		return []hint{
			{"escribí", "buscar"},
			{k.Tab.key, "lista"},
			{k.Esc.key, "lista"},
			{k.Player.key, "player"},
			{k.HelpKey.key, "ayuda"},
		}
	}
	if actions := m.actionHints(); len(actions) > 0 {
		if m.grid && m.tabIsCatalog() && m.apple.open == nil {
			// The grid keeps its row/card switch, after the three row actions.
			actions = append(actions[:len(actions)-1], hint{"v", "filas"}, actions[len(actions)-1])
		}
		return actions
	}
	return []hint{
		{"j/k", "mover"},
		{k.Tab.key, "buscar"},
		{">/<", "tema"},
		{"\\", "mute"},
		{k.PlayerAlt.key, "player"},
		{k.HelpKey.key, "ayuda"},
	}
}

// actionHints is the contextual action bar: the three things that work on the
// selected row, by its type, plus help. It returns nil when nothing is
// selected, so the generic navigation hints take over instead of describing
// actions that would do nothing.
func (m Model) actionHints() []hint {
	k := m.keys
	help := hint{k.HelpKey.key, "ayuda"}

	if m.tab == tabQueue {
		return []hint{
			{k.Enter.key, "reproducir"},
			{k.Delete.key, "quitar"},
			{k.MoveUp.key + "/" + k.MoveDown.key, "mover"},
			help,
		}
	}
	if m.tab == tabFavorites || m.tab == tabHistory {
		return []hint{
			{k.Enter.key, "reproducir"},
			{k.Delete.key, "olvidar"},
			{k.Favorite.key, "favorito"},
			help,
		}
	}

	sel := m.selectedTabSong()
	if sel == nil {
		return nil
	}
	switch sel.Kind {
	case "album":
		return []hint{
			{k.Enter.key, "abrir"},
			{k.Enqueue.key, "encolar todo"},
			{k.Album.key, "disco"},
			help,
		}
	case "playlist":
		return []hint{
			{k.Enter.key, "abrir"},
			{k.Enqueue.key, "encolar"},
			{k.ClearQueue.key, "vaciar"},
			help,
		}
	case "artist":
		return []hint{
			{k.Enter.key, "buscar"},
			{k.Artist.key, "artista"},
			help,
		}
	}
	return []hint{
		{k.Enter.key, "reproducir"},
		{k.Enqueue.key, "encolar"},
		{k.Favorite.key, "favorito"},
		help,
	}
}

func (m Model) panelHints() []hint {
	k := m.keys
	switch m.panel {
	case PanelPlaylists:
		return []hint{
			{k.Enter.key, "abrir"},
			{k.Enqueue.key, "encolar"},
			{"r", "refrescar"},
			{k.Delete.key, "quitar"},
			{k.Esc.key, "volver"},
		}
	case PanelLibrary:
		return []hint{
			{k.Enter.key, "abrir"},
			{k.Enqueue.key, "encolar"},
			{k.Delete.key, "olvidar"},
			{k.Rescan.key, "escanear"},
			{k.Esc.key, "volver"},
		}
	case PanelDetails:
		return []hint{{k.Esc.key, "cerrar"}}
	case PanelSources:
		if m.srcEdit.active {
			return []hint{{k.Enter.key, "guardar"}, {k.Esc.key, "cancelar"}}
		}
		return []hint{
			{"j/k", "mover"},
			{k.Enter.key, "editar"},
			{k.Apple.key, "apple"},
			{k.Esc.key, "cerrar"},
		}
	case PanelEQ:
		return []hint{
			{"←→", "dB"},
			{"↑↓", "banda"},
			{"p", "preset"},
			{k.Enter.key, "guardar"},
			{k.Esc.key, "cerrar"},
		}
	default:
		return []hint{{k.Esc.key, "cerrar"}}
	}
}

func (m Model) noticeHints() []hint {
	if m.notice.retry == retrySession {
		return []hint{{m.keys.Delete.key, "olvidar"}, {m.keys.Esc.key, "cerrar"}}
	}
	if m.notice.retryable {
		return []hint{{"r", "reintentar"}, {m.keys.Esc.key, "cerrar"}}
	}
	if m.notice.action != "" {
		return []hint{{m.keys.Esc.key, "cerrar"}}
	}
	return nil
}

func hintKey(b binding) string {
	if b.key == "J" || b.key == "K" {
		return b.key
	}
	return b.key
}

// helpRow is one line of the help overlay.
type helpRow struct {
	key  string
	desc string
}

// helpLabel maps a binding key to a printable label for the help overlay.
// Arrow keys and "space" have no printable equivalent, so they are spelled out.
func helpLabel(b binding) string {
	switch b.key {
	case "left":
		return "←"
	case "right":
		return "→"
	case "up":
		return "↑"
	case "down":
		return "↓"
	case " ":
		return "space"
	case "esc":
		return "esc"
	default:
		return b.key
	}
}

func (m Model) helpRows() []helpRow {
	k := m.keys
	rows := []helpRow{
		{"── buscar ──", ""},
		{"escribí", "busca en todas las fuentes"},
		{"/", "poner el caret en el filtro"},
		{"/yt term", "solo YouTube"},
		{"/radio term", "solo Radio Browser"},
		{"/local term", "solo la biblioteca local"},
		{"/apple term", "solo Apple Music"},
		{"esc", "salir del filtro (no borra lo escrito)"},

		{"── pestañas ──", ""},
		{"1", "Todo · todas las fuentes"},
		{"2 / 3 / 4", "Songs / Albums / Artists (Apple Music)"},
		{"5 / 6 / 7", "Playlists / Liked / Nuevo (Apple Music)"},
		{"8 / 9 / 0", "Cola / Favoritos / Historial"},
		{k.Tab.key + " / shift+tab", "buscador / lista"},
		{"↑ ↓ j k", "mover en la lista"},
		{k.Enter.key, "abrir un disco o playlist · reproducir un tema"},
		{"v", "grilla de carátulas (catálogo)"},
		{k.Album.key, "ir al disco del tema"},
		{k.Artist.key, "ir al artista del tema"},

		{"── reproducir ──", ""},
		{helpLabel(k.Space) + " / x / c", "play / pausa"},
		{"z / b", "tema anterior / siguiente"},
		{k.NextKey.key + " / " + k.PrevKey.key, "también next / prev"},
		{"> / .", "siguiente tema"},
		{"< / ,", "tema anterior"},
		{"shift+" + helpLabel(k.Left) + "/" + helpLabel(k.Right), "seek -30s / +30s"},
		{helpLabel(k.Left) + " / " + helpLabel(k.Right), "seek -5s / +5s"},
		{k.Plus.key + " / " + k.Minus.key, "volumen"},
		{k.Mute.key + " / \\", "mute"},
		{". , < > \\", "texto en el filtro; transporte en la lista"},
		{"v", "stop"},

		{"── cola y listas ──", ""},
		{k.Enqueue.key, "agregar a la cola"},
		{k.EnqueueAll.key, "agregar todo lo de la lista"},
		{k.QueueNext.key, "reproducir a continuación"},
		{k.QueueLast.key, "agregar al final de la cola"},
		{k.Delete.key, "sacar el tema de la lista actual"},
		{k.ClearQueue.key, "vaciar la cola (a propósito)"},
		{k.MoveUp.key + " / " + k.MoveDown.key, "mover en la cola"},
		{k.Shuffle.key, "shuffle"},
		{k.Repeat.key, "repeat off → all → one"},

		{"── app ──", ""},
		{k.Apple.key, "conectar Apple Music / iniciar sesión"},
		{k.Player.key, "player grande + espectro"},
		{k.Library.key, "biblioteca local"},
		{k.Playlists.key, "playlists por gusto"},
		{k.Rescan.key, "reescanear biblioteca"},
		{k.Sources.key, "configurar fuentes"},
		{k.EQ.key, "ecualizador de 10 bandas"},
		{k.Favorite.key, "marcar/desmarcar favorito"},
		{k.Details.key, "detalles del tema"},
		{k.Theme.key, "cambiar tema"},
		{k.Video.key, "modo video"},
		{"?", "esta ayuda"},
		{k.QuitKey.key + " / " + k.Quit.key, "salir"},
	}
	return rows
}
