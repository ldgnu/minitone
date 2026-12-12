package apple

// Wayland forbids clients from positioning their own windows, and the CDP
// offscreen/minimize strategy cannot hide the browser there. Sway can: moving
// the window to the scratchpad removes it from every output while the page
// keeps running (occlusion throttling is disabled at launch). The window is
// selected by app_id, so Chromium is launched with --class=minitone-apple.

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"
)

var swaymsgRun = func(ctx context.Context, args ...string) error {
	return exec.CommandContext(ctx, "swaymsg", args...).Run()
}

var swaymsgOutput = func(ctx context.Context, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, "swaymsg", args...).Output()
}

var swaymsgAvailable = func() bool {
	_, err := exec.LookPath("swaymsg")
	return err == nil
}

type swayWindowController struct{}

// swayNode is the subset of `swaymsg -t get_tree` the parking check needs.
type swayNode struct {
	Name          string     `json:"name"`
	AppID         string     `json:"app_id"`
	Type          string     `json:"type"`
	Visible       bool       `json:"visible"`
	Nodes         []swayNode `json:"nodes"`
	FloatingNodes []swayNode `json:"floating_nodes"`
}

// hide moves the browser to the scratchpad and verifies it by reading the
// tree, not by trusting swaymsg's exit code: the selector can match nothing
// while the window is still mapping, and a command that did nothing still
// exits 0. If placement cannot be read, the error is returned instead of
// claiming success.
func (s swayWindowController) hide(ctx context.Context) error {
	selector := fmt.Sprintf(`[app_id=%q]`, browserAppID)
	var last error
	for {
		if err := swaymsgRun(ctx, "-t", "command", selector+" move scratchpad"); err != nil {
			last = fmt.Errorf("swaymsg move scratchpad: %w", err)
		}

		ok, err := s.parked(ctx)
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		last = fmt.Errorf("browser window with app_id %q is still visible", browserAppID)

		select {
		case <-ctx.Done():
			return fmt.Errorf("parking browser window: %w (last error: %v)", ctx.Err(), last)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// parked reports whether every window with our app_id is out of the visible
// tree (under __i3_scratch and not marked visible). found=false means the
// window has not been mapped yet, which is a retry, not a failure.
func (s swayWindowController) parked(ctx context.Context) (bool, error) {
	out, err := swaymsgOutput(ctx, "-t", "get_tree")
	if err != nil {
		return false, fmt.Errorf("reading sway tree: %w", err)
	}
	var root swayNode
	if err := json.Unmarshal(out, &root); err != nil {
		return false, fmt.Errorf("decoding sway tree: %w", err)
	}

	found, visible := false, false
	var walk func(swayNode, bool)
	walk = func(n swayNode, inScratch bool) {
		if n.Name == "__i3_scratch" {
			inScratch = true
		}
		if n.AppID == browserAppID {
			found = true
			if !inScratch && n.Visible {
				visible = true
			}
		}
		for _, c := range n.Nodes {
			walk(c, inScratch)
		}
		for _, c := range n.FloatingNodes {
			walk(c, inScratch)
		}
	}
	walk(root, false)
	if !found {
		return false, nil
	}
	return !visible, nil
}

func (s swayWindowController) parkOffscreen(ctx context.Context) error { return s.hide(ctx) }
func (s swayWindowController) minimize(ctx context.Context) error      { return s.hide(ctx) }

// ponytail: like Hyprland, no bring-back — a scratchpad window keeps rendering,
// so playback starts fine parked. Add a move-to-workspace recovery if hidden
// audio ever stalls.
func (s swayWindowController) ensurePlayable(context.Context) error { return nil }
