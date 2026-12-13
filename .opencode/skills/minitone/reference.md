# minitone reference

## Package map

| Path | Owns |
|---|---|
| `cmd/minitone` | Flags, `--screenshot` rendering, `--apple-login`, `--import-playlist`. |
| `cmd/apple-probe` | One-shot Apple check from the shell, without the TUI. |
| `cmd/spectrum-probe` | One-shot audio-capture check. |
| `internal/app` | Wiring: config, player + router, search manager, every source, MPRIS, the lazy Apple source, `ui.Deps`. `app.go`, `apple.go`, `import.go`. |
| `internal/ui` | The whole interface: `Model`, `View`, `keys.go`, `tabs.go`, `panels.go`, `player_view.go`, `screenshot.go`, `themes.go`/`styles.go`. |
| `internal/engine/apple` | Chromium over CDP and the MusicKit JS snippets (`musickit.go`); window launch/park per compositor. |
| `internal/source/apple` | `Client` over the engine: state poller, caches, single-flight search, Track→Song mapping. |
| `internal/source/{youtube,radio,library,navidrome}` | The other catalogue clients. |
| `internal/search` | Fan-out manager (debounce, per-query timeout), `Searcher`, fuzzy match. |
| `internal/player` | mpv process, `Controller` interface, `Router` (mpv or Apple), EQ application. |
| `internal/queue` | Queue, shuffle, repeat. |
| `internal/store` | Favourites, history, playlists, saved session. |
| `internal/config` | `~/.config/minitone/config.json`, `PatchFile`, debounce, `AppleProfile`. |
| `internal/models` | `Song`, `SourceType`, sanitising. |
| `internal/subsonic` | Subsonic API client (Navidrome). |
| `internal/eq` | 10-band EQ settings and the mpv filter string. |
| `internal/spectrum` | PulseAudio capture behind the expanded player's bars. |
| `internal/mpris`, `internal/events` | D-Bus service and the internal bus. |
| `internal/discover` | Seeded playlists from taste genres/artists. |
| `internal/logfile` | `~/.cache/minitone/apple.log`; the only allowed sink. |
| `internal/utils` | Duration formatting. |

## Commands

```bash
make build          # ./minitone (GOFLAGS -trimpath, LDFLAGS -X ...Version)
make install        # PREFIX=/usr, BINDIR=/usr/bin
make test           # go test -count=1 ./...
make test-race      # go test -race ./...
make test-short     # go test -short ./...
make vet            # go vet ./...
make fmt            # gofmt ./cmd ./internal
make screenshot SCENARIO=playing W=100 H=28 THEME=tokyonight
make package        # tarball + deb into dist/
```

Binary flags (`cmd/minitone/main.go`):

```text
minitone                                  # the TUI
minitone --screenshot <scenario> [w] [h] [theme]   # default: welcome 100 28 tokyonight
minitone --list-screenshots               # prints ui.Scenarios
minitone --apple-login                    # one-time Apple sign-in
minitone --import-playlist <url> [name]
minitone -v | --version | --help
```

Probe (`cmd/apple-probe`), needs minitone stopped:

```bash
go run ./cmd/apple-probe -q "daft punk"            # songs only
go run ./cmd/apple-probe -q "m83" -groups          # songs/albums/playlists/artists/liked/new
go run ./cmd/apple-probe -playlists                # the account's own library playlists
go run ./cmd/apple-probe -collection album:1440833098
go run ./cmd/apple-probe -collection playlist:p.123
go run ./cmd/apple-probe -state                    # authed/playing/title/volume
go run ./cmd/apple-probe -play <catalogue-id>      # play, then watch state
```

`-profile` overrides the Chromium profile directory.

## Timeouts and budgets

| Budget | Where | Why |
|---|---|---|
| 4 s | `searchJS` in `internal/engine/apple/musickit.go` | The CDP call is not cancellable; the race releases the engine mutex instead of holding it. |
| 12 s | `searchTimeout` in `internal/search/manager.go` | Ceiling for one query's fan-out. |
| 25 s | `appleFetchTimeout` in `internal/ui/apple.go` | One shelf refresh; CDP is slow, hung must not be. |
| 30 s | `appleConnectTimeout` in `internal/app/app.go` | First Apple use starts Chromium; the search box must not hang forever. |
| 700 ms | `pollEvery` in `internal/source/apple/client.go` | One full `State()` per tick; a smooth bar vs. a free command queue. |
| 5 min / 30 s | `groupsTTL` / `groupsErrTTL` | Account-wide lists and their failures, cached. |

