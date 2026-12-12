# minitone ♪

<p align="center">
  <img src="assets/banner.png" alt="minitone banner" width="720"/>
</p>

<p align="center">
  <a href="https://github.com/ldgnu/minitone/releases/tag/v0.4.0"><img src="https://img.shields.io/badge/version-0.4.0-blue?style=flat-square" alt="version"/></a>
  <img src="https://img.shields.io/badge/license-MIT-green?style=flat-square" alt="license"/>
  <a href="https://aur.archlinux.org/packages/minitone"><img src="https://img.shields.io/aur/version/minitone?style=flat-square&logo=archlinux" alt="AUR"/></a>
  <img src="https://img.shields.io/badge/platforms-linux%20%2F%20macOS-lightgrey?style=flat-square" alt="platforms"/>
  <img src="https://img.shields.io/badge/go-1.22%2B-00ADD8?style=flat-square&logo=go" alt="go"/>
</p>

 TUI music player — search and play from **YouTube**, **Radio Browser**, **Navidrome** (Subsonic), your **local library**, **favorites** and **playlists** (taste + weekly discovery via YouTube).

 Selected YouTube results show a live **thumbnail preview** (rendered as ANSI/braille art, so it works in any terminal — no graphics protocol needed).

Keyboard-first and terminal-native: a persistent player bar, results that stream
in per source, cancelable searches, a browseable library, and a compact layout
for narrow windows.

