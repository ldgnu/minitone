package apple

import (
	"errors"
	"testing"
	"time"
)

// The graceful close runs first; the kill is only the fallback.
func TestCloseThenKillOrder(t *testing.T) {
	var order []string
	closeThenKill(
		func() error { order = append(order, "close"); return errors.New("close refused") },
		func() error { order = append(order, "kill"); return nil },
		time.Second,
	)
	if len(order) != 2 || order[0] != "close" || order[1] != "kill" {
		t.Fatalf("order = %v, want close then kill", order)
	}
}

func TestCloseThenKillGracefulSkipsKill(t *testing.T) {
	var order []string
	closeThenKill(
		func() error { order = append(order, "close"); return nil },
		func() error { order = append(order, "kill"); return nil },
		time.Second,
	)
	if len(order) != 1 || order[0] != "close" {
		t.Fatalf("order = %v, want only close", order)
	}
}

// A close that does not finish is bounded by the timeout, then killed.
func TestCloseThenKillRespectsTimeout(t *testing.T) {
	var order []string
	start := time.Now()
	closeThenKill(
		func() error { order = append(order, "close"); time.Sleep(2 * time.Second); return nil },
		func() error { order = append(order, "kill"); return nil },
		50*time.Millisecond,
	)
	elapsed := time.Since(start)
	if elapsed > 500*time.Millisecond {
		t.Fatalf("close took %v, want under the timeout", elapsed)
	}
	if len(order) != 2 || order[0] != "close" || order[1] != "kill" {
		t.Fatalf("order = %v, want close then kill", order)
	}
}
