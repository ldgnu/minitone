package spectrum

import (
	"math"
	"math/cmplx"
	"testing"
)

func TestSilenceReadsAsEmptyBars(t *testing.T) {
	quiet := make([]complex128, window)
	for i, v := range Bands(quiet) {
		if v != 0 {
			t.Fatalf("bar %d of silence is %v, want 0", i, v)
		}
	}
}

func TestToneLightsItsOwnBandAndNotTheOthers(t *testing.T) {
	// The check that catches a wrong bin-to-bar mapping, which otherwise looks
	// plausible on screen — bars move, just not with the music.
	const hz = 1000.0

	// Windowed, exactly as the analysis does it. Without the window a tone whose
	// period does not divide the window leaks across every bin, and the test
	// measures the leak rather than the tone.
	buf := make([]complex128, window)
	for i := range buf {
		f := float64(i)
		hann := 0.5 - 0.5*math.Cos(2*math.Pi*f/float64(window-1))
		buf[i] = complex(0.5*hann*math.Sin(2*math.Pi*hz*f/rate), 0)
	}
	fft(buf)

	out := Bands(buf)
	// Localised, not silent. A tone spread over 96 octave bands lands in two or
	// three of them, and with a deliberately narrow decibel window it is right
	// that those reach the top. What would be wrong is the whole spectrum
	// reaching it — the saturation bug this test was written for.
	lit := 0
	for _, v := range out {
		if v > 0 {
			lit++
		}
	}
	if lit < 1 || lit > 6 {
		t.Fatalf("a single tone lit %d of %d bands: %v", lit, BANDS, out)
	}

	loudest := 0
	for i, v := range out {
		if v > out[loudest] {
			loudest = i
		}
	}
	// Which bar 1kHz lands in, from the same octave spacing Bands uses.
	expected := int(BANDS * math.Log10(hz/lowestHz) / math.Log10(highestHz/lowestHz))
	if diff := loudest - expected; diff < -1 || diff > 1 {
		t.Fatalf("1kHz lit bar %d, expected about %d", loudest, expected)
	}
	t.Logf("1kHz lit %d bands, loudest bar %d (expected about %d)", lit, loudest, expected)
}

func TestFFTOfAnImpulseIsFlat(t *testing.T) {
	x := make([]complex128, window)
	x[0] = 1
	fft(x)

	for i, c := range x {
		if m := cmplx.Abs(c); math.Abs(m-1) > 1e-9 {
			t.Fatalf("bin %d of a unit impulse is %v, want 1", i, m)
		}
	}
}

func TestFFTOfASinePeaksInItsBin(t *testing.T) {
	// Exactly 64 cycles across the window, so the tone lands in one bin and the
	// expected magnitude is analytic: a real sine of amplitude 1 gives N/2.
	const cycles = 64

	x := make([]complex128, window)
	for i := range x {
		x[i] = complex(math.Sin(2*math.Pi*cycles*float64(i)/window), 0)
	}
	fft(x)

	peak, at := 0.0, 0
	for i := 0; i < window/2; i++ {
		if m := cmplx.Abs(x[i]); m > peak {
			peak, at = m, i
		}
	}
	if at != cycles {
		t.Fatalf("sine at bin %d peaked in bin %d", cycles, at)
	}
	if want := float64(window) / 2; math.Abs(peak-want) > 1 {
		t.Fatalf("peak magnitude %v, want %v", peak, want)
	}
}

func TestBandsSilencesBinsOutsideTheRange(t *testing.T) {
	// The first band starts at 30Hz, not at DC: a transform holding nothing but
	// a DC offset must leave the bars dark instead of pinning the lowest one.
	spec := make([]complex128, window)
	spec[0] = complex(1000, 0)
	for i, v := range Bands(spec) {
		if v != 0 {
			t.Fatalf("bar %d lit by DC alone: %v", i, v)
		}
	}
}
