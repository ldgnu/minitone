package ui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ldgnu/minitone/internal/ctl"
	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/search"
)

// CtlMsg is one control request handed to the update loop.
//
// The socket server lives outside Bubble Tea and cannot touch the model, so it
// sends this message instead: the request is answered by the same Update that
// draws the frame, which is the only place the visible state is allowed to
// change.
//
// Reply must be buffered (cap >= 1). The server reads it right after Send, and
// a buffered channel is what guarantees the answer never blocks the loop.
type CtlMsg struct {
	Req   ctl.Request
	Reply chan<- ctl.Response
}

// ctlResultCap bounds how many songs one response carries. The socket is for a
// shell or an assistant, not for mirroring the whole fan-out.
const ctlResultCap = 40

// ctlPending is a search-backed command waiting for its sources to answer.
type ctlPending struct {
	req      ctl.Request
	reply    chan<- ctl.Response
	deadline time.Time
}

// ctlModel wraps Model to intercept control requests.
//
// Everything else is Model: the keys, the renderer and the search stream keep
// working untouched, so a socket command and a keystroke end up in the same
// places.
type ctlModel struct {
	Model
	pending *ctlPending
}

// NewCtlProgram wraps m so the running instance can also be driven over the
// control socket. Without it the model is a plain TUI.
func NewCtlProgram(m Model) tea.Model {
	return ctlModel{Model: m}
}

func (c ctlModel) Init() tea.Cmd { return c.Model.Init() }

func (c ctlModel) View() string { return c.Model.View() }

func (c ctlModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if ctlMsg, ok := msg.(CtlMsg); ok {
		return c.handleCtl(ctlMsg)
	}
	next, cmd := c.Model.Update(msg)
	if m, ok := next.(Model); ok {
		c.Model = m
	}
	return c.checkPending(cmd)
}

// handleCtl answers the commands that need no search at once, and starts the
// ones that do.
func (c ctlModel) handleCtl(msg CtlMsg) (tea.Model, tea.Cmd) {
	req := msg.Req.Normalize()
	reply := msg.Reply
	if reply == nil {
		return c, nil
	}
	if err := req.Validate(); err != nil {
		reply <- ctl.Response{Error: err.Error()}
		return c, nil
	}

	switch req.Cmd {
	case "play", "search", "queue":
		if c.pending != nil {
			reply <- ctl.Response{Error: "another control search is still running"}
			return c, nil
		}
		return c.startSearch(req, reply)

	case "status":
		st := c.status()
		reply <- ctl.Response{OK: true, Status: &st, Message: statusLine(st)}
		return c, nil

	case "next":
		before := c.queueCursor()
		cmd := c.Model.playNext()
		reply <- ctl.Response{OK: true, Track: c.queueTrack(), Message: c.advanceMessage("end of queue", before)}
		return c, cmd

	case "prev":
		before := c.queueCursor()
		cmd := c.Model.playPrev()
		reply <- ctl.Response{OK: true, Track: c.queueTrack(), Message: c.advanceMessage("start of queue", before)}
		return c, cmd

	case "pause":
		cmd := c.Model.togglePause()
		st := c.status()
		reply <- ctl.Response{OK: true, Status: &st, Message: st.State}
		return c, cmd
	}

	// Validate already rejected anything else.
	reply <- ctl.Response{Error: fmt.Sprintf("unknown command %q", req.Cmd)}
	return c, nil
}

// startSearch puts the query in the search box, runs it through the normal
// path and remembers the request until every source has answered.
func (c ctlModel) startSearch(req ctl.Request, reply chan<- ctl.Response) (tea.Model, tea.Cmd) {
	if c.Model.sm == nil {
		reply <- ctl.Response{Error: "no search sources are configured"}
		return c, nil
	}
	// A control search is a search from the results tab: landing it on an
	// Apple shelf would refresh a catalogue instead of running the fan-out.
	c.Model.tab = tabAll
	c.Model.search.query = req.Query
	cmd := c.Model.triggerSearch()

	if c.Model.search.term == "" {
		// "/apple " and friends leave no term: say so instead of pretending
		// the search is running.
		reply <- ctl.Response{Error: fmt.Sprintf("nothing to search for in %q", req.Query)}
		return c, cmd
	}

	wait := ctl.Timeout(req.Cmd)
	c.pending = &ctlPending{req: req, reply: reply, deadline: time.Now().Add(wait)}
	return c, cmd
}

