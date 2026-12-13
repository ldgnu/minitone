---
name: minitone
description: Use for any task on minitone, the single-binary Go TUI music player in this repo: building or running it, adding or debugging a source (YouTube, Radio Browser, Navidrome/Subsonic, local library, Apple Music), changing the interface (tabs, keymap, footer, player bar, themes), adding screenshot scenarios, or working on the hidden-Chromium Apple Music engine. Read it before designing UI or Apple parity work, because the layout and keymap rules here are enforced by tests.
---

# minitone

A single-binary music TUI in Go: bubbletea v1.3.10 + lipgloss v1.1.0, **no**
`charmbracelet/bubbles` — the input, the lists and every panel are hand-built.
Sources: YouTube (yt-dlp + mpv over IPC), Radio Browser, Navidrome/Subsonic, a
local library, and Apple Music. Apple plays through a hidden Chromium driven
over CDP with MusicKit; it gets AAC 256 because Widevine will not open FairPlay.

Everything a change touches is in `internal/`. See `reference.md` for the
package map, the commands, the timeouts and the recipes.

## Hard rules

Each rule exists because breaking it costs a debugging session, not just style.

1. **Never write to stdout/stderr from a package that runs while the TUI owns
   the terminal.** No `fmt.Print*`, `log.Print*`, `os.Stderr`. Bubble Tea owns
   those streams; a stray line moves the cursor and repaints the frame over
   itself. Diagnostics go through `internal/logfile` to
   `~/.cache/minitone/apple.log` (chromedp is handed these loggers too).
2. **One process owns the Apple profile `~/.config/minitone/apple`.** Two
   Chromium instances on one profile fight over its lock and corrupt the Apple
   session. That is also why the probe needs minitone stopped.
3. **The layout is five zones plus the footer, and `padBlock` keeps it.**
   Header 1 row, tabs 1, filter 1, body whatever is left, player 3 rows (11
   expanded, 2 on a compact terminal), footer 1. Each zone is trimmed to
   exactly its height before they are joined; a zone that grows or shrinks
   moves everything below it.
4. **`TestViewNeverOverflows` is the acceptance criterion for any layout
   change.** It renders every scenario at 8 sizes — 40x12, 50x16, 64x16,
   76x18, 80x24, 100x30, 120x40, 200x50 — and fails if a line is wider than
   the terminal or the frame taller. `--screenshot` output is the evidence;
   the test is the gate.
5. **Every letter goes to the search box.** Letters are text, never commands:
   row actions live on `ctrl+n` (enqueue), `ctrl+d` (remove), `ctrl+o` (album),
   `ctrl+y` (artist), `*` (favourite). `q` quits and `g`/`G` jump to the
   start/end of the list — handled in `handle.go`, not as bindings. `esc`
   leaves the filter. Do not add a bare letter binding.
6. **The footer and `?` are generated from `KeyMap`** (`internal/ui/keys.go`).
   Add the binding there and it appears in the help menu and the hints by
   itself; hardcoding a key string in a view creates a key the help cannot
   explain.
7. **Footer hints are whole units.** A hint either fits or is dropped; never
   truncate one. The footer is the only place the keys are explained, and
   "esc sali" teaches nothing. `maxHints` trims the count, the renderer trims
   the tail.
8. **Colours come from the 7 `Theme` roles** (Primary, Dimmed, Highlight,
   Active, Error, Progress, ProgressBg in `themes.go`; styles in `styles.go`).
   No literal colour in a view. A new theme is a new entry in `themes`, never
   a new field.
9. **Apple search is single-flight with a 4 s ceiling in the JS.** The CDP call
   cannot be cancelled from Go, so the JS races it against a 4 s timeout and
   the client keeps only the newest query. A second unpoliced entry point
   queues 4 s round trips and freezes the state poller with them.

## Commands

```bash
make build        # ./minitone, version stamped through -ldflags
make install      # /usr/bin/minitone
go test ./...     # the gate
./minitone --screenshot <scenario> [w] [h] [theme]
./minitone --list-screenshots
./minitone --apple-login
go run ./cmd/apple-probe -q "daft punk" -groups
```

`VERSION` is hardcoded in the `Makefile` and again as `app.Version` in
`internal/app/app.go`: `--version` lies until both are bumped.

The probe needs minitone stopped — same profile, one owner.

## Before designing

Read `.hermes/plans/ui-redesign.md` for the grid, the keymap contract and the
player bar; read `.hermes/plans/apple-parity.md` for what Apple still owes.
They are the intent; the code is the truth. When they disagree, say so in the
change.

## Where things live

`internal/ui` is the whole interface; `internal/app` wires the UI to every
client; `internal/source/*` are the catalogue clients; `internal/engine/apple`
is the Chromium; `internal/player` is mpv plus the router that picks mpv or
MusicKit. `reference.md` maps the rest and has the recipes for the six changes
you are most likely to make.
