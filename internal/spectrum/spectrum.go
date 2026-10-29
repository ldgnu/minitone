// Package spectrum turns whatever the machine is playing into bars.
//
// It listens rather than being told. The player owns its own audio and never
// hands copies over, so this records the loopback every output exposes — the
// PulseAudio monitor source — which is how cava and every other visualiser
// works. The consequence worth knowing: the bars follow the default sink, not
// one application. Keeping a notification chime out of them is the consumer's
// job (it only draws while the player reports itself playing), because the
// alternative is asking the server to narrow a record stream to one sink-input
// — which real PulseAudio honours and pipewire-pulse quietly ignores.
//
// Nothing here prints. A visualiser is decoration: when there is no audio
// server the bars simply never appear, and that must not disturb the TUI.
package spectrum

import (
	"context"
	"fmt"
	"math"
	"math/cmplx"
	"sync"
	"time"

	"github.com/jfreymuth/pulse"
)

// BANDS is how many bands are analysed.
//
// Not how many bars are drawn. The terminal width decides that, and it changes
// when somebody resizes the window — which the audio side has no business
// knowing about. So this is a generous fixed resolution and the drawing side
// folds it down to whatever width it has.
const BANDS = 96

// How much audio each transform looks at. 2048 at 44.1kHz is ~46ms, which is
// what buys the frequency resolution — it is not what sets the frame rate.
//
// 4096 is worse, which is not obvious: it resolves the low end better, but
// doubling the window halves the energy per bin and doubles the divisor below,
// and the ~6dB that costs takes the whole bass end under the floor.
const window = 2048

// How much of it is new each frame.
//
// Tying this to window would mean one frame per 46ms — 21 a second, which reads
// as choppy next to a 60fps draw loop. Overlapping windows keep the resolution
// and quadruple the rate: each frame slides 512 samples in and transforms the
// last 2048, so the bars move every ~12ms.
const hop = 512

// rate is what we ask the server for and what every bin-to-hertz mapping below
// assumes. PulseAudio resamples, so the monitor's native rate does not matter.
const rate = 44100

// Below this a frame counts as silence, and silence is not sent: a paused
// player should not wake the draw loop twenty times a second to render nothing.
const silenceFloor = 0.002

// The falloff: a bar drops to fallTo of its height in fallSeconds.
//
// This is what "responsive" actually means here, and it is not the frame rate.
// A bar that takes a full second to fall drifts between levels instead of
// punching; a quarter of a second is Winamp's. Expressed as a time rather than
// a per-frame factor, because a per-frame constant silently means something
// different the moment hop changes.
const (
	fallTo      = 0.02
	fallSeconds = 0.25
)

// The decibel window the bars span.
//
// Tuned against real music, not a tone. A 0dB ceiling is right for a pure sine,
// where one bin holds everything; music spreads its energy over hundreds of
// bins, so no single one gets near full scale and the bars would sit in the
// bottom third of their range. On an ordinary track per-band peaks land around
// -45dB, which this puts in the middle.
const (
	quietDB = -62.0
	loudDB  = -26.0
)

// The range the octave-spaced bands cover.
const (
	lowestHz  = 30.0
	highestHz = 16000.0
)

// retryDelay is how long to wait before looking for the sink again.
//
// The default sink and its monitor come and go with the audio server and with
// device changes, so reconnecting is not startup logic — it is the ordinary
// state of things.
const retryDelay = 700 * time.Millisecond

// pollInterval is how often the analysis asks the ring for new samples. It has
// to be well under a frame (~12ms at hop/rate) or the bars stutter, and it is a
// poll rather than a wakeup so a cancelled context is noticed promptly without
// a cond var that nobody signals on shutdown.
const pollInterval = 4 * time.Millisecond

// clientTimeout bounds the connection and every request, so a hung server
// surfaces as an error instead of a wedged goroutine.
const clientTimeout = 3 * time.Second

// Start opens the monitor of the default sink and returns a depth-one channel
// of 96-bar frames. A depth-one channel is deliberate: a visualiser that queues
// is a visualiser running late, so when the screen cannot keep up the frame is
// dropped instead.
//
// It returns an error only when there is no audio server to listen to at the
// moment of the call. Once running, the channel is closed when ctx is
// cancelled; if the stream dies while ctx is alive it reconnects by itself.
func Start(ctx context.Context) (<-chan [BANDS]float32, error) {
	mon, err := dial()
	if err != nil {
		return nil, err
	}

	frames := make(chan [BANDS]float32, 1)
	go func() {
		defer close(frames)
		analysis := newAnalyser()
		for {
			if !serve(ctx, mon, analysis, frames) {
				mon.close()
				return
			}
			mon.close()
			if mon = redial(ctx); mon == nil {
				return
			}
		}
	}()
	return frames, nil
}

// monitor is one live connection: the client, the record stream, and the ring
// the stream feeds.
type monitor struct {
	client *pulse.Client
	stream *pulse.RecordStream
	audio  *sampleRing
}

func (m *monitor) close() {
	// After a lost server the stream already reports itself closed and refuses
	// further requests; Close on the client is only a socket close, safe twice.
	m.stream.Close()
	m.client.Close()
}