## Version

`VERSION := 0.4.0` in the `Makefile` and `var Version = "0.4.0"` in
`internal/app/app.go`. Bump both or `--version` lies.

## Screenshot scenarios (30, `ui.Scenarios`)

```text
welcome  welcome-playing  search  playing  queue  favorites  history
library  playlists  details  help  video  searching  error  noresults
confirm  compact  narrow  bigplayer  bigplayer-collapsed  apple
apple-playlists  jump-album  jump-artist  apple-art  covers  fuentes
eq  queue-100  album-open
```

`compact` forces 64x16 and `narrow` 40x14 — they only shrink the requested
box, never grow it. `TestViewNeverOverflows` renders all of them at the 8
sizes, so a new scenario is covered automatically.

## Recipes

### Add a source

1. `internal/source/<name>/client.go` with `SearchContext(ctx, query, limit)`
   returning `[]models.Song`; mirror `radio` or `library`.
2. A `models.SourceType` constant and a `search.SourceX` name.
3. Register it in `internal/app/app.go`:
   `sm.AddSearcher(search.NewSearcher(search.SourceX, func(...) {...}))`.
4. Teach the UI the alias (`sourceAlias` in `internal/ui/view.go`) and the
   chips/panel state (`internal/ui/sources.go`).
5. If it can autoplay, add a case to `AutoplayTracks` in `app.go`.
6. Seed it in the `search` and `playing` screenshot fixtures.

### Add a tab

1. `internal/ui/tabs.go`: a `tab` constant before `tabCount`, a `tabs` entry
   with label and digit, and its rows in `tabRowsUnfiltered`.
2. An Apple shelf also needs an `appleTab` constant, the `apple:
   appleTabPtr(...)` field, a field in `ui.AppleGroups` and its mapping in
   `internal/app/app.go`.
3. The tab bar, the digit keys and the footer read `tabs`; nothing else to
   wire. Add a screenshot scenario.

### Add a key

1. `internal/ui/keys.go`: an `action` constant, a `KeyMap` field, an entry in
   `NewKeyMap`, a `set(...)` line in `Apply`, and a pair in `resolve` (or
   `browseActions` — but see rule 5: no new bare letters).
2. A footer label in `hintsFor`/`actionHints` if it belongs there; the help
   menu is generated from `KeyMap`.
3. Implement it in `internal/ui/handle.go`; extend `keymap_test.go`.

### Add a screenshot scenario

1. Append the name to `Scenarios` in `internal/ui/screenshot.go`.
2. Add a `case` in `screenshotModel` that seeds the `Model` (songs, queue,
   panel, focus). Artwork is seeded into `m.thumbs`.
3. `--list-screenshots` and `TestViewNeverOverflows` pick it up; render it
   with `--screenshot`.

### Add an Apple endpoint

1. A JS const in `internal/engine/apple/musickit.go`: async IIFE returning
   JSON. Anything on the search path keeps the 4 s race; actions end in
   `return true`.
2. An `*Engine` method in `engine.go` (mutex, `Evaluate`).
3. A `*Client` wrapper in `internal/source/apple/client.go` (ctx check, cache
   if account-wide, `toSong`/`toSongs` mapping).
4. A func in `internal/app/app.go` passed into `ui.Deps`.
5. UI: a `tea.Cmd` + apply in `internal/ui/apple.go`, rows in `tabs.go`.
6. Check it from the shell with `apple-probe -groups` / `-collection`.

### Change the player bar

1. Heights: `playerLines`/`hintLines` and the row claims in `View`
   (`internal/ui/view.go`); expanded is `bigPlayerLines = 11` in
   `player_view.go`, gated by `openPlayer` so a small terminal keeps the bar.
2. Content: `playerTitleLine` (P1), `playerProgressLine`/`playerCompactLine`
   (P2), `playerMetaLine`/`playerMetaParts` (P3); `compactMeta` drops fields
   from the right.
3. Styles only through `Theme` roles (`styles.go`).
4. The row count is fixed in every state: update
   `TestPlayerBarKeepsFixedRows`, `TestPlayerBarShowsEverything`,
   `TestPlayerBarCompactKeepsEssentials`, and check `bigplayer`,
   `bigplayer-collapsed`, `queue-100` at 100x40 and 100x28.
