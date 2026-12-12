// Package eq is the 10-band equalizer shared by the config, the Apple engine
// and mpv. The bands match the Web Audio graph already used in
// internal/engine/apple (eqJS), so a preset means the same on both backends.
package eq

import (
	"fmt"
	"math"
	"strings"
)

const BandCount = 10

// Frequencies are the centres of the ten bands, low to high.
var Frequencies = [BandCount]int{32, 64, 125, 250, 500, 1000, 2000, 4000, 8000, 16000}

const (
	MinDB = -12
	MaxDB = 12
)

// Preset is one named curve. Preamp compensates the boost so the result does
// not clip; the UI can still edit it by hand.
type Preset struct {
	Name   string
	Gains  [BandCount]int
	Preamp int
}

// Presets are deliberately shaped to sound like their names, not measured.
var Presets = []Preset{
	{"flat", [BandCount]int{}, 0},
	{"rock", [BandCount]int{4, 3, 2, 0, -1, -1, 0, 2, 3, 4}, -3},
	{"pop", [BandCount]int{2, 2, 1, 0, 0, 1, 2, 3, 3, 2}, -2},
	{"jazz", [BandCount]int{3, 2, 1, 2, 1, 0, 1, 2, 2, 3}, -2},
	{"classical", [BandCount]int{2, 1, 0, 0, 0, 0, 0, 1, 2, 3}, -2},
	{"electronic", [BandCount]int{6, 5, 4, 2, 0, -1, 0, 2, 4, 5}, -5},
	{"acoustic", [BandCount]int{3, 2, 1, 1, 1, 1, 1, 2, 2, 3}, -2},
	{"vocal", [BandCount]int{-3, -2, -1, 1, 3, 4, 4, 3, 1, 0}, -4},
	{"bass boost", [BandCount]int{6, 5, 4, 2, 0, 0, 0, 0, 0, 0}, -5},
	{"bass reducer", [BandCount]int{-6, -5, -4, -2, 0, 0, 0, 0, 0, 0}, 0},
	{"treble boost", [BandCount]int{0, 0, 0, 0, 0, 1, 2, 4, 5, 6}, -5},
	{"loudness", [BandCount]int{4, 4, 2, 0, -2, -2, 0, 2, 4, 5}, -4},
}

// Settings is one complete EQ state: a preset name (or "custom"), the ten
// gains in dB and the preamp.
type Settings struct {
	Preset string
	Gains  [BandCount]int
	Preamp int
}

func flat() Settings { return Settings{Preset: "flat"} }

// Find resolves a preset name case-insensitively.
func Find(name string) (Preset, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, p := range Presets {
		if p.Name == name {
			return p, true
		}
	}
	return Preset{}, false
}

// Normalize turns the config's loose values into a valid state. Explicit bands
// win when there are exactly ten; otherwise the named preset supplies them.
func Normalize(preset string, bands []float64, preamp float64) Settings {
	preset = strings.ToLower(strings.TrimSpace(preset))
	if preset == "" {
		if len(bands) == BandCount {
			preset = "custom"
		} else {
			preset = "flat"
		}
	}
	pre := clamp(int(math.Round(preamp)), MinDB, MaxDB)

	if len(bands) == BandCount {
		s := Settings{Preset: preset, Preamp: pre}
		for i, g := range bands {
			s.Gains[i] = clamp(int(math.Round(g)), MinDB, MaxDB)
		}
		if preset == "" {
			s.Preset = "custom"
		}
		return s
	}
	if p, ok := Find(preset); ok {
		return Settings{Preset: p.Name, Gains: p.Gains, Preamp: p.Preamp}
	}
	return flat()
}

// Next returns the preset after current, wrapping. "custom" starts over at
// flat.
func Next(current string) Preset {
	current = strings.ToLower(strings.TrimSpace(current))
	idx := -1
	for i, p := range Presets {
		if p.Name == current {
			idx = i
			break
		}
	}
	return Presets[(idx+1+len(Presets))%len(Presets)]
}

// FilterString is the mpv audio-filter chain for the curve. It is empty for a
// completely flat EQ, which lets the player clear the filter instead of adding
// a no-op one. The syntax was checked with ffmpeg's equalizer filter.
func FilterString(gains [BandCount]int, preamp int) string {
	preamp = clamp(preamp, MinDB, MaxDB)
	any := preamp != 0
	for _, g := range gains {
		if g != 0 {
			any = true
			break
		}
	}
	if !any {
		return ""
	}

	var b strings.Builder
	b.WriteString("lavfi=[")
	if preamp != 0 {
		fmt.Fprintf(&b, "volume=%ddB", preamp)
	}
	first := preamp == 0
	for i, g := range gains {
		if g == 0 {
			continue
		}
		if !first {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "equalizer=f=%d:t=q:w=1:g=%d", Frequencies[i], g)
		first = false
	}
	b.WriteByte(']')
	return b.String()
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Floats is the config-friendly shape of the gains.
func (s Settings) Floats() []float64 {
	out := make([]float64, BandCount)
	for i, g := range s.Gains {
		out[i] = float64(g)
	}
	return out
}
