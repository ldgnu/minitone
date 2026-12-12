package eq

import (
	"strings"
	"testing"
)

func TestPresetsAreValid(t *testing.T) {
	if len(Presets) != 12 {
		t.Fatalf("presets = %d, want 12", len(Presets))
	}
	seen := map[string]bool{}
	for _, p := range Presets {
		if p.Name == "" || seen[p.Name] {
			t.Fatalf("bad/duplicate preset %q", p.Name)
		}
		seen[p.Name] = true
		if p.Preamp < MinDB || p.Preamp > MaxDB {
			t.Fatalf("%s preamp %d out of range", p.Name, p.Preamp)
		}
		for i, g := range p.Gains {
			if g < MinDB || g > MaxDB {
				t.Fatalf("%s band %d = %d out of range", p.Name, i, g)
			}
		}
	}
}

func TestNormalize(t *testing.T) {
	s := Normalize("rock", nil, 0)
	if s.Preset != "rock" || s.Gains[0] != 4 || s.Preamp != -3 {
		t.Fatalf("rock = %+v", s)
	}

	bands := make([]float64, BandCount)
	bands[0] = 99
	bands[9] = -99
	s = Normalize("custom", bands, 99)
	if s.Preset != "custom" || s.Gains[0] != 12 || s.Gains[9] != -12 || s.Preamp != 12 {
		t.Fatalf("clamp/custom = %+v", s)
	}

	if got := Normalize("nonsense", nil, 0); got.Preset != "flat" || got.Gains != [BandCount]int{} {
		t.Fatalf("unknown preset = %+v, want flat", got)
	}
	if got := Normalize("custom", nil, 0); got.Preset != "flat" {
		t.Fatalf("custom without bands = %+v, want flat", got)
	}
	if got := Normalize("", bands, 0); got.Preset != "custom" {
		t.Fatalf("bands without a name = %+v, want custom", got)
	}
}

func TestNextWraps(t *testing.T) {
	if got := Next("loudness"); got.Name != "flat" {
		t.Fatalf("next(loudness) = %s", got.Name)
	}
	if got := Next("custom"); got.Name != "flat" {
		t.Fatalf("next(custom) = %s", got.Name)
	}
	if got := Next("flat"); got.Name != "rock" {
		t.Fatalf("next(flat) = %s", got.Name)
	}
}

func TestFilterString(t *testing.T) {
	if got := FilterString([BandCount]int{}, 0); got != "" {
		t.Fatalf("flat filter = %q, want empty", got)
	}

	var gains [BandCount]int
	gains[0] = 1
	gains[9] = -2
	got := FilterString(gains, 0)
	want := "lavfi=[equalizer=f=32:t=q:w=1:g=1,equalizer=f=16000:t=q:w=1:g=-2]"
	if got != want {
		t.Fatalf("filter = %q, want %q", got, want)
	}

	gains = [BandCount]int{}
	gains[5] = 3
	got = FilterString(gains, 2)
	want = "lavfi=[volume=2dB,equalizer=f=1000:t=q:w=1:g=3]"
	if got != want {
		t.Fatalf("filter = %q, want %q", got, want)
	}
	if !strings.Contains(FilterString([BandCount]int{4, 3, 2, 0, -1, -1, 0, 2, 3, 4}, -3), "volume=-3dB") {
		t.Fatal("rock filter lost its preamp")
	}
}
