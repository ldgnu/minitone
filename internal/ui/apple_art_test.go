package ui

import (
	"strings"
	"testing"
)

// The big player must draw the actual Apple template cover in braille, not only
// the YouTube fixtures.
func TestAppleArtScenario(t *testing.T) {
	m := screenshotModel("apple-art", 100, 28, "terminal")
	if !m.expanded() {
		t.Fatal("apple-art should use the big player")
	}
	out := m.View()
	if !hasBraille(out) {
		t.Fatalf("no braille cover in the big player:\n%s", out)
	}
	if !strings.Contains(out, "Get Lucky") || !strings.Contains(out, "Daft Punk") {
		t.Fatalf("the Apple track is missing from the player:\n%s", out)
	}
}
