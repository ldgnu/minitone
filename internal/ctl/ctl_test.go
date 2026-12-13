package ctl

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// tempSocket returns a socket path inside a throwaway directory. Unix socket
// paths are length-limited, and t.TempDir keeps the name short enough.
func tempSocket(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "minitone.sock")
}

func echoHandler(_ context.Context, req Request) Response {
	return Response{OK: true, Message: "echo " + req.Cmd + " " + req.Query}
}

func startServer(t *testing.T, path string, h Handler) *Server {
	t.Helper()
	srv, err := Listen(path)
	if err != nil {
		t.Fatalf("Listen(%q): %v", path, err)
	}
	go srv.Serve(h)
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

func TestServerClientRoundTrip(t *testing.T) {
	path := tempSocket(t)
	startServer(t, path, func(ctx context.Context, req Request) Response {
		if req.Cmd != "search" || req.Query != "daft punk" {
			t.Errorf("server got %+v, want the trimmed request", req)
		}
		return Response{
			OK:      true,
			Message: "found",
			Track:   &Track{ID: "1", Title: "One More Time", Artist: "Daft Punk"},
			Results: []Track{{ID: "1", Title: "One More Time"}},
			Status:  &Status{State: "playing", Title: "One More Time"},
		}
	})

	c, err := DialPath(path)
	if err != nil {
		t.Fatalf("DialPath: %v", err)
	}
	resp, err := c.Do(Request{Cmd: " Search ", Query: "  daft punk  "})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	if !resp.OK || resp.Message != "found" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.Track == nil || resp.Track.Title != "One More Time" {
		t.Fatalf("track not carried over the wire: %+v", resp.Track)
	}
	if len(resp.Results) != 1 || resp.Results[0].ID != "1" {
		t.Fatalf("results not carried over the wire: %+v", resp.Results)
	}
	if resp.Status == nil || resp.Status.State != "playing" {
		t.Fatalf("status not carried over the wire: %+v", resp.Status)
	}
}

func TestServerRemovesSocketOnClose(t *testing.T) {
	path := tempSocket(t)
	srv, err := Listen(path)
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("socket was not created: %v", err)
	}
	if err := srv.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("socket still on disk after Close: %v", err)
	}
	// Safe twice: Run calls Close and shutdown calls it again.
	if err := srv.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestListenRefusesLiveInstance(t *testing.T) {
	path := tempSocket(t)
	startServer(t, path, echoHandler)
	if _, err := Listen(path); err == nil {
		t.Fatal("a second Listen on a live socket must fail")
	}
}

func TestListenReplacesStaleSocket(t *testing.T) {
	path := tempSocket(t)

	// A socket file nobody listens on, exactly what a crash leaves behind.
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	if ul, ok := ln.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}
	if err := ln.Close(); err != nil {
		t.Fatalf("close stale listener: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("stale socket missing: %v", err)
	}

	srv, err := Listen(path)
	if err != nil {
		t.Fatalf("Listen over a stale socket: %v", err)
	}
	defer func() { _ = srv.Close() }()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("socket mode = %o, want 600", mode)
	}

	go srv.Serve(echoHandler)
	resp, err := (&Client{Path: path, Timeout: 2 * time.Second}).Do(Request{Cmd: "status"})
	if err != nil || !resp.OK {
		t.Fatalf("round trip after stale replace: %+v, %v", resp, err)
	}
}

func TestErrNoInstance(t *testing.T) {
	path := tempSocket(t)

	if _, err := DialPath(path); !errors.Is(err, ErrNoInstance) {
		t.Fatalf("DialPath error = %v, want ErrNoInstance", err)
	}

	c := &Client{Path: path, Timeout: 200 * time.Millisecond}
	_, err := c.Do(Request{Cmd: "status"})
	if !errors.Is(err, ErrNoInstance) {
		t.Fatalf("Do error = %v, want ErrNoInstance", err)
	}
	// The path is part of the message: it is the only clue when a user has two
	// runtimes and is looking at the wrong one.
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("error %q does not name the socket %q", err, path)
	}
}

func TestHandlerPanicBecomesError(t *testing.T) {
	path := tempSocket(t)
	startServer(t, path, func(context.Context, Request) Response {
		panic("boom")
	})
	resp, err := (&Client{Path: path, Timeout: 2 * time.Second}).Do(Request{Cmd: "next"})
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	if resp.OK || !strings.Contains(resp.Error, "boom") {
		t.Fatalf("panic must come back as an error response, got %+v", resp)
	}
}

