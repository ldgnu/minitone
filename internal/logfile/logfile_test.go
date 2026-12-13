package logfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewAppendsUnderTheCacheDirectory(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)

	l := New("apple.log")
	l.Printf("one %d", 1)
	l.Errorf("two %s", "bad")
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(cache, "minitone", "apple.log")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("log file missing: %v", err)
	}
	text := string(data)
	for _, want := range []string{"one 1", "ERROR: two bad"} {
		if !strings.Contains(text, want) {
			t.Fatalf("log missing %q:\n%s", want, text)
		}
	}
}

func TestNilLoggerIsSafe(t *testing.T) {
	var l *Logger
	l.Printf("ignored")
	l.Errorf("ignored")
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
}
