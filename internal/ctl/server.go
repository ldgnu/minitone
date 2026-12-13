package ctl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"
)

const (
	// requestReadTimeout bounds how long a client may take to send its line.
	requestReadTimeout = 10 * time.Second
	// responseWriteTimeout bounds the reply write, which normally happens at
	// once but must not hang a client that walked away.
	responseWriteTimeout = 10 * time.Second
	// staleDialTimeout is how long Listen waits to decide that an existing
	// socket is dead rather than in use.
	staleDialTimeout = 250 * time.Millisecond
)

// Handler answers one request. It runs in its own goroutine per connection, so
// implementations must be safe to call concurrently.
type Handler func(ctx context.Context, req Request) Response

// Server is the listening end. Create it with Listen, run it with Serve in a
// goroutine, and Close it on shutdown.
type Server struct {
	path string
	ln   net.Listener
	info os.FileInfo

	ctx    context.Context
	cancel context.CancelFunc

	closeOnce sync.Once
}

// Listen binds the socket at path with mode 0600.
//
// A leftover socket from a crashed instance is removed; a live one is an
// error, because two owners of the same name would be worse than none.
func Listen(path string) (*Server, error) {
	if path == "" {
		return nil, errors.New("ctl: empty socket path")
	}
	if _, err := os.Stat(path); err == nil {
		if conn, derr := net.DialTimeout("unix", path, staleDialTimeout); derr == nil {
			_ = conn.Close()
			return nil, fmt.Errorf("ctl: another instance is already listening on %s", path)
		}
		if rerr := os.Remove(path); rerr != nil {
			return nil, fmt.Errorf("ctl: stale socket %s: %w", path, rerr)
		}
	}

	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, fmt.Errorf("ctl: listen %s: %w", path, err)
	}
	// Listen creates the socket with the process umask; the contract is 0600,
	// so say so explicitly.
	if err := os.Chmod(path, 0o600); err != nil {
		_ = ln.Close()
		_ = os.Remove(path)
		return nil, fmt.Errorf("ctl: chmod %s: %w", path, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		_ = ln.Close()
		_ = os.Remove(path)
		return nil, fmt.Errorf("ctl: stat %s: %w", path, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	return &Server{path: path, ln: ln, info: info, ctx: ctx, cancel: cancel}, nil
}

// Path is the socket the server owns.
func (s *Server) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

// Serve accepts connections until Close. Each request is handled in its own
// goroutine, so a search that takes seconds never blocks the next "next".
func (s *Server) Serve(h Handler) {
	if s == nil || s.ln == nil {
		return
	}
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) || s.ctx.Err() != nil {
				return
			}
			// A per-connection failure (EINTR, a stray signal) must not take the
			// server down.
			continue
		}
		go s.handle(conn, h)
	}
}

func (s *Server) handle(conn net.Conn, h Handler) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(requestReadTimeout))

	var req Request
	if err := json.NewDecoder(conn).Decode(&req); err != nil {
		s.write(conn, Response{Error: "bad request: " + err.Error()})
		return
	}

	resp := s.invoke(h, req.Normalize())
	s.write(conn, resp)
}

// invoke runs the handler and turns a panic into a response: a bad request
// must not kill the TUI it is talking to.
func (s *Server) invoke(h Handler, req Request) (resp Response) {
	defer func() {
		if r := recover(); r != nil {
			resp = Response{Error: fmt.Sprintf("control request %q failed: %v", req.Cmd, r)}
		}
	}()
	if h == nil {
		return Response{Error: "no control handler"}
	}
	return h(s.ctx, req)
}

func (s *Server) write(conn net.Conn, resp Response) {
	_ = conn.SetWriteDeadline(time.Now().Add(responseWriteTimeout))
	_ = json.NewEncoder(conn).Encode(resp)
}

// Close stops the accept loop, cancels in-flight handlers and removes the
// socket file. It is safe to call twice.
func (s *Server) Close() error {
	if s == nil {
		return nil
	}
	var err error
	s.closeOnce.Do(func() {
		s.cancel()
		if s.ln != nil {
			err = s.ln.Close()
		}
		if s.path != "" {
			// Only remove the socket we created: if another instance took the
			// name after us, deleting it would break that instance instead.
			if info, statErr := os.Stat(s.path); statErr == nil && (s.info == nil || os.SameFile(info, s.info)) {
				_ = os.Remove(s.path)
			}
		}
	})
	return err
}
