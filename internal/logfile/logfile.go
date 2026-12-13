// Package logfile keeps diagnostics away from the TUI.
//
// Anything written to stdout/stderr while Bubble Tea owns the terminal
// corrupts the frame: the cursor jumps and the last screen is painted over the
// current one. Chromium's CDP library does exactly that unless it is handed
// custom loggers, so the Apple engine and the app's pre-TUI warnings share one
// append-only file under the user cache directory.
package logfile

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
)

// Logger is a small, safe-for-concurrent-use file logger. A zero Logger (or a
// nil receiver) discards writes, so callers never need to check whether the
// file could be opened.
type Logger struct {
	mu sync.Mutex
	l  *log.Logger
	f  *os.File
}

// New opens (or creates) name under ~/.cache/minitone and appends to it.
// Failures are silent: a missing cache directory must not take the app down.
func New(name string) *Logger {
	dir, err := os.UserCacheDir()
	if err != nil || dir == "" {
		return &Logger{}
	}
	dir = filepath.Join(dir, "minitone")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return &Logger{}
	}
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return &Logger{}
	}
	return &Logger{f: f, l: log.New(f, "", log.LstdFlags)}
}

// NewWriter is the test seam: same formatter, no file.
func NewWriter(w io.Writer) *Logger {
	return &Logger{l: log.New(w, "", log.LstdFlags)}
}

// Printf implements the signature chromedp.WithLogf expects.
func (l *Logger) Printf(format string, args ...any) {
	if l == nil || l.l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.l.Printf(format, args...)
}

// Errorf implements the signature chromedp.WithErrorf expects.
func (l *Logger) Errorf(format string, args ...any) {
	l.Printf("ERROR: "+format, args...)
}

// Close releases the file. It is safe to call on a logger without one.
func (l *Logger) Close() error {
	if l == nil || l.f == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	err := l.f.Close()
	l.f = nil
	return err
}

var (
	defaultOnce sync.Once
	defaultLog  *Logger
)

// Default is the shared engine/app diagnostic file: ~/.cache/minitone/apple.log.
func Default() *Logger {
	defaultOnce.Do(func() { defaultLog = New("apple.log") })
	return defaultLog
}
