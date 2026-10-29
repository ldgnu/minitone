// Command spectrum-probe draws the spectrum bars in the terminal.
//
// It exists to check by eye that capture works on this machine — that the
// monitor follows the default sink, that the frame rate is real, that the bars
// punch instead of drifting — without launching the whole TUI. One line per
// frame, redrawn in place with an ANSI cursor-up.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ldgnu/minitone/internal/spectrum"
)

// drawInterval is the screen's rate. The analysis produces frames every ~12ms
// and the channel keeps only the newest, so the probe shows what the TUI would.
const drawInterval = 50 * time.Millisecond

// ramp maps a bar height to a block, so one cell carries eight levels.
var ramp = []rune{' ', '▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

func main() {
	width := flag.Int("width", 64, "columns to draw (the 96 bands are folded to this)")
	flag.Parse()
	if *width < 1 {
		fmt.Fprintln(os.Stderr, "spectrum-probe: -width must be at least 1")
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	frames, err := spectrum.Start(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "spectrum-probe: %v\n", err)
		os.Exit(1)
	}

	var latest [spectrum.BANDS]float32
	have := false
	drawn := false

	fmt.Print("\x1b[?25l") // hide the cursor while the line is rewritten
	defer fmt.Print("\x1b[?25h\n")

	tick := time.NewTicker(drawInterval)
	defer tick.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case frame, ok := <-frames:
			if !ok {
				return
			}
			// Keep only the newest: drawing every frame would queue, and a
			// visualiser that queues is one running late.
			latest, have = frame, true
		case <-tick.C:
			if !have {
				continue
			}
			if drawn {
				fmt.Print("\x1b[1A\r\x1b[2K") // up one, to column 0, clear
			}
			fmt.Println(render(latest, *width))
			drawn = true
		}
	}
}

// render draws one row of bars.
func render(bars [spectrum.BANDS]float32, width int) string {
	levels := fold(bars, width)
	var b strings.Builder
	b.Grow(width * 3)
	for _, v := range levels {
		b.WriteRune(glyph(v))
	}
	return b.String()
}

// fold squeezes the 96 analysed bands into width columns, taking the loudest
// band of each group — the same folding the TUI does, since a narrow terminal
// must not lose a spike to whichever band happened to land on a boundary.
func fold(bars [spectrum.BANDS]float32, width int) []float32 {
	out := make([]float32, width)
	for i := range out {
		from := min(i*spectrum.BANDS/width, spectrum.BANDS-1)
		to := min(max((i+1)*spectrum.BANDS/width, from+1), spectrum.BANDS)
		peak := float32(0)
		for _, v := range bars[from:to] {
			peak = max(peak, v)
		}
		out[i] = peak
	}
	return out
}

// glyph picks the block for a 0..1 level. Silence is a space, and anything
// above it gets at least the lowest block so a quiet bar is not invisible.
func glyph(v float32) rune {
	idx := int(v*float32(len(ramp)-1) + 0.999)
	return ramp[min(max(idx, 0), len(ramp)-1)]
}