func TestBadJSONGetsAnErrorResponse(t *testing.T) {
	path := tempSocket(t)
	startServer(t, path, echoHandler)

	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte("not json\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	var resp Response
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.OK || !strings.Contains(resp.Error, "bad request") {
		t.Fatalf("garbage must be answered with an error, got %+v", resp)
	}
}

// TestSilentOnStdout is the rule the whole package exists under: it runs in the
// process that owns the terminal, so one stray byte breaks the frame.
func TestSilentOnStdout(t *testing.T) {
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outW, errW
	defer func() {
		os.Stdout, os.Stderr = oldOut, oldErr
	}()

	path := tempSocket(t)
	srv, lerr := Listen(path)
	if lerr != nil {
		t.Fatalf("Listen: %v", lerr)
	}
	serveDone := make(chan struct{})
	go func() {
		srv.Serve(echoHandler)
		close(serveDone)
	}()

	resp, derr := (&Client{Path: path, Timeout: 2 * time.Second}).Do(Request{Cmd: "status"})
	// A bad connection too: the error path is the one most likely to print.
	bad, _ := net.Dial("unix", path)
	if bad != nil {
		_, _ = bad.Write([]byte("{"))
		_ = bad.Close()
	}

	_ = srv.Close()
	<-serveDone
	_ = outW.Close()
	_ = errW.Close()
	os.Stdout, os.Stderr = oldOut, oldErr

	if derr != nil || !resp.OK {
		t.Fatalf("round trip: %+v, %v", resp, derr)
	}
	if s := readAll(t, outR); s != "" {
		t.Fatalf("the control package wrote to stdout: %q", s)
	}
	if s := readAll(t, errR); s != "" {
		t.Fatalf("the control package wrote to stderr: %q", s)
	}
}

func readAll(t *testing.T, f *os.File) string {
	t.Helper()
	buf := make([]byte, 4096)
	n, _ := f.Read(buf)
	return string(buf[:n])
}

func TestRequestValidate(t *testing.T) {
	tests := []struct {
		name    string
		req     Request
		wantErr string
	}{
		{"play without query", Request{Cmd: "play"}, "needs a query"},
		{"search without query", Request{Cmd: "search"}, "needs a query"},
		{"queue without query", Request{Cmd: "queue"}, "needs a query"},
		{"missing command", Request{}, "missing command"},
		{"unknown command", Request{Cmd: "explode"}, "unknown command"},
		{"play ok", Request{Cmd: "play", Query: "x"}, ""},
		{"next ok", Request{Cmd: "next"}, ""},
		{"prev ok", Request{Cmd: "prev"}, ""},
		{"pause ok", Request{Cmd: "pause"}, ""},
		{"status ok", Request{Cmd: "status"}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.req.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Validate() = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestTimeoutBudget(t *testing.T) {
	for _, cmd := range []string{"play", "search", "queue"} {
		if got := Timeout(cmd); got != SearchTimeout {
			t.Errorf("Timeout(%q) = %v, want %v", cmd, got, SearchTimeout)
		}
	}
	for _, cmd := range []string{"status", "next", "prev", "pause", ""} {
		if got := Timeout(cmd); got != DefaultTimeout {
			t.Errorf("Timeout(%q) = %v, want %v", cmd, got, DefaultTimeout)
		}
	}
}

func TestSocketPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", dir)
	if got, want := SocketPath(), filepath.Join(dir, SocketFileName); got != want {
		t.Fatalf("SocketPath() = %q, want %q", got, want)
	}

	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(dir, "does-not-exist"))
	got := SocketPath()
	if !strings.HasPrefix(got, os.TempDir()) || !strings.Contains(got, "minitone-") {
		t.Fatalf("fallback SocketPath() = %q, want a uid-scoped file in %s", got, os.TempDir())
	}
}

func TestNormalize(t *testing.T) {
	got := Request{Cmd: "  PLAY ", Query: "  daft punk  "}.Normalize()
	if got.Cmd != "play" || got.Query != "daft punk" {
		t.Fatalf("Normalize() = %+v", got)
	}
}