// checkPending replies as soon as the search settled, or when it ran out of
// time. The deadline is the command's own budget: the server waits one second
// longer and must never be the one that gives up first.
func (c ctlModel) checkPending(cmd tea.Cmd) (tea.Model, tea.Cmd) {
	p := c.pending
	if p == nil {
		return c, cmd
	}
	settled := !c.Model.search.running && len(c.Model.search.pendingSources()) == 0
	if settled {
		next, extra := c.finishPending(p, false)
		return next, tea.Batch(cmd, extra)
	}
	if !p.deadline.IsZero() && !time.Now().Before(p.deadline) {
		next, extra := c.finishPending(p, true)
		return next, tea.Batch(cmd, extra)
	}
	return c, cmd
}

// finishPending builds the response and performs the command's action.
func (c ctlModel) finishPending(p *ctlPending, timedOut bool) (ctlModel, tea.Cmd) {
	c.pending = nil

	songs := c.results(ctlResultCap)
	if timedOut {
		// Partial results are useful for "search" and dangerous for "play":
		// starting the wrong track because a source was slow is worse than
		// saying it did not finish.
		resp := ctl.Response{
			Error:   fmt.Sprintf("the search did not finish in %s", ctl.Timeout(p.req.Cmd)),
			Results: toCtlTracks(songs),
		}
		p.reply <- resp
		return c, nil
	}

	if len(songs) == 0 {
		if p.req.Cmd == "search" {
			p.reply <- ctl.Response{OK: true, Message: fmt.Sprintf("no results for %q", p.req.Query)}
			return c, nil
		}
		p.reply <- ctl.Response{Error: fmt.Sprintf("no results for %q", p.req.Query)}
		return c, nil
	}

	if p.req.Cmd == "search" {
		p.reply <- ctl.Response{
			OK:      true,
			Results: toCtlTracks(songs),
			Message: fmt.Sprintf("%d results for %q", len(songs), p.req.Query),
		}
		return c, nil
	}

	best := ctlBest(p.req.Query, songs)
	if best == nil {
		p.reply <- ctl.Response{Error: fmt.Sprintf("no results for %q", p.req.Query)}
		return c, nil
	}

	switch p.req.Cmd {
	case "play":
		cmd := c.playSong(*best)
		p.reply <- ctl.Response{
			OK:      true,
			Track:   best,
			Message: "playing " + best.DisplayTitle(),
		}
		return c, cmd
	case "queue":
		added := c.Model.queue.AddUnique(*best)
		msg := "already in the queue: " + best.DisplayTitle()
		if added {
			msg = fmt.Sprintf("queued %s (%d in queue)", best.DisplayTitle(), c.Model.queue.Len())
		}
		p.reply <- ctl.Response{OK: true, Track: best, Message: msg}
		return c, nil
	}
	return c, nil
}

// playSong starts a song the same way enter does: it joins the queue, becomes
// the cursor and resolves through the router.
func (c ctlModel) playSong(song models.Song) tea.Cmd {
	c.Model.playToken++
	c.Model.queue.AddUnique(song)
	c.Model.setQueueCursorTo(song)
	c.Model.focus = FocusList
	return tea.Batch(c.Model.resolveAndPlay(song), c.Model.autoplayCmd())
}

// results flattens the per-source groups in the canonical source order.
func (c ctlModel) results(limit int) []models.Song {
	out := make([]models.Song, 0, ctlResultCap)
	seen := map[string]bool{}
	for _, g := range c.Model.search.groups() {
		for _, s := range g.Items {
			key := s.Key()
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, s)
			if limit > 0 && len(out) >= limit {
				return out
			}
		}
	}
	return out
}

