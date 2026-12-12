package app

import (
	"testing"

	"github.com/ldgnu/minitone/internal/source/apple"
)

// When the browser dies the source must stop pretending it is connected, so
// the UI's appleOK flips and the reconnect action becomes meaningful.
func TestAppleClientLostMarksDisconnected(t *testing.T) {
	a := &appleSource{}
	c := &apple.Client{}
	a.client = c

	a.clientLost(c)
	if a.Connected() {
		t.Fatal("clientLost left the source connected")
	}
	if a.lastErr == nil {
		t.Fatal("clientLost did not keep a reason for the next command")
	}

	// A late callback from a superseded client must not disconnect the new one.
	newer := &apple.Client{}
	a.client = newer
	a.clientLost(c)
	if !a.Connected() {
		t.Fatal("a stale callback disconnected the current client")
	}
}
