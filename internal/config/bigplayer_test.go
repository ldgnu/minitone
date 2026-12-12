package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBigPlayerDefaultAndOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("MINITONE_BIG_PLAYER", "")

	// No config file: the default is on.
	if cfg := Load(); !cfg.BigPlayer {
		t.Fatal("big_player should default to true")
	}

	// An explicit false must win.
	path := filepath.Join(dir, ".config", "minitone", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"big_player": false}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if cfg := Load(); cfg.BigPlayer {
		t.Fatal("big_player=false in the file was ignored")
	}
}
