package app

import (
	"context"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ldgnu/minitone/internal/ctl"
	"github.com/ldgnu/minitone/internal/logfile"
	"github.com/ldgnu/minitone/internal/ui"
)

// serveControl listens on the control socket and forwards every request into
// the TUI loop.
//
// It is started in its own goroutine by Run; a socket that cannot be created
// (another instance owns it, a read-only runtime directory) is only logged:
// the player must keep working without it.
func (a *App) serveControl(program *tea.Program) {
	srv, err := ctl.Listen(ctl.SocketPath())
	if err != nil {
		logfile.Default().Printf("minitone: control socket: %v", err)
		return
	}

	a.ctlMu.Lock()
	if a.ctlStopped {
		// Run returned while we were binding: nobody would answer.
		a.ctlMu.Unlock()
		_ = srv.Close()
		return
	}
	a.ctlServer = srv
	a.ctlMu.Unlock()

	srv.Serve(func(ctx context.Context, req ctl.Request) ctl.Response {
		return a.control(ctx, program, req)
	})
}

// control translates one protocol request into a message for the UI and waits
// for its answer. Everything the socket changes goes through the same update
// loop the keys use, so the visible state cannot drift from the real one.
func (a *App) control(ctx context.Context, program *tea.Program, req ctl.Request) ctl.Response {
	if err := req.Validate(); err != nil {
		return ctl.Response{Error: err.Error()}
	}
	if program == nil || req.Cmd == "" {
		return ctl.Response{Error: "the player is not running"}
	}

	reply := make(chan ctl.Response, 1)
	program.Send(ui.CtlMsg{Req: req, Reply: reply})

	// One second more than the search itself is allowed: the UI should always
	// get the chance to answer before this gives up on it.
	wait := ctl.Timeout(req.Cmd) + time.Second
	timer := time.NewTimer(wait)
	defer timer.Stop()

	var done <-chan struct{}
	if a.ctlDone != nil {
		done = a.ctlDone
	}
	select {
	case resp := <-reply:
		return resp
	case <-done:
		return ctl.Response{Error: "the player is shutting down"}
	case <-ctx.Done():
		return ctl.Response{Error: "the player is shutting down"}
	case <-timer.C:
		return ctl.Response{Error: fmt.Sprintf("no answer from the player in %s", wait)}
	}
}

// closeControl stops the listener, cancels waiting handlers and removes the
// socket. Safe to call more than once, and from any goroutine.
//
// It deliberately does not touch App.closed: that flag means "shutdown ran",
// and Run calls this before shutdown. Clearing the listener first means a
// request in flight is answered with "shutting down" instead of hanging.
func (a *App) closeControl() {
	a.ctlOnce.Do(func() {
		a.ctlMu.Lock()
		a.ctlStopped = true
		srv := a.ctlServer
		a.ctlServer = nil
		a.ctlMu.Unlock()
		if a.ctlDone != nil {
			close(a.ctlDone)
		}
		if srv != nil {
			_ = srv.Close()
		}
	})
}
