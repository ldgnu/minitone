package apple

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

var _ windowController = swayWindowController{}

func TestWindowControllerSelection(t *testing.T) {
	oldSway, oldHypr := swaymsgAvailable, hyprctlAvailable
	defer func() { swaymsgAvailable, hyprctlAvailable = oldSway, oldHypr }()

	swaymsgAvailable = func() bool { return true }
	hyprctlAvailable = func() bool { return false }
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	t.Setenv("SWAYSOCK", "/run/user/1/sway-ipc.sock")
	if _, ok := newWindowController(42).(swayWindowController); !ok {
		t.Fatalf("sway session picked %T", newWindowController(42))
	}

	// A swaymsg binary outside a sway session must not take over.
	t.Setenv("SWAYSOCK", "")
	if _, ok := newWindowController(42).(cdpWindowController); !ok {
		t.Fatalf("no session picked %T", newWindowController(42))
	}

	// Hyprland wins when its signature is present, even with swaymsg around.
	t.Setenv("SWAYSOCK", "/run/user/1/sway-ipc.sock")
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "hypr-sig")
	hyprctlAvailable = func() bool { return true }
	if _, ok := newWindowController(42).(hyprlandWindowController); !ok {
		t.Fatalf("hyprland session picked %T", newWindowController(42))
	}

	// No pid means no browser yet: keep the CDP controller.
	if _, ok := newWindowController(0).(cdpWindowController); !ok {
		t.Fatalf("pid 0 picked %T", newWindowController(0))
	}
}

func TestSwayHideMovesAndVerifies(t *testing.T) {
	oldRun, oldOut := swaymsgRun, swaymsgOutput
	defer func() { swaymsgRun, swaymsgOutput = oldRun, oldOut }()

	var cmds [][]string
	swaymsgRun = func(_ context.Context, args ...string) error {
		cmds = append(cmds, args)
		return nil
	}
	visible := `{"name":"root","type":"root","nodes":[{"name":"1","type":"workspace","nodes":[{"name":"music","app_id":"minitone-apple","type":"con","visible":true}]}]}`
	hidden := `{"name":"root","type":"root","nodes":[{"name":"__i3","type":"output","nodes":[{"name":"__i3_scratch","type":"workspace","floating_nodes":[{"name":"music","app_id":"minitone-apple","type":"floating_con","visible":false}]}]}]}`
	calls := 0
	swaymsgOutput = func(_ context.Context, args ...string) ([]byte, error) {
		if len(args) == 0 || args[len(args)-1] != "get_tree" {
			t.Fatalf("parked read %v, want get_tree", args)
		}
		calls++
		if calls == 1 {
			return []byte(visible), nil
		}
		return []byte(hidden), nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := (swayWindowController{}).hide(ctx); err != nil {
		t.Fatalf("hide: %v", err)
	}
	if len(cmds) == 0 || !strings.Contains(strings.Join(cmds[0], " "), "move scratchpad") {
		t.Fatalf("commands %v do not move to the scratchpad", cmds)
	}
	if !strings.Contains(strings.Join(cmds[0], " "), `app_id="minitone-apple"`) {
		t.Fatalf("command does not select by app_id: %v", cmds[0])
	}
	if calls < 2 {
		t.Fatalf("hide returned before verifying the tree twice (calls=%d)", calls)
	}
}

func TestSwayHideRefusesUnverifiableTree(t *testing.T) {
	oldOut := swaymsgOutput
	defer func() { swaymsgOutput = oldOut }()
	swaymsgOutput = func(context.Context, ...string) ([]byte, error) {
		return nil, errors.New("no sway ipc")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := (swayWindowController{}).hide(ctx)
	if err == nil || !strings.Contains(err.Error(), "reading sway tree") {
		t.Fatalf("hide should return the verification error, got %v", err)
	}
}

func TestSwayHideTimesOutWhileVisible(t *testing.T) {
	oldRun, oldOut := swaymsgRun, swaymsgOutput
	defer func() { swaymsgRun, swaymsgOutput = oldRun, oldOut }()
	swaymsgRun = func(context.Context, ...string) error { return nil }
	visible := `{"name":"root","type":"root","nodes":[{"name":"1","type":"workspace","nodes":[{"name":"music","app_id":"minitone-apple","type":"con","visible":true}]}]}`
	swaymsgOutput = func(context.Context, ...string) ([]byte, error) { return []byte(visible), nil }

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	err := (swayWindowController{}).hide(ctx)
	if err == nil || !strings.Contains(err.Error(), "still visible") {
		t.Fatalf("hide should fail while the window stays visible, got %v", err)
	}
}
