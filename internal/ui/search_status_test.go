package ui

import (
	"strings"
	"testing"
)

// While the fan-out runs, the counter names each source with its live state:
// searching, answered with a count, or failed.
func TestSearchCounterShowsPerSourceState(t *testing.T) {
	m := screenshotModel("searching", 100, 28, "terminal")
	got := plain(m.searchCounter())
	for _, want := range []string{"apple ⋯", "youtube ✓ 4", "radio ✕"} {
		if !strings.Contains(got, want) {
			t.Fatalf("counter %q missing %q", got, want)
		}
	}
	if strings.Contains(got, "resultado") {
		t.Fatalf("a running search must not show the final summary: %q", got)
	}
}

// Once every source has answered, the one-line summary replaces the states.
func TestSearchCounterCollapsesToSummary(t *testing.T) {
	m := screenshotModel("searching", 100, 28, "terminal")
	m.search.running = false
	m.search.pending = map[string]bool{}
	m.search.failures = map[string]error{}

	got := plain(m.searchCounter())
	if !strings.Contains(got, "4 resultados · 1 fuente") {
		t.Fatalf("summary = %q", got)
	}
	if strings.Contains(got, "⋯") || strings.Contains(got, "✓") {
		t.Fatalf("the summary must not keep per-source symbols: %q", got)
	}
}

// The status line is rendered in the filter row, not only computed.
func TestSearchingScenarioShowsSourceStates(t *testing.T) {
	out := plain(Screenshot("searching", 100, 28, "terminal"))
	for _, want := range []string{"apple ⋯", "youtube ✓ 4", "radio ✕"} {
		if !strings.Contains(out, want) {
			t.Fatalf("searching screenshot missing %q:\n%s", want, out)
		}
	}
}
