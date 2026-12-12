package player

import "github.com/ldgnu/minitone/internal/eq"

// SetEQ applies the 10-band curve to mpv through its audio filter chain. A flat
// curve clears the filter instead of installing a no-op one. The filter syntax
// (lavfi=[volume=..dB,equalizer=f=..]) was checked with ffmpeg before use; a
// failed send only means mpv is not running, so there is nothing to report.
func (p *Player) SetEQ(gains [10]int, preamp int) {
	filter := eq.FilterString(gains, preamp)
	if filter == "" {
		_ = p.sendCommand(map[string]any{"command": []any{"af", "clr", ""}})
		return
	}
	_ = p.sendCommand(map[string]any{"command": []any{"af", "set", filter}})
}