// ctlBest picks the result that matches the query best, keeping the sources'
// own order for ties.
func ctlBest(term string, songs []models.Song) *models.Song {
	if len(songs) == 0 {
		return nil
	}
	bestScore, idx := -1.0, 0
	for i, s := range songs {
		if score := ctlScore(term, s); score > bestScore {
			bestScore, idx = score, i
		}
	}
	song := songs[idx]
	return &song
}

// ctlScore ranks one result against the query.
//
// The sources already rank their own results, so this only has to answer "is
// this the thing the user named". An exact artist beats an exact title: a term
// that matches an artist is that artist, and playing their top song is what
// "play daft punk" means. The fuzzy score is a tie-breaker inside each tier,
// never the whole ranking, because a fuzzy match on a long title can otherwise
// outrank a real one.
func ctlScore(term string, s models.Song) float64 {
	q := strings.ToLower(strings.TrimSpace(term))
	if q == "" {
		return 0
	}
	title := strings.ToLower(strings.TrimSpace(s.Title))
	artist := strings.ToLower(strings.TrimSpace(s.Artist))

	var tier float64
	switch {
	case artist != "" && artist == q:
		tier = 4
	case title != "" && title == q:
		tier = 3.5
	case artist != "" && strings.Contains(artist, q):
		tier = 2.5
	case title != "" && strings.Contains(title, q):
		tier = 2
	}
	text := strings.TrimSpace(strings.Join([]string{s.Title, s.Artist, s.Album}, " "))
	return tier + search.FuzzyFind(term, text).Score*0.1
}

func toCtlTracks(songs []models.Song) []ctl.Track {
	if len(songs) == 0 {
		return nil
	}
	out := make([]ctl.Track, len(songs))
	copy(out, songs)
	return out
}

// status builds the snapshot a client reads.
func (c ctlModel) status() ctl.Status {
	m := c.Model
	st := ctl.Status{State: "stopped"}
	if m.queue != nil {
		st.QueueLen = m.queue.Len()
		st.QueuePos = m.queue.Cursor()
	}
	if m.player != nil {
		ps := m.player.Status()
		st.State = ps.State.String()
		st.Elapsed = ps.Elapsed
		st.Duration = ps.Duration
		st.Volume = m.player.Volume()
		if !ps.Song.Empty() {
			st.Title = ps.Song.Title
			st.Artist = ps.Song.Artist
			st.Album = ps.Song.Album
			st.Source = ps.Song.Source
		}
	}
	if st.Title == "" {
		cur := m.currentSong()
		st.Title = cur.Title
		st.Artist = cur.Artist
		st.Album = cur.Album
		st.Source = string(cur.Source)
		if st.Duration == 0 {
			st.Duration = float64(cur.Duration)
		}
	}
	if m.appleOK != nil {
		st.AppleConnected = m.appleOK()
	}
	return st
}

func statusLine(st ctl.Status) string {
	title := st.Title
	if title == "" {
		title = "nothing playing"
	} else if st.Artist != "" {
		title += " — " + st.Artist
	}
	parts := []string{st.State + ": " + title}
	if st.Duration > 0 {
		parts = append(parts, fmt.Sprintf("%.0f/%.0fs", st.Elapsed, st.Duration))
	}
	if st.Source != "" {
		parts = append(parts, st.Source)
	}
	parts = append(parts, fmt.Sprintf("queue %d/%d", st.QueuePos+1, st.QueueLen))
	return strings.Join(parts, " · ")
}

func (c ctlModel) queueCursor() int {
	if c.Model.queue == nil {
		return -1
	}
	return c.Model.queue.Cursor()
}

func (c ctlModel) queueTrack() *ctl.Track {
	if c.Model.queue == nil {
		return nil
	}
	it := c.Model.queue.Current()
	if it == nil {
		return nil
	}
	song := it.Song
	return &song
}

// advanceMessage says what next/prev actually did: the queue may refuse to
// move at either end, and the answer must not claim it played something.
func (c ctlModel) advanceMessage(atEdge string, before int) string {
	if c.queueCursor() == before {
		return atEdge
	}
	if it := c.Model.queue.Current(); it != nil {
		return "playing " + it.Song.DisplayTitle()
	}
	return atEdge
}
