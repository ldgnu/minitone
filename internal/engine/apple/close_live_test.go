package apple

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// TestLiveCloseLatency measures a real Chromium shutdown through the same
// helper the engine uses. It is opt-in because it launches a browser; the
// default suite covers the order and the timeout with fakes.
//
//	MINITONE_LIVE_CLOSE=1 go test ./internal/engine/apple -run TestLiveCloseLatency -v
func TestLiveCloseLatency(t *testing.T) {
	if os.Getenv("MINITONE_LIVE_CLOSE") == "" {
		t.Skip("set MINITONE_LIVE_CLOSE=1 to launch a real browser")
	}

	opts := []chromedp.ExecAllocatorOption{
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.UserDataDir(t.TempDir()),
		chromedp.Flag("headless", "new"),
		chromedp.Flag("class", browserAppID),
	}
	if p := browserPath(); p != "" {
		opts = append(opts, chromedp.ExecPath(p))
	}
	actx, acancel := chromedp.NewExecAllocator(context.Background(), opts...)
	defer acancel()
	ctx, ccancel := chromedp.NewContext(actx)
	defer ccancel()
	if err := chromedp.Run(ctx, chromedp.Navigate("about:blank")); err != nil {
		t.Fatalf("launch: %v", err)
	}

	start := time.Now()
	closeThenKill(
		func() error {
			tctx, cancel := context.WithTimeout(ctx, browserCloseTimeout)
			defer cancel()
			return chromedp.Cancel(tctx)
		},
		func() error {
			if c := chromedp.FromContext(ctx); c != nil && c.Browser != nil {
				if p := c.Browser.Process(); p != nil {
					return p.Kill()
				}
			}
			return nil
		},
		browserCloseTimeout,
	)
	elapsed := time.Since(start)
	t.Logf("browser close took %v", elapsed)
	if elapsed > browserCloseTimeout+time.Second {
		t.Fatalf("close took %v, over the %v budget", elapsed, browserCloseTimeout)
	}
}
