package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ldgnu/minitone/internal/eq"
)

const (
	// DefaultSearchDebounce is the delay before a keystroke turns into a search.
	DefaultSearchDebounce = 300 * 1000 * 1000 // 300ms in nanoseconds
	// DefaultDebounceMin / Max bound the configurable debounce.
	DefaultDebounceMin = 100 * 1000 * 1000 // 100ms
	DefaultDebounceMax = 800 * 1000 * 1000 // 800ms
)

// Config is the on-disk configuration (~/.config/minitone/config.json).
//
// Every field is optional: Load fills sensible defaults for anything missing so
// an empty (or absent) config file is always valid.
type Config struct {
	NavidromeURL  string   `json:"navidrome_url"`
	NavidromeUser string   `json:"navidrome_user"`
	NavidromePass string   `json:"navidrome_pass"`
	Theme         string   `json:"theme"`
	LibraryPaths  []string `json:"library_paths"`
	Volume        int      `json:"volume"`

	// RestoreSession saves and restores the last track, position, queue,
	// volume, shuffle and repeat across runs.
	RestoreSession bool `json:"restore_session"`

	// DefaultSource limits searches to a single source. It defaults to "apple";
	// "all" fans out to every source, and a /prefix in the filter always wins.
	DefaultSource string `json:"default_source"`

	// SearchDebounceMs is the keystroke debounce, in milliseconds.
	SearchDebounceMs int `json:"search_debounce_ms"`

	// BigPlayer starts the expanded 11-row player when the terminal fits
	// (72x20). Ctrl+B still collapses/expands it.
	BigPlayer bool `json:"big_player"`

	// Autoplay keeps the queue going when it runs out: it asks the current
	// source for tracks by the same artist in the background. Default true.
	Autoplay bool `json:"autoplay"`

	// EQ is the 10-band equalizer. Bands are dB in -12..12; a named preset
	// supplies the curve unless custom bands were saved.
	EQPreset string    `json:"eq_preset"`
	EQBands  []float64 `json:"eq_bands,omitempty"`
	EQPreamp float64   `json:"eq_preamp"`

	// KeyBindings allows overriding a few actions: {"queue": "ctrl+q"}.
	KeyBindings map[string]string `json:"keybindings,omitempty"`

	// TasteGenres / TasteArtists describe what you like (taken as reference
	// from Apple Music): e.g. ["hardcore","uptempo"], ["Angerfist","Miss K8"].
	// They seed the auto-generated playlists and the weekly discovery mix.
	TasteGenres  []string `json:"taste_genres,omitempty"`
	TasteArtists []string `json:"taste_artists,omitempty"`

	// WeeklyRefreshDays controls how often auto playlists refresh (default 7).
	WeeklyRefreshDays int `json:"weekly_refresh_days,omitempty"`

	// AppleMusic enables the Apple Music catalogue as a source (default true).
	// The engine behind it is only started on the first Apple search, so a
	// library-only session never pays for it.
	AppleMusic bool `json:"apple_music"`

	// AppleProfile is the Chromium profile that holds the Apple session. It
	// belongs to minitone, not to amtui or any other client: one profile, one
	// owner, or Chromium's profile lock turns into a mystery.
	AppleProfile string `json:"apple_profile,omitempty"`
}

func configPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "minitone", "config.json")
}

// Path returns the config file location ("" when the home dir is unknown).
func Path() string { return configPath() }

