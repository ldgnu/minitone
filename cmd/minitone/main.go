package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ldgnu/minitone/internal/app"
	"github.com/ldgnu/minitone/internal/config"
	"github.com/ldgnu/minitone/internal/source/apple"
	"github.com/ldgnu/minitone/internal/ui"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "-v", "--version", "version":
			fmt.Printf("minitone %s\n", app.Version)
			return
		case "--import-playlist":
			// minitone --import-playlist <youtube-playlist-URL> [name]
			if len(os.Args) < 3 {
				fmt.Fprintln(os.Stderr, "usage: minitone --import-playlist <youtube-playlist-URL> [name]")
				os.Exit(2)
			}
			app.ImportPlaylist(os.Args[2], joinArgs(os.Args[3:]))
			return
		case "--apple-login":
			// Connects the hidden browser. If there is no session yet, Connect
			// opens a visible music.apple.com window and waits for the sign-in,
			// so this is the one-time setup step for the Apple Music source.
			cfg := config.Load()
			fmt.Fprintln(os.Stderr, "minitone: connecting Apple Music…")
			c, err := apple.New(cfg.AppleProfile, func(msg string) {
				fmt.Fprintf(os.Stderr, "minitone: %s\n", msg)
			})
			if err != nil {
				fmt.Fprintf(os.Stderr, "minitone: apple music: %v\n", err)
				os.Exit(1)
			}
			// The poller publishes its first snapshot one tick after New returns,
			// so reading Snapshot right away sees the zero value and would call a
			// perfectly valid session broken. Wait for that tick, bounded: the
			// browser may never answer, and this flag is not allowed to hang.
			wctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			first := c.WaitFirst(wctx)
			cancel()
			st := c.Snapshot()
			if !first || !st.Authed {
				fmt.Fprintln(os.Stderr, "minitone: the session did not stick — run it again")
				c.Close()
				os.Exit(1)
			}
			fmt.Fprintln(os.Stderr, "minitone: Apple Music connected")
			c.Close()
			return
		case "--screenshot":
			// --screenshot <scenario> [w] [h] [theme]
			scenario := "welcome"
			w, h := 100, 28
			theme := "tokyonight"
			if len(os.Args) > 2 {
				scenario = os.Args[2]
			}
			if !slices.Contains(ui.Scenarios, scenario) {
				fmt.Fprintf(os.Stderr, "minitone: unknown scenario %q\nknown: %s\n",
					scenario, strings.Join(ui.Scenarios, ", "))
				os.Exit(2)
			}
			if len(os.Args) > 3 {
				if v, err := strconv.Atoi(os.Args[3]); err == nil {
					w = v
				}
			}
			if len(os.Args) > 4 {
				if v, err := strconv.Atoi(os.Args[4]); err == nil {
					h = v
				}
			}
			if len(os.Args) > 5 {
				theme = os.Args[5]
			}
			fmt.Print(ui.Screenshot(scenario, w, h, theme))
			return
		case "--list-screenshots":
			for _, s := range ui.Scenarios {
				fmt.Println(s)
			}
			return
		case "-h", "--help", "help":
			fmt.Print(`minitone — TUI music player

Usage:
  minitone                    start the player
  minitone play <search>      play the best match in the running instance
  minitone search <search>    print what the running instance finds
  minitone queue <search>     append the best match to its queue
  minitone status [--json]    show what it is playing
  minitone next · prev · pause
  minitone --apple-login      connect Apple Music (opens a sign-in window)
  minitone --import-playlist <youtube-URL> [name]
  minitone --version · --help
  minitone --screenshot <scenario> [w] [h] [theme]

Sources: YouTube, Radio Browser, Navidrome, Apple Music, local library,
         favorites, history, playlists.

One pane, tabs on top:
  1 Todo        2 Songs       3 Albums    4 Artists   5 Playlists
  6 Liked       7 Nuevo       8 Cola      9 Favs      0 Hist

Move     j k ↑ ↓        Open/play  enter        Back  esc
Tabs     tab / 1-0
Filter   / or just type anything
Play     space x c (pause) · z b (prev/next) · v (stop)
Volume   + -  ·  seek ← →

The filter is the only mode: typing always goes to it, esc takes the caret
out. Nothing useful is hidden behind a chord; ? lists everything.

Config: ~/.config/minitone/config.json
Data:   ~/.config/minitone/{favorites,history,playlists}.json
Apple:  ~/.config/minitone/apple (its own Chromium profile)

Requires: mpv, yt-dlp (for YouTube); Apple Music needs a subscription and
          a Chromium-family browser (google-chrome-stable, chromium, brave).
`)
			return
		}
	}

	// Control subcommands talk to an already-running instance over its Unix
	// socket; they never start the TUI. With no subcommand at all this hands
	// back false and the player starts.
	if args, ok := ctlArgs(os.Args[1:]); ok {
		os.Exit(runControl(args))
	}

	a := app.New()
	if err := a.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "minitone: %v\n", err)
		os.Exit(1)
	}
}

func joinArgs(args []string) string {
	return strings.Join(args, " ")
}

// ctlArgs reports whether args (argv without the program name) names a control
// subcommand, and returns the arguments runControl should see when it does.
// It never touches argv[0], so an empty argv is simply "start the player".
func ctlArgs(args []string) ([]string, bool) {
	if len(args) == 0 || !isCtlCommand(args[0]) {
		return nil, false
	}
	return args, true
}
