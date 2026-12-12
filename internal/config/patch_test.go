package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPatchFilePreservesUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	path := filepath.Join(dir, ".config", "minitone", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	original := `{"theme":"nord","future_knob":{"x":1},"navidrome_url":"old"}`
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}

	err := PatchFile(map[string]any{
		"navidrome_url":  "https://music.example",
		"navidrome_user": "javi",
		"library_paths":  []string{"/music", "/flac"},
	})
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got["theme"] != "nord" {
		t.Fatalf("theme was not preserved: %v", got["theme"])
	}
	if _, ok := got["future_knob"]; !ok {
		t.Fatal("unknown key was dropped")
	}
	if got["navidrome_url"] != "https://music.example" || got["navidrome_user"] != "javi" {
		t.Fatalf("patched values wrong: %v", got)
	}
	paths, ok := got["library_paths"].([]any)
	if !ok || len(paths) != 2 || paths[0] != "/music" {
		t.Fatalf("library_paths wrong: %v", got["library_paths"])
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 600", st.Mode().Perm())
	}
}
