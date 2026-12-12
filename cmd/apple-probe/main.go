// Command apple-probe answers one question from the shell: does the Apple
// Music engine connect, and does the catalogue answer? It exists because the
// TUI cannot be driven from a script, and "search returns nothing" has three
// very different causes (no browser, no session, no results).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ldgnu/minitone/internal/config"
	"github.com/ldgnu/minitone/internal/models"
	"github.com/ldgnu/minitone/internal/source/apple"
)

func main() {
	term := flag.String("q", "daft punk", "search term")
	dir := flag.String("profile", "", "chromium profile dir (default: config)")
	st := flag.Bool("state", false, "only print player state")
	groups := flag.Bool("groups", false, "print every shelf")
	playlists := flag.Bool("playlists", false, "print the account's library playlists (no term)")
	coll := flag.String("collection", "", "album:<id> or playlist:<id> to list")
	play := flag.String("play", "", "play this catalogue id, then watch the state")
	flag.Parse()

	cfg := config.Load()
	profile := cfg.AppleProfile
	if *dir != "" {
		profile = *dir
	}
	fmt.Fprintf(os.Stderr, "profile: %s\n", profile)

	c, err := apple.New(profile, func(m string) { fmt.Fprintf(os.Stderr, "  %s\n", m) })
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect: %v\n", err)
		os.Exit(1)
	}
	defer c.Close()

	time.Sleep(1500 * time.Millisecond)
	s := c.Snapshot()
	fmt.Printf("authed=%v playing=%v now=%q/%q vol=%d\n", s.Authed, s.Playing, s.Title, s.Artist, s.Volume)
	if *st {
		return
	}

	if *playlists {
		// No term means the account's own library, not a catalogue search.
		g, err := c.GroupsContext(context.Background(), "")
		fmt.Printf("library playlists: %d err=%v\n", len(g.Playlists), err)
		for i, s := range g.Playlists {
			if i >= 100 {
				break
			}
			fmt.Printf("  %2d. %-40.40s tracks=%d id=%s\n", i+1, s.Title, s.TrackCount, s.SourceID)
		}
		return
	}

	if *groups {
		g, err := c.GroupsContext(context.Background(), *term)
		if err != nil {
			fmt.Printf("groups err: %v\n", err)
		}
		show := func(name string, songs []models.Song) {
			fmt.Printf("%-10s %d\n", name, len(songs))
			for i, s := range songs {
				if i >= 3 {
					break
				}
				fmt.Printf("   %-11s %-30.30s %-25.25s id=%s\n", s.Kind, s.Title, s.Artist, s.SourceID)
			}
		}
		show("songs", g.Songs)
		show("albums", g.Albums)
		show("playlists", g.Playlists)
		show("artists", g.Artists)
		show("liked", g.Liked)
		show("new", g.New)
		return
	}

	if *coll != "" {
		kind, id, ok := strings.Cut(*coll, ":")
		if !ok {
			fmt.Fprintln(os.Stderr, "want album:<id> or playlist:<id>")
			os.Exit(2)
		}
		tracks, err := c.Collection(context.Background(), kind, id)
		fmt.Printf("collection %s %s: %d tracks err=%v\n", kind, id, len(tracks), err)
		for i, t := range tracks {
			if i >= 6 {
				break
			}
			fmt.Printf("  %d. %s — %s [%s]\n", i+1, t.Title, t.Artist, t.Album)
		}
		return
	}

	if *play != "" {
		if err := c.Play(models.Song{Source: models.SourceApple, SourceID: *play, Kind: "song"}); err != nil {
			fmt.Fprintf(os.Stderr, "play: %v\n", err)
			os.Exit(1)
		}
		for i := 0; i < 8; i++ {
			time.Sleep(1500 * time.Millisecond)
			s := c.Snapshot()
			fmt.Printf("t+%ds playing=%v %.1fs/%.0fs %q — %q vol=%d\n",
				(i+1)*3/2, s.Playing, s.Elapsed, s.Duration, s.Title, s.Artist, s.Volume)
		}
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	songs, err := c.SearchContext(ctx, *term, 5)
	fmt.Printf("search %q: %d songs, err=%v\n", *term, len(songs), err)
	for i, sg := range songs {
		fmt.Printf("  %d. %s — %s [%s] %ds %s\n", i+1, sg.Title, sg.Artist, sg.Album, sg.Duration, sg.SourceID)
		if i >= 4 {
			break
		}
	}
}
