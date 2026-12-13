// Package ctl is the small control protocol minitone exposes to the outside
// world: newline-delimited JSON over a Unix socket, one request in and one
// response out.
//
// It exists so the TUI is not the only way to drive the player. A shell, an
// editor or an assistant can say "play this" and let the running instance do
// it, with the same queue and the same sources the user sees.
//
// The package deliberately writes nothing to stdout or stderr: it runs inside
// the process that owns the terminal, where any stray byte corrupts the frame.
package ctl

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ldgnu/minitone/internal/models"
)

// SocketFileName is the socket both sides agree on.
const SocketFileName = "minitone.sock"

// Timeouts. Quick commands answer from the current state; a search has to wait
// for YouTube, the radio browser and Apple Music, so it gets more room.
const (
	// DefaultTimeout bounds a command that needs no network round-trip.
	DefaultTimeout = 3 * time.Second
	// SearchTimeout bounds play/search/queue, which run a real search first.
	SearchTimeout = 15 * time.Second
)

// Commands is every command the protocol understands, in help order.
var Commands = []string{"play", "search", "queue", "next", "prev", "pause", "status"}

// ErrNoInstance is returned when nothing is listening on the socket.
var ErrNoInstance = errors.New("no running minitone instance")

// Request is one control command.
type Request struct {
	// Cmd is one of Commands.
	Cmd string `json:"cmd"`
	// Query is the search text for play, search and queue. It may carry a
	// /source prefix, exactly like the TUI's filter.
	Query string `json:"q,omitempty"`
	// JSON asks the CLI to print the raw response. The server ignores it; it
	// travels here so both sides share one struct.
	JSON bool `json:"json,omitempty"`
}

// Track is one search result. It is models.Song so the JSON is the same shape
// the rest of minitone already uses.
type Track = models.Song

// Status is the snapshot "status" returns: what is playing, where, and how the
// player is configured right now.
type Status struct {
	Title          string  `json:"title,omitempty"`
	Artist         string  `json:"artist,omitempty"`
	Album          string  `json:"album,omitempty"`
	Source         string  `json:"source,omitempty"`
	State          string  `json:"state"`
	Elapsed        float64 `json:"elapsed"`
	Duration       float64 `json:"duration"`
	Volume         int     `json:"volume"`
	QueueLen       int     `json:"queue_len"`
	QueuePos       int     `json:"queue_pos"`
	AppleConnected bool    `json:"apple_connected"`
}

// Response is one reply. OK is the only field callers must check; Error is the
// human-readable reason when it is false.
type Response struct {
	OK      bool    `json:"ok"`
	Error   string  `json:"error,omitempty"`
	Message string  `json:"message,omitempty"`
	Track   *Track  `json:"track,omitempty"`
	Results []Track `json:"results,omitempty"`
	Status  *Status `json:"status,omitempty"`
}

// Normalize trims the command and query so the server never has to guess.
func (r Request) Normalize() Request {
	r.Cmd = strings.ToLower(strings.TrimSpace(r.Cmd))
	r.Query = strings.TrimSpace(r.Query)
	return r
}

// Validate reports whether the request can be served at all. The message is
// meant for a human: it says what the command needs.
func (r Request) Validate() error {
	switch r.Cmd {
	case "play", "search", "queue":
		if r.Query == "" {
			return fmt.Errorf("%s needs a query (minitone %s <search text>)", r.Cmd, r.Cmd)
		}
	case "next", "prev", "pause", "status":
	case "":
		return errors.New("missing command")
	default:
		return fmt.Errorf("unknown command %q (known: %s)", r.Cmd, strings.Join(Commands, ", "))
	}
	return nil
}

// Timeout is how long a command may take before both ends give up waiting.
func Timeout(cmd string) time.Duration {
	switch strings.ToLower(strings.TrimSpace(cmd)) {
	case "play", "search", "queue":
		return SearchTimeout
	default:
		return DefaultTimeout
	}
}

// SocketPath is where the running instance listens.
//
// $XDG_RUNTIME_DIR when it exists (per-user, mode 0700, cleaned by the session),
// otherwise a UID-scoped file in the temporary directory.
func SocketPath() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return filepath.Join(dir, SocketFileName)
		}
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("minitone-%d.sock", os.Getuid()))
}
