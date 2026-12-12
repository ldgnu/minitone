package ui

import (
	"strings"
	"testing"

	"github.com/ldgnu/minitone/internal/models"
)

func TestQualityStringPerSource(t *testing.T) {
	cases := []struct {
		name string
		song models.Song
		want string
	}{
		{"apple", models.Song{Source: models.SourceApple, Format: "aac", Bitrate: 256}, "aac 256k"},
		{"youtube", models.Song{Source: models.SourceYouTube, Format: "opus", Bitrate: 130}, "opus 130k"},
		{"radio", models.Song{Source: models.SourceRadio, Format: "mp3", Bitrate: 128}, "mp3 128k"},
		{"local", models.Song{Source: models.SourceLocal, Format: "flac"}, "flac"},
		{"unknown", models.Song{Source: models.SourceLocal}, ""},
	}
	for _, tc := range cases {
		if got := qualityString(tc.song); got != tc.want {
			t.Fatalf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// A quality string that does not fit is dropped whole; it never pushes the
// compact player past the terminal width.
func TestCompactQualityDropsWhole(t *testing.T) {
	m := newTestModel(t, 40, 14)
	m.lastSong = models.Song{
		ID: "yt:x", Source: models.SourceYouTube, Title: "Long",
		Format: "averylongcodecname", Bitrate: 999,
	}
	m.queue.Add(m.lastSong)
	m.queue.SetCursor(0)
	out := m.View()
	for i, line := range strings.Split(out, "\n") {
		if len([]rune(line)) > 40 {
			t.Fatalf("line %d overflows: %q", i+1, line)
		}
	}
	lines := strings.Split(out, "\n")
	player := lines[len(lines)-3] + "\n" + lines[len(lines)-2]
	if strings.Contains(player, "averylongcodecname") {
		t.Fatalf("the oversized quality was cut instead of dropped: %q", player)
	}
}