// dial connects, resolves the default sink and starts recording its monitor.
func dial() (*monitor, error) {
	client, err := pulse.NewClient(
		pulse.ClientApplicationName("minitone"),
		pulse.ClientTimeout(clientTimeout),
	)
	if err != nil {
		return nil, fmt.Errorf("spectrum: connect to PulseAudio: %w", err)
	}

	sink, err := client.DefaultSink()
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("spectrum: resolve default sink: %w", err)
	}

	// Half a second of slack. The analysis keeps up easily; the margin only
	// covers a scheduler hiccup without making the bars noticeably late.
	audio := newSampleRing(rate / 2)

	stream, err := client.NewRecord(
		pulse.Float32Writer(func(samples []float32) (int, error) {
			// Called from the client's read goroutine, which blocks for as long
			// as this takes: push and return.
			audio.push(samples)
			return len(samples), nil
		}),
		pulse.RecordMonitor(sink),
		pulse.RecordMono,
		pulse.RecordSampleRate(rate),
		// Ask for fragments the size of one hop. Left to its defaults the
		// server hands a recording client audio in large chunks: reads arrive
		// in bursts and a depth-one channel keeps only the last of each, which
		// measured at under two frames a second on screen.
		pulse.RecordBufferFragmentSize(hop*4),
		pulse.RecordMediaName("minitone spectrum"),
	)
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("spectrum: create monitor stream: %w", err)
	}

	// NewRecord creates the stream corked; nothing arrives until this.
	stream.Start()
	return &monitor{client: client, stream: stream, audio: audio}, nil
}

// redial waits out the retry delay and then keeps trying to connect. It returns
// nil when ctx ends first.
func redial(ctx context.Context) *monitor {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(retryDelay):
		}
		if mon, err := dial(); err == nil {
			return mon
		}
	}
}

// serve consumes one connection until ctx ends (returns false, stop for good)
// or the stream goes away (returns true, reconnect).
func serve(ctx context.Context, mon *monitor, analysis *analyser, frames chan<- [BANDS]float32) bool {
	pending := make([]float32, 0, 2*hop)
	chunk := make([]float32, hop)

	tick := time.NewTicker(pollInterval)
	defer tick.Stop()

	for {
		select {
		case <-ctx.Done():
			return false
		case <-tick.C:
		}

		if !mon.stream.Running() {
			// Corked or the server dropped us. Either way this stream is done;
			// the caller rebuilds the client from scratch, because a lost
			// connection cannot be reused.
			return true
		}

		for {
			n := mon.audio.pop(chunk)
			if n == 0 {
				break
			}
			pending = append(pending, chunk[:n]...)
			// Whole hops only: the falloff is expressed per hop, so a partial
			// one would make the bars fall at a different speed than intended.
			for len(pending) >= hop {
				if frame, ok := analysis.step(pending[:hop]); ok {
					select {
					case frames <- frame:
					default:
						// The consumer is not drawing; drop this frame rather
						// than make it wait for one it will never show.
					}
				}
				pending = pending[:copy(pending, pending[hop:])]
			}
		}
	}
}

// analyser is the state that outlives a connection: the sliding window, the
// precomputed Hann window, and the bar heights that fall between frames. A
// reconnect reshapes the audio but not what the bars were doing.
type analyser struct {
	hann      []float32
	history   []float32
	bars      [BANDS]float32
	wasSilent bool
	perFrame  float32
	buf       []complex128
}

func newAnalyser() *analyser {
	a := &analyser{
		hann:     make([]float32, window),
		history:  make([]float32, window),
		perFrame: fallPerFrame(),
		buf:      make([]complex128, window),
	}
	// The Hann window, precomputed: without it every bar smears into its
	// neighbours and the whole thing looks like one lump moving.
	for i := range a.hann {
		t := float64(i) / float64(window-1)
		a.hann[i] = float32(0.5 - 0.5*math.Cos(2*math.Pi*t))
	}
	return a
}

// fallPerFrame is how much of its height a bar keeps per hop.
func fallPerFrame() float32 {
	hopSeconds := float32(hop) / float32(rate)
	return float32(math.Pow(fallTo, float64(hopSeconds/fallSeconds)))
}

// step slides fresh samples into the window, and returns the frame to send —
// ok is false when this hop is not worth drawing.
func (a *analyser) step(fresh []float32) ([BANDS]float32, bool) {
	if len(fresh) > window {
		fresh = fresh[len(fresh)-window:]
	}
	copy(a.history, a.history[len(fresh):])
	copy(a.history[window-len(fresh):], fresh)

	// Look before transforming. A paused player still delivers silence in real
	// time, so a peak over the raw samples costs one pass and answers the same
	// question as an FFT.
	loudest := float32(0)
	for _, s := range a.history {
		if v := float32(math.Abs(float64(s))); v > loudest {
			loudest = v
		}
	}
	if loudest < silenceFloor && allBelow(a.bars, silenceFloor) {
		a.wasSilent = true
		return [BANDS]float32{}, false
	}

	for i, s := range a.history {
		a.buf[i] = complex(float64(s*a.hann[i]), 0)
	}
	fft(a.buf)

	freshBands := Bands(a.buf)
	silent := allBelow(freshBands, silenceFloor)
	for i, level := range freshBands {
		if fall := a.bars[i] * a.perFrame; fall > level {
			a.bars[i] = fall
		} else {
			a.bars[i] = level
		}
	}
	if silent && a.wasSilent {
		return [BANDS]float32{}, false
	}
	a.wasSilent = silent && allBelow(a.bars, silenceFloor)
	return a.bars, true
}

