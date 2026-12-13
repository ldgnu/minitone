package main

import (
	"errors"
	"strings"
	"testing"
)

// TestCtlArgsNoArgs is the regression for "minitone" panicking with
// "index out of range [1] with length 1": the dispatch used to index argv
// unconditionally.
func TestCtlArgsNoArgs(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("ctlArgs(nil) panicked: %v", r)
		}
	}()

	for _, args := range [][]string{nil, {}} {
		got, ok := ctlArgs(args)
		if ok {
			t.Errorf("ctlArgs(%#v) = %#v, true; want false so the player starts", args, got)
		}
		if got != nil {
			t.Errorf("ctlArgs(%#v) returned args %#v; want nil", args, got)
		}
	}
}

func TestCtlArgsDispatch(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want bool
	}{
		{"no args", nil, false},
		{"empty subcommand", []string{""}, false},
		{"unknown subcommand", []string{"frobnicate"}, false},
		{"flag", []string{"--version"}, false},
		{"help", []string{"--help"}, false},
		{"play", []string{"play", "daft punk"}, true},
		{"search", []string{"search", "kavinsky"}, true},
		{"queue", []string{"queue", "nightcall"}, true},
		{"status", []string{"status"}, true},
		{"status --json", []string{"status", "--json"}, true},
		{"next", []string{"next"}, true},
		{"prev", []string{"prev"}, true},
		{"pause", []string{"pause"}, true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ctlArgs(tc.args)
			if ok != tc.want {
				t.Fatalf("ctlArgs(%#v) ok = %v; want %v", tc.args, ok, tc.want)
			}
			if !ok {
				if got != nil {
					t.Fatalf("ctlArgs(%#v) = %#v; want nil when not a control command", tc.args, got)
				}
				return
			}
			if len(got) != len(tc.args) || strings.Join(got, " ") != strings.Join(tc.args, " ") {
				t.Fatalf("ctlArgs(%#v) = %#v; want the same arguments for runControl", tc.args, got)
			}
		})
	}
}

func TestIsCtlCommand(t *testing.T) {
	if isCtlCommand("") {
		t.Error(`isCtlCommand("") = true; want false`)
	}
	for _, cmd := range []string{"play", "search", "queue", "status", "next", "prev", "pause"} {
		if !isCtlCommand(cmd) {
			t.Errorf("isCtlCommand(%q) = false; want true", cmd)
		}
	}
	if isCtlCommand("frobnicate") {
		t.Error(`isCtlCommand("frobnicate") = true; want false`)
	}
}

// TestParseCtlNeverPanics covers the parse side of the same dispatch: no
// arguments and one unknown argument must both come back as usage errors, not
// panics, so runControl can exit 2.
func TestParseCtlNeverPanics(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("parseCtl panicked: %v", r)
		}
	}()

	if _, err := parseCtl(nil); !errors.Is(err, errUsage) {
		t.Errorf("parseCtl(nil) error = %v; want errUsage", err)
	}
	if _, err := parseCtl([]string{"frobnicate"}); !errors.Is(err, errUsage) {
		t.Errorf("parseCtl(unknown) error = %v; want errUsage", err)
	}
	if _, err := parseCtl([]string{"play"}); !errors.Is(err, errUsage) {
		t.Errorf("parseCtl(play with no text) error = %v; want errUsage", err)
	}

	req, err := parseCtl([]string{"play", "daft", "punk"})
	if err != nil {
		t.Fatalf("parseCtl(play daft punk): %v", err)
	}
	if req.Cmd != "play" || req.Query != "daft punk" {
		t.Errorf("parseCtl(play daft punk) = %+v; want play \"daft punk\"", req)
	}
}