by [ldgnu](https://github.com/ldgnu)

<p align="center">
  <img src="assets/demo.gif" alt="minitone demo" width="640"/>
</p>

## Requirements

- **[mpv](https://mpv.io)** — playback backend (required). For **video mode** (`ctrl+v`) you need a normal mpv **with video output** and a graphical session (X11/Wayland); on a headless server only audio plays. `ffmpeg` is recommended so mpv can handle more formats.
- **[yt-dlp](https://github.com/yt-dlp/yt-dlp)** — YouTube search & stream resolve (optional but recommended)
- Optional: a Navidrome (or Subsonic) server
- **Go 1.22+** if building from source

## Install

### One-liner (Linux / macOS)

```bash
curl -fsSL https://raw.githubusercontent.com/ldgnu/minitone/master/scripts/install.sh | sh
```

Downloads the latest prebuilt binary for your OS/arch into `/usr/local/bin` (or `~/.local/bin`). Pin a version with `MINITONE_VERSION=0.2.4 curl … | sh`.

### Arch Linux (AUR)

```bash
# from source
yay -S minitone
# or prebuilt binary (when published)
yay -S minitone-bin
```

PKGBUILDs live in [`packaging/aur/`](packaging/aur/).

### Debian / Ubuntu

```bash
# build a .deb from this repo
make deb
sudo dpkg -i dist/minitone_*.deb
```

See [`packaging/README.md`](packaging/README.md).

### go install

```bash
go install github.com/ldgnu/minitone/cmd/minitone@latest
```

### Prebuilt binary (any Linux)

Grab the archive for your arch from the [releases](https://github.com/ldgnu/minitone/releases) page:

```bash
curl -L -o minitone.tgz https://github.com/ldgnu/minitone/releases/download/v0.2.3/minitone-0.2.3-linux-amd64.tar.gz
tar xzf minitone.tgz
sudo mv minitone /usr/local/bin/ && sudo chmod +x /usr/local/bin/minitone
minitone
```

(arm64: `minitone-0.2.3-linux-arm64.tar.gz`)

### Manual

```bash
git clone https://github.com/ldgnu/minitone
cd minitone
make build
sudo make install
# or just:
./minitone
```

## Config

Optional file: `~/.config/minitone/config.json` — every field has a default, so
an empty or missing file works.

```json
{
  "navidrome_url": "http://localhost:4533",
  "navidrome_user": "user",
  "navidrome_pass": "pass",
  "theme": "fallout",
  "volume": 70,
  "library_paths": ["/home/you/Music"],
  "apple_music": true,
  "taste_genres": ["hardcore", "uptempo"],
  "taste_artists": ["Angerfist", "Miss K8"],
  "weekly_refresh_days": 7,
  "restore_session": true,
  "default_source": "apple",
  "search_debounce_ms": 300,
  "keybindings": { "queue": "ctrl+q" }
}
```

| Field | Default | Description |
|-------|---------|-------------|
| `navidrome_url` / `_user` / `_pass` | — | Navidrome (Subsonic) server |
| `theme` | `terminal` | Any theme name from the list above |
| `volume` | `70` | 0–100 |
| `library_paths` | `~/Music` if present | Local library roots |
| `apple_music` | `true` | Apple Music as a source. The browser only starts on the first Apple tab. |
| `apple_profile` | `~/.config/minitone/apple` | Chromium profile that holds the Apple session. |
| `taste_genres` / `taste_artists` | `["hardcore","uptempo"]` fallback | Your Apple Music reference → seeds Playlists |
| `weekly_refresh_days` | `7` | Auto-refresh interval for playlists |
| `restore_session` | `true` | Remember queue, position, volume, shuffle, repeat |
| `default_source` | `apple` | Source to search on startup (`apple`, `youtube`, `radio`, `local`, `all`) |
| `search_debounce_ms` | `300` | Keystroke debounce (100–800) |
| `keybindings` | — | Override any action, e.g. `{"queue": "ctrl+q"}` |

`keybindings` accepts: `enter`, `esc`, `tab`, `play_pause`, `seek_back`,
`seek_forward`, `volume_up`, `volume_down`, `queue`, `favorites`, `history`,
`library`, `help`, `theme`, `video`, `repeat`, `shuffle`, `enqueue`,
`enqueue_all`, `favorite`, `details`, `delete`, `clear_queue`, `move_up`,
`move_down`, `next`, `prev`, `mute`, `stop`, `rescan`.

| Variable | Description |
|----------|-------------|
| `NAVIDROME_URL` / `_USER` / `_PASS` | Navidrome credentials (override the file) |
| `MINITONE_THEME` | Theme name |
| `MINITONE_VOLUME` | Volume |
| `MINITONE_RESTORE_SESSION` | `true` / `false` |
| `MINITONE_LIBRARY` | Extra library paths (`:`-separated) |

Data files (auto-created):

| File | Purpose |
|------|---------|
| `~/.config/minitone/favorites.json` | Favorites |
| `~/.config/minitone/history.json` | Play history (last 200) |
| `~/.config/minitone/session.json` | Queue, position and prefs for `restore_session` |

## Troubleshooting

minitone tells you when something is missing instead of failing silently.

| Message | What to do |
|---------|-----------|
| `mpv not installed` | Install mpv; nothing can play without it |
| `yt-dlp not installed` | YouTube is disabled; Radio/Navidrome/library still work |
| `Radio unavailable` | Check your connection, then `[r] retry` |
| `library is empty` | Set `library_paths`, then `ctrl+s` to scan |
| `mpv could not open …` | The stream or file is gone; `[n]` skips to the next track |
| `Navidrome is not configured` | Set the `navidrome_*` fields |

The status line always names the problem and the next key to press; the player
bar shows the real mpv state (including `loading` and `paused`), never just the
last command you sent.

## Usage

```bash
minitone
minitone --version
minitone --help
```

Type to search. Results stream in **per source**, so a slow source never blocks
the others.

### One pane, tabs on top

There is one list. Everything else — the queue, your favourites, Apple's
shelves — is a tab beside it, reached by a digit or with `tab` and left the same
way. That is deliberate: a second permanent pane costs rows every moment nobody
is reading it, and it asks a question on every keystroke — *which pane am I in?*
With one list there is nothing to guess.

| Tab | What it is |
|-----|------------|
| `1` Todo | every source: YouTube, radio, Navidrome, local, Apple |
| `2` Songs · `3` Albums · `4` Artists | Apple Music catalogue search |
| `5` Playlists · `6` Liked · `7` Nuevo | Apple Music, your account |
| `8` Cola | the queue, in play order |
| `9` Favs · `0` Hist | favourites and history |

`enter` on an album or a playlist opens its track list; `esc` goes back one step.

### The filter is the only mode

`/` — or simply typing — puts the caret in the filter at the top. `esc` takes it
out without losing what you wrote. Nothing needs to be switched: the same box
searches when the tab is Todo and narrows an already-loaded list on the other
tabs.

### Search prefixes

Restrict a query to one source without touching the selector:

```text
/search term          all sources
/youtube term         YouTube only
/radio term           Radio Browser only
/navidrome term       Navidrome only
/local term           local library only
/fav term             favorites only
```

### Keys

`enter` opens or plays · `esc` goes back one step · `?` lists everything.

**Moving**

| Key | Action |
|-----|--------|
| `j` `k` `↑` `↓` | move in the list |
| `tab` / `shift+tab` | next / previous tab |
| `1` … `9` `0` | jump to a tab |
| `/` or any letter | put the caret in the filter |
| `enter` | play the row, or open the album / playlist / artist |
| `esc` | leave the filter · close a collection · close an overlay |

**Playback** (works from the list)

| Key | Action |
|-----|--------|
| `space` `x` `c` | play / pause |
| `z` / `b` | previous / next track |
| `n` / `p` | next / previous too |
| `←` / `→` | seek ∓5s |
| `+` / `-` | volume |
| `m` | mute |
| `v` | stop |
| `a` / `A` | queue the row / queue the whole list |
| `f` | favourite |
| `d` | remove the row from the list you are looking at |
| `X` | clear the queue |

**App**

| Key | Action |
|-----|--------|
| `ctrl+a` | connect Apple Music / sign in |
| `ctrl+b` | grow the player in place (cover, queue, spectrum) |
| `ctrl+l` / `ctrl+p` | local library / playlists |
| `ctrl+s` | rescan the library |
| `ctrl+t` | cycle theme |
| `ctrl+v` | video mode (YouTube in an mpv window) |
| `?` | help |
| `q` / `ctrl+c` | quit |

`~/.config/minitone/config.json` can rebind most of them under `keybindings`.

### Apple Music

Apple Music is a first-class source: the catalogue, your library, your playlists
and Apple's own generated lists, all searchable from the same box.

How it works, because it is unusual: Apple's full tracks are HLS encrypted with
Widevine, and on Linux the only Widevine CDM ships inside Chromium. So playback
happens inside a **hidden Chromium** running `music.apple.com`, driven through
MusicKit; minitone owns the queue and the interface, Apple's player owns the
audio. Nothing is decrypted or downloaded — it is the licensed web player with a
terminal face.

First run: `ctrl+a` (or `minitone --apple-login`) connects and, if there is no
session yet, opens a visible window to sign in. The session lives in its own
Chromium profile at `~/.config/minitone/apple`, so it is not shared with any
other client. The engine starts lazily: if you never open an Apple tab, no
browser is launched.

### Playlists (taste + weekly discovery)

`ctrl+p` opens your playlists. Each one is a list of YouTube-resolved tracks,
so playback is instant — no per-track search at play time.

- **Taste profile** (`config.json`): `taste_genres` + `taste_artists` describe
  what you like (e.g. your Apple Music reference: hardcore, uptempo,
  Angerfist, Miss K8…). On first run minitone seeds one playlist per
  genre/artist plus `✨ Novedades semanales`.
- **Weekly refresh**: auto playlists older than `weekly_refresh_days`
  (default 7) refill in the background at startup via YouTube search.
  Inside the panel: `r` refreshes one, `R` refreshes all.
- **Import a public YouTube playlist**:
  `minitone --import-playlist <URL> [name]`
  (private/liked lists need `cookies.txt` in yt-dlp — planned).

Inside playlists: `enter` open/play · `a` enqueue · `A` enqueue all ·
`f` favorite · `d` remove · `esc` back.

### Themes

`terminal`, `fallout`, `tokyonight`, `everforest`, `catppuccin`, `gruvbox`,
`nord`, `kanagawa`, `dracula`, `monochrome`, `amber`

## Screenshots

<p align="center">
  <img src="assets/screenshot-welcome.png" width="400" alt="welcome"/>
  <img src="assets/screenshot-search.png" width="400" alt="search"/>
</p>
<p align="center">
  <img src="assets/screenshot-playing.png" width="400" alt="now playing"/>
  <img src="assets/screenshot-queue.png" width="400" alt="queue"/>
</p>
<p align="center">
  <img src="assets/screenshot-favorites.png" width="400" alt="favorites"/>
  <img src="assets/screenshot-library.png" width="400" alt="local library"/>
</p>
<p align="center">
  <img src="assets/screenshot-history.png" width="400" alt="history"/>
  <img src="assets/screenshot-video.png" width="400" alt="video mode"/>
</p>

## Develop

```bash
make test          # all tests
make test-race     # tests with the race detector
make test-short    # skip live network
make vet
make build
make package       # tarball + deb → dist/
make release       # test + vet + package
```

Render any UI state without touching mpv — useful for checking a layout:

```bash
go run ./cmd/minitone --screenshot <scenario> [w] [h] [theme]
# scenarios: welcome search playing queue favorites history
#            library details help video searching error compact narrow
```

## Architecture

```
cmd/minitone          entrypoint
internal/
  app/                wires player, sources, search, store, UI
  config/             config.json + env
  player/             mpv IPC backend (states, load confirmation, cleanup)
  queue/              shuffle / repeat / reorder / snapshot
  search/             streaming multi-source search + fuzzy rank
  store/              favorites + history + session (JSON)
  source/
    youtube/          yt-dlp
    radio/            Radio Browser API
    navidrome/        Subsonic wrapper
    library/          local filesystem scan + browse index
  subsonic/           Subsonic REST client
  ui/                 Bubble Tea TUI
    model.go          state (search, focus, panels, library)
    handle.go         the single key dispatcher
    update.go         message handling, search merge, playback
    view.go           layout: header, sources, search, body, player
    panels.go         queue / favorites / history / library / help overlays
    keys.go           keymap + contextual hints + help table
    notice.go         actionable status messages
  events/             event bus
  models/             Song types
  utils/              debounce, duration
packaging/
  aur/                PKGBUILD (+ bin)
  README.md           packaging docs
scripts/build-deb.sh  Debian package builder
```

Design notes:

- **One key dispatcher.** Context decides meaning; there is no second,
  unreachable switch.
- **State streams per source.** `search.Manager` emits an event per source as
  it finishes, guarded by a generation check so a stale query can never
  overwrite a newer one. UI never calls mpv, yt-dlp or HTTP itself.
- **The player bar shows real state.** `player.Player` only reports
  `playing`/`paused` once mpv says so; a load that never starts is confirmed
  over IPC and surfaced as an error.

## Legal / Disclaimer

`minitone` is **not** affiliated with, endorsed by, or sponsored by YouTube,
Google, or any music service. It is a personal, open-source tool for playing
audio you have the right to access.

YouTube (and other remote) playback is delegated to third-party, locally
installed tools — `yt-dlp` for search/resolve and `mpv` for playback. `minitone`
**does not host, copy, redistribute, or modify any copyrighted content**; it only
builds a URL and hands it to your local player.

You are responsible for complying with the terms of service of each source and
with the copyright laws that apply in your jurisdiction. Use at your own risk.

If you prefer not to use YouTube, it is an optional dependency: the app also
works fully with Radio Browser, a Navidrome/Subsonic server and your local
library. You can disable it by leaving `yt-dlp` uninstalled.

## License

MIT — see [LICENSE](LICENSE).
