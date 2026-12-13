package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ldgnu/minitone/internal/ctl"
)

// Exit codes for the control subcommands. 1 says the command failed or there
// is nothing to talk to; 2 is reserved for arguments that make no sense, so a
// script can tell "minitone is not running" from "you typed it wrong".
const (
	exitOK      = 0
	exitFailure = 1
	exitUsage   = 2
)

// errUsage marks an argument error. main turns it into exit 2.
var errUsage = errors.New("invalid arguments")

func usageErrorf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errUsage, fmt.Sprintf(format, args...))
}

// isCtlCommand reports whether argv[1] names one of the socket commands.
func isCtlCommand(arg string) bool {
	switch arg {
	case "play", "search", "queue", "status", "next", "prev", "pause":
		return true
	}
	return false
}

// parseCtl turns the arguments *after* the subcommand into a request.
//
// "--json" is accepted anywhere and only changes how this side prints; the
// socket protocol is JSON either way.
func parseCtl(args []string) (ctl.Request, error) {
	if len(args) == 0 {
		return ctl.Request{}, usageErrorf("missing command")
	}

	cmd := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]

	req := ctl.Request{Cmd: cmd}
	var words []string
	for _, a := range rest {
		switch a {
		case "--json", "-json":
			req.JSON = true
			continue
		}
		words = append(words, a)
	}

	switch cmd {
	case "play", "search", "queue":
		req.Query = strings.TrimSpace(strings.Join(words, " "))
		if req.Query == "" {
			return ctl.Request{}, usageErrorf("%s needs a search text", cmd)
		}
	case "status", "next", "prev", "pause":
		if len(words) > 0 {
			return ctl.Request{}, usageErrorf("%s takes no arguments (got %q)", cmd, strings.Join(words, " "))
		}
	default:
		return ctl.Request{}, usageErrorf("unknown command %q (known: %s)", cmd, strings.Join(ctl.Commands, ", "))
	}

	return req, nil
}

// runControl is the whole CLI side of the socket: parse, connect, ask, print.
// The returned value is the process exit code.
func runControl(args []string) int {
	req, err := parseCtl(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "minitone: %v\n", err)
		fmt.Fprintf(os.Stderr, "usage: minitone {%s} [search text]\n", strings.Join(ctl.Commands, "|"))
		return exitUsage
	}

	client, err := ctl.Dial()
	if err != nil {
		fmt.Fprintf(os.Stderr, "minitone: %v\n", err)
		fmt.Fprintln(os.Stderr, "start minitone first, then run this again")
		return exitFailure
	}
	// Give the round trip the same budget the server allows itself, plus one
	// second for the answer to travel back.
	client.Timeout = ctl.Timeout(req.Cmd) + time.Second

	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "minitone: %v\n", err)
		if errors.Is(err, ctl.ErrNoInstance) {
			fmt.Fprintln(os.Stderr, "start minitone first, then run this again")
		}
		return exitFailure
	}

	if req.JSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(resp)
		if !resp.OK {
			return exitFailure
		}
		return exitOK
	}

	if !resp.OK {
		fmt.Fprintf(os.Stderr, "minitone: %s\n", resp.Error)
		return exitFailure
	}

	printCtlResponse(req, resp)
	return exitOK
}

func printCtlResponse(req ctl.Request, resp ctl.Response) {
	switch req.Cmd {
	case "status":
		if resp.Status == nil {
			fmt.Println("minitone is running but reports no state")
			return
		}
		printStatus(*resp.Status)
	case "search":
		if len(resp.Results) == 0 {
			fmt.Println(resp.Message)
			return
		}
		fmt.Println(resp.Message)
		for i, t := range resp.Results {
			fmt.Printf("%2d. %s\n", i+1, trackLine(t))
		}
	default:
		if resp.Message != "" {
			fmt.Println(resp.Message)
			return
		}
		if resp.Track != nil {
			fmt.Println(trackLine(*resp.Track))
		}
	}
}

func trackLine(t ctl.Track) string {
	line := t.DisplayTitle()
	if t.Artist != "" {
		line += " — " + t.Artist
	}
	if t.Source != "" {
		line += "  [" + string(t.Source) + "]"
	}
	return line
}

func printStatus(st ctl.Status) {
	title := st.Title
	if title == "" {
		title = "nothing playing"
	}
	state := st.State
	if state == "" {
		state = "stopped"
	}
	fmt.Printf("%s · %s\n", state, title)
	if st.Artist != "" || st.Album != "" {
		fmt.Printf("  %s\n", strings.TrimSpace(st.Artist+" · "+st.Album))
	}
	line := []string{}
	if st.Duration > 0 {
		line = append(line, fmt.Sprintf("%s / %s", clock(st.Elapsed), clock(st.Duration)))
	}
	if st.Source != "" {
		line = append(line, "source "+st.Source)
	}
	line = append(line, fmt.Sprintf("volume %d%%", st.Volume))
	line = append(line, fmt.Sprintf("queue %d/%d", st.QueuePos+1, st.QueueLen))
	if st.AppleConnected {
		line = append(line, "apple connected")
	}
	fmt.Printf("  %s\n", strings.Join(line, " · "))
}

// clock formats seconds as m:ss, the same shape the player bar uses.
func clock(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	total := int(sec)
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}
