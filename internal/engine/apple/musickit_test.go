package apple

import (
	"strings"
	"testing"
)

// minitone owns the queue and its own auto-advance. If MusicKit also enables
// its infinity autoplay, it appends similar tracks and advances on its own,
// leaving two owners racing for the next track.
func TestMusicKitAutoplayStaysOff(t *testing.T) {
	for name, js := range map[string]string{
		"playItemJS": playItemJS,
		"autoplayJS": autoplayJS,
	} {
		if strings.Contains(js, "autoplayEnabled = true") {
			t.Errorf("%s enables MusicKit autoplay", name)
		}
		if !strings.Contains(js, "autoplayEnabled = false") {
			t.Errorf("%s does not disable MusicKit autoplay", name)
		}
	}
}
