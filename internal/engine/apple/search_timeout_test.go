package apple

import (
	"strings"
	"testing"
)

// The search snippet must release the CDP mutex after ~4s instead of waiting
// for the search manager's 12s timeout.
func TestSearchJSHasTimeout(t *testing.T) {
	for _, want := range []string{"Promise.race", "4000", "Apple search timed out after 4s"} {
		if !strings.Contains(searchJS, want) {
			t.Fatalf("searchJS missing %q", want)
		}
	}
}
