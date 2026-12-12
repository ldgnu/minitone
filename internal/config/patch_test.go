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

func TestEQConfigLoadAndPatch(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)

	// Defaults: flat with ten zero bands.
	cfg := Load()
	if cfg.EQPreset != "flat" || len(cfg.EQBands) != 10 || cfg.EQPreamp != 0 {
		t.Fatalf("default EQ = %q %v %v", cfg.EQPreset, cfg.EQBands, cfg.EQPreamp)
	}

	// A named preset supplies the curve when no bands were saved.
	path := filepath.Join(dir, ".config", "minitone", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"eq_preset":"rock","theme":"nord"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg = Load()
	if cfg.EQPreset != "rock" || cfg.EQBands[0] != 4 || cfg.EQPreamp != -3 {
		t.Fatalf("rock EQ = %q %v %v", cfg.EQPreset, cfg.EQBands, cfg.EQPreamp)
	}

	// Patch preserves unrelated keys and writes 0600.
	bands := make([]float64, 10)
	bands[0] = 9
	if err := PatchFile(map[string]any{"eq_preset": "custom", "eq_bands": bands, "eq_preamp": -2}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if raw["theme"] != "nord" || raw["eq_preset"] != "custom" {
		t.Fatalf("patched file = %v", raw)
	}
	st, _ := os.Stat(path)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o", st.Mode().Perm())
	}
}
