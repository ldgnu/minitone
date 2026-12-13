package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// The 100-track queue plus the expanded player is the layout Javi reported as
// broken. It must stay on its own rows at both target sizes.
func TestQueue100WithBigPlayerFits(t *testing.T) {
	for _, h := range []int{28, 40} {
		out := Screenshot("queue-100", 100, h, "terminal")
		lines := strings.Split(out, "\n")
		if len(lines) != h {
			t.Fatalf("%dx%d rendered %d lines", 100, h, len(lines))
		}
		for i, line := range lines {
			if got := lipgloss.Width(line); got > 100 {
				t.Fatalf("%dx%d line %d is %d cells: %q", 100, h, i+1, got, line)
			}
		}
		if !strings.Contains(out, "Cola · 100 temas") {
			t.Fatalf("%dx%d lost the queue header:\n%s", 100, h, out)
		}
		if !strings.Contains(out, "Teardrop") {
			t.Fatalf("%dx%d lost the player:\n%s", 100, h, out)
		}
	}
}