func Load() *Config {
	cfg := &Config{
		Theme:            "terminal",
		Volume:           70,
		RestoreSession:   true,
		DefaultSource:    "apple",
		SearchDebounceMs: 300,
		BigPlayer:        true,
		Autoplay:         true,
		EQPreset:         "flat",
		AppleMusic:       true,
	}

	if p := configPath(); p != "" {
		if data, err := os.ReadFile(p); err == nil {
			_ = json.Unmarshal(data, cfg)
		}
	}

	if v := os.Getenv("NAVIDROME_URL"); v != "" {
		cfg.NavidromeURL = v
	}
	if v := os.Getenv("NAVIDROME_USER"); v != "" {
		cfg.NavidromeUser = v
	}
	if v := os.Getenv("NAVIDROME_PASS"); v != "" {
		cfg.NavidromePass = v
	}
	if v := os.Getenv("MINITONE_THEME"); v != "" {
		cfg.Theme = v
	}
	if v := os.Getenv("MINITONE_VOLUME"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Volume = n
		}
	}
	if v := os.Getenv("MINITONE_RESTORE_SESSION"); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.RestoreSession = b
		}
	}
	if v := os.Getenv("MINITONE_BIG_PLAYER"); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.BigPlayer = b
		}
	}
	if v := os.Getenv("MINITONE_LIBRARY"); v != "" {
		for _, p := range strings.Split(v, string(os.PathListSeparator)) {
			p = strings.TrimSpace(p)
			if p != "" {
				cfg.LibraryPaths = append(cfg.LibraryPaths, p)
			}
		}
	}

	cfg.normalize()
	return cfg
}

// normalize repairs out-of-range or missing values after unmarshalling.
func (c *Config) normalize() {
	if c.Theme == "" {
		c.Theme = "terminal"
	}
	if c.Volume <= 0 || c.Volume > 100 {
		c.Volume = 70
	}
	if c.DefaultSource == "" {
		c.DefaultSource = "apple"
	}
	c.DefaultSource = strings.ToLower(strings.TrimSpace(c.DefaultSource))
	if c.SearchDebounceMs <= 0 {
		c.SearchDebounceMs = 300
	}
	if c.SearchDebounceMs < 100 {
		c.SearchDebounceMs = 100
	}
	if c.SearchDebounceMs > 800 {
		c.SearchDebounceMs = 800
	}

	eqs := eq.Normalize(c.EQPreset, c.EQBands, c.EQPreamp)
	c.EQPreset = eqs.Preset
	c.EQBands = eqs.Floats()
	c.EQPreamp = float64(eqs.Preamp)

	// Sensible default: ~/Music when the user configured nothing.
	if len(c.LibraryPaths) == 0 {
		if home, err := os.UserHomeDir(); err == nil {
			for _, name := range []string{"Music", "Música", "music"} {
				dir := filepath.Join(home, name)
				if st, err := os.Stat(dir); err == nil && st.IsDir() {
					c.LibraryPaths = append(c.LibraryPaths, dir)
				}
			}
		}
	}
	if c.WeeklyRefreshDays <= 0 {
		c.WeeklyRefreshDays = 7
	}
	if c.AppleProfile == "" {
		if home, err := os.UserHomeDir(); err == nil {
			c.AppleProfile = filepath.Join(home, ".config", "minitone", "apple")
		}
	}
}

// Debounce returns the configured debounce clamped to a sane range.
func (c *Config) Debounce() int {
	n := c.SearchDebounceMs
	if n <= 0 {
		n = 300
	}
	if n < 100 {
		n = 100
	}
	if n > 800 {
		n = 800
	}
	return n
}

func (c *Config) HasNavidrome() bool {
	return c.NavidromeURL != "" && c.NavidromeUser != "" && c.NavidromePass != ""
}

// PatchFile updates only the given keys in the config file, preserving every
// other key (including ones this version does not know). The file is written
// with 0600, like Save.
func PatchFile(updates map[string]any) error {
	p := configPath()
	if p == "" {
		return nil
	}

	raw := map[string]json.RawMessage{}
	if data, err := os.ReadFile(p); err == nil {
		if err := json.Unmarshal(data, &raw); err != nil {
			return err // never overwrite a file we cannot understand
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	for key, val := range updates {
		data, err := json.Marshal(val)
		if err != nil {
			return err
		}
		raw[key] = data
	}

	data, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}

// Save writes the config to the default path (best-effort).
func (c *Config) Save() error {
	p := configPath()
	if p == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o600)
}