// Bands folds a spectrum into bars, spaced by octave rather than by hertz.
//
// A linear split puts almost everything in the first two bars — half the bins of
// a 44.1kHz signal describe 11kHz and up, where music has very little. Ears hear
// pitch logarithmically, so the bars are spaced that way too.
//
// spec is a forward transform of window samples; only its first half is
// meaningful, the rest mirrors it.
func Bands(spec []complex128) [BANDS]float32 {
	var out [BANDS]float32
	// Only the first half is meaningful.
	bins := len(spec) / 2
	if bins == 0 {
		return out
	}
	hzPerBin := float32(rate) / float32(len(spec))
	ratio := float32(highestHz / lowestHz)

	for i := range out {
		lo := lowestHz * powf(ratio, float32(i)/BANDS)
		hi := lowestHz * powf(ratio, float32(i+1)/BANDS)
		from := min(int(lo/hzPerBin), bins-1)
		to := min(max(int(hi/hzPerBin), from+1), bins)

		peak := float32(0)
		for _, c := range spec[from:to] {
			if m := float32(cmplx.Abs(c)); m > peak {
				peak = m
			}
		}
		// Normalised by the window first. An FFT's magnitudes scale with the
		// number of samples, so a bin carrying an ordinary signal comes out in
		// the tens — and a decibel scale built for 0..1 then clamps almost every
		// bar to full. That does not look like a bug in a test, it looks like a
		// solid block on screen.
		level := peak / (float32(len(spec)) / 2)
		// Decibels, then squashed into 0..1. Amplitude alone spends the whole
		// range on the loudest bar and leaves the rest flat on the floor.
		db := 20 * log10(max(level, 1e-9))
		out[i] = min(max((db-quietDB)/(loudDB-quietDB), 0), 1)
	}
	return out
}

// fft is an in-place radix-2 Cooley-Tukey transform of a power-of-two length,
// forward direction. Small enough to write out, and the alternative is a
// dependency for one fixed size of 2048.
func fft(x []complex128) {
	n := len(x)
	if n < 2 {
		return
	}
	if n&(n-1) != 0 {
		panic("spectrum: fft length must be a power of two")
	}

	// Reorder into bit-reversed indices first, so the butterflies below can walk
	// the array in place without a scratch buffer.
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}

	for size := 2; size <= n; size <<= 1 {
		half := size / 2
		angle := -2 * math.Pi / float64(size)
		step := complex(math.Cos(angle), math.Sin(angle))
		for start := 0; start < n; start += size {
			w := complex(1, 0)
			for k := 0; k < half; k++ {
				u := x[start+k]
				v := x[start+k+half] * w
				x[start+k] = u + v
				x[start+k+half] = u - v
				w *= step
			}
		}
	}
}

// sampleRing is a bounded FIFO of mono samples.
//
// The writer is called on the audio client's single read goroutine, which stops
// reading while it runs, so the write side must never block. When the analysis
// falls behind, the oldest audio is dropped: for a visualiser, stale samples are
// worth less than current ones.
type sampleRing struct {
	mu   sync.Mutex
	buf  []float32
	head int
	n    int
}

func newSampleRing(capacity int) *sampleRing {
	return &sampleRing{buf: make([]float32, capacity)}
}

func (r *sampleRing) push(p []float32) {
	if len(p) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(p) >= len(r.buf) {
		copy(r.buf, p[len(p)-len(r.buf):])
		r.head, r.n = 0, len(r.buf)
		return
	}
	if drop := len(p) - (len(r.buf) - r.n); drop > 0 {
		r.head = (r.head + drop) % len(r.buf)
		r.n -= drop
	}
	for _, v := range p {
		r.buf[(r.head+r.n)%len(r.buf)] = v
		r.n++
	}
}

// pop copies up to len(dst) samples out, oldest first, and reports how many.
func (r *sampleRing) pop(dst []float32) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	n := min(len(dst), r.n)
	for i := 0; i < n; i++ {
		dst[i] = r.buf[(r.head+i)%len(r.buf)]
	}
	r.head = (r.head + n) % len(r.buf)
	r.n -= n
	return n
}

func allBelow(bars [BANDS]float32, floor float32) bool {
	for _, v := range bars {
		if v >= floor {
			return false
		}
	}
	return true
}

// powf and log10 keep the arithmetic in float32, like the original, so the
// numbers on screen match it to the last bar rather than approximately.
func powf(base, exp float32) float32 {
	return float32(math.Pow(float64(base), float64(exp)))
}

func log10(v float32) float32 {
	return float32(math.Log10(float64(v)))
}
