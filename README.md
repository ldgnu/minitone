# minitone ♪

[![Release](https://img.shields.io/github/v/release/ldgnu/minitone?style=flat-square)](https://github.com/ldgnu/minitone/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-green?style=flat-square)](LICENSE)
[![Go 1.26](https://img.shields.io/badge/Go-1.26.4%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](go.mod)
[![AUR minitone](https://img.shields.io/aur/version/minitone?style=flat-square&label=AUR%20minitone)](https://aur.archlinux.org/packages/minitone)
[![AUR minitone-bin](https://img.shields.io/aur/version/minitone-bin?style=flat-square&label=AUR%20minitone-bin)](https://aur.archlinux.org/packages/minitone-bin)
[![Last commit](https://img.shields.io/github/last-commit/ldgnu/minitone?style=flat-square)](https://github.com/ldgnu/minitone/commits/master)

<p align="center">
  <img src="assets/banner.png" alt="minitone banner" width="720"/>
</p>

A single-binary Go TUI music player for **YouTube**, **Radio Browser**, **Navidrome/Subsonic**, a **local library**, **favorites**, **playlists**, and **Apple Music**. Built with bubbletea v1.3.10 + lipgloss v1.1.0, with no `charmbracelet/bubbles`.

## Contents

- [Requirements](#requirements)
- [Install](#install)
- [Apple Music](#apple-music)
- [Usage](#usage)
- [Keys](#keys)
- [Config](#config)
- [CLI](#cli)
- [Demo](#demo)
- [Roadmap](ROADMAP.md)
- [Screenshots](#screenshots)
- [Development](#development)
- [Troubleshooting](#troubleshooting)
- [License](#license)

## Requirements

- **[mpv](https://mpv.io)** — playback backend (required). Video mode (`ctrl+v`) plays YouTube in an mpv window and needs a graphical session; on a headless host only audio plays.
- **[yt-dlp](https://github.com/yt-dlp/yt-dlp)** — YouTube search and stream resolve.
- **[ffmpeg](https://ffmpeg.org)** — format handling for mpv/yt-dlp.
- **Apple Music** — a subscription and a Chromium-family browser with Widevine: Google Chrome, Brave, or a branded Chromium build. Set `AMTUI_CHROME` to point at a specific browser binary. Apple audio plays as **AAC 256** because Widevine will not open FairPlay.
- **Go 1.26.4+** if building from source.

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

### Fedora

```bash
# dependencies
sudo dnf install mpv yt-dlp ffmpeg-free   # full ffmpeg comes from RPM Fusion if needed
# binary (no build)
curl -fsSL https://raw.githubusercontent.com/ldgnu/minitone/master/scripts/install.sh | sh
# or the RPM (after packaging):
sudo dnf install ./minitone-0.5.0-1.fc*.x86_64.rpm
```

The spec lives in [`packaging/rpm/minitone.spec`](packaging/rpm/minitone.spec); it needs Go 1.26.4+ to build, so on a stable Fedora without that toolchain use the prebuilt binary, the installer or the AppImage instead.

**Apple Music on Fedora:** Fedora's Chromium does not ship Widevine. Install `google-chrome-stable` from Google's official RPM repository and then run `minitone --apple-login` once (see [Apple Music](#apple-music)); alternatively point `AMTUI_CHROME` at another Widevine-capable Chromium build.

**AppImage:** if FUSE is not installed, run `sudo dnf install fuse-libs`, or launch the AppImage with `--appimage-extract-and-run`.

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

## Apple Music

Apple Music is a source alongside the others: catalogue, account playlists, liked songs, and generated lists are fetched through MusicKit inside a hidden Chromium window driven over CDP. Nothing is decrypted or downloaded.

First-time setup:

```bash
minitone --apple-login
```

The command connects the engine and, if there is no valid session, opens a visible `music.apple.com` window so you can sign in. The session lives in its own Chromium profile at `~/.config/minitone/apple` (override with `apple_profile`). `ctrl+a` starts the same connection flow from inside the TUI.

**One process owns the Apple profile.** Do not run two `minitone` instances against the same profile, and stop `minitone` before running `cmd/apple-probe`; two Chromium instances fight over the profile lock and can corrupt the session.

The engine starts lazily: it is only launched on the first Apple tab, search, or playback. That first connection can take up to 30 seconds.

If the UI says **`Apple Music is not connected`**, press `ctrl+a` (or run `minitone --apple-login`) to connect, then `r` to retry the failed action. Check that no other process is using the profile and that `apple_music` is `true`.

## Usage

```bash
minitone
minitone --version
minitone --help
```

### Layout

The screen has five zones plus the footer:

1. **Header** — app/source status and context.
2. **Tabs** — the ten tabs on one row (or a compact current-tab indicator on narrow terminals).
3. **Filter** — the single search/filter box.
4. **Body** — the active tab's list, collection, artist page, grid, or overlay panel.
5. **Player** — a fixed 3-row bar, or the expanded 11-row player (`ctrl+b` / `ctrl+x`) when the terminal is at least 72×20; on compact terminals it drops to 2 rows.
6. **Footer** — context-sensitive key hints, trimmed as whole units.

### Tabs

| Key | Tab | What it is |
|-----|-----|------------|
| `1` | Todo | unified search across sources; Apple grouped results appear first |
| `2` | Songs | Apple Music songs |
| `3` | Albums | Apple Music albums |
| `4` | Artists | Apple Music artists |
| `5` | Playlists | Apple Music account playlists |
| `6` | Liked | Apple Music liked songs |
| `7` | Nuevo | Apple Music new releases |
| `8` | Cola | the queue, in play order |
| `9` | Favs | favorites |
| `0` | Hist | play history |

Digits jump to tabs while the list has focus and no panel is open. `tab` / `shift+tab` switch focus between the filter and the list.

### One search

There is one filter. On **Todo** it runs a unified search and shows Apple's results in four sections — **Discos**, **Artistas**, **Playlists**, **Canciones** — above the results from the other sources. Results stream in per source, so a slow source never blocks the others. On the Apple shelves the same text refreshes the catalogue; on the local tabs (queue, favorites, history) it filters the loaded list in memory.

Prefix the query to restrict it to one source (a prefix always wins over `default_source`):

```text
/search term          all sources
/all term             all sources
/youtube term         YouTube only (alias: /yt)
/radio term           Radio Browser only
/navidrome term       Navidrome/Subsonic only (aliases: /nav, /subsonic)
/local term           local library only (aliases: /library, /lib)
/apple term           Apple Music only (alias: /am)
/fav term             favorites only
```

`default_source` defaults to **`apple`**, so a plain Todo search only hits Apple until you set `"default_source": "all"` or use a prefix.

### Enter and esc

- On an album or playlist row, `enter` opens its track list in place. On an Apple artist row it opens the artist page (`Temas` then `Discos`); on a non-Apple artist row it searches the Artists tab by name.
- Inside an opened album or playlist, `enter` plays the collection from the selected track and **replaces the queue** with that collection, starting at that track.
- A single-track collection and a loose song result are **added** to the queue without clearing what is already there.
- In the playlists panel, `enter` first drills into the playlist; `enter` on a track then replaces the queue and starts at that track.
- `esc` goes back one level: closes an error, a panel, an opened album/playlist, or an artist page. With nothing open it moves focus between filter and list without clearing the query.

### Cover grid

The Albums, Playlists, and Artists shelves can be shown as a cover grid (braille art in 3, 2, or 1 columns depending on width; entries without art show a text placeholder). The grid command has no default key binding in the main list: open the help menu (`?`) and run **`grilla de carátulas`**.

### Autoplay

With `"autoplay": true` (default), when the queue has at most two tracks left and repeat is off, minitone asks the current source for up to eight more tracks by the same artist (falling back to the title) in the background. It skips tracks already queued or played, tries once per track, and starts the first new track if the queue had already run dry. Disable it with `"autoplay": false`. Status messages are `cargando más temas…` while it fetches; if nothing is available the queue reports `no quedan temas` (with `autoplay está apagado (autoplay: true)` when disabled, or `agregá con ctrl+n o buscá otro artista` when enabled).

### Playlists

`ctrl+p` opens your playlists panel. On first run, `taste_genres` and `taste_artists` seed auto playlists (one per genre/artist plus `✨ Novedades semanales`); auto playlists older than `weekly_refresh_days` refresh in the background via YouTube. Inside the panel: `enter` open/play, `a` enqueue, `A` enqueue all, `f` favorite, `d` remove, `r` refresh one, `R` refresh all, `esc` back. Import a public YouTube playlist with:

```bash
minitone --import-playlist <youtube-playlist-URL> [name]
```

### Themes

`terminal`, `fallout`, `tokyonight`, `everforest`, `catppuccin`, `gruvbox`, `nord`, `kanagawa`, `dracula`, `monochrome`, `amber`.

### Equalizer

`ctrl+e` opens a 10-band EQ (32, 64, 125, 250, 500, 1000, 2000, 4000, 8000, 16000 Hz) plus preamp, applied to both mpv and MusicKit. Presets: `flat`, `rock`, `pop`, `jazz`, `classical`, `electronic`, `acoustic`, `vocal`, `bass boost`, `bass reducer`, `treble boost`, `loudness`. Adjusting a band switches the preset to `custom`; `enter` applies and persists the EQ to `config.json`.

### Sources panel

`ctrl+g` opens the one configuration panel. It lists YouTube, Radio Browser, Navidrome, local library, and Apple Music statuses, and edits `navidrome_url`, `navidrome_user`, `navidrome_pass`, and `library_paths` (colon-separated). `enter` on a field edits it, `enter` again saves, `esc` cancels; `ctrl+a` connects Apple.

### Big player

`ctrl+b` or `ctrl+x` expands the player in place to 11 rows with cover, queue, and spectrum; it requires at least 72×20 (`player grande necesita 72×20` otherwise). The same keys collapse it back.

## Keys

**Every letter goes to the filter.** In the main list there are no bare-letter commands; the only letter exceptions are `q` (quit from the list or an empty filter; once a query exists it is a letter) and `g`/`G` (start/end). Row actions live on chords and `*`. In a panel, the panel's own letter keys apply. `j`/`k` navigation works inside panels, not in the main list.

### Transport

| Key | Action |
|-----|--------|
| `space` | play / pause (list focus; in the filter it types a space) |
| `>` `.` / `ctrl+→` | next track |
| `<` `,` / `ctrl+←` | previous track |
| `←` / `→` | seek -5 s / +5 s |
| `shift+←` / `shift+→` | seek -30 s / +30 s |
| `+` / `-` | volume +5 / -5 |
| `\` | mute |
| `ctrl+r` | cycle repeat off → all → one |
| `ctrl+u` | toggle shuffle |
| `ctrl+v` | video mode (YouTube in an mpv window) |
| `ctrl+b` / `ctrl+x` | big player (needs 72×20) |

Punctuation transport (`> . < , \`) only works when the list has focus; in the filter those characters are text.

### Navigation

| Key | Action |
|-----|--------|
| `↑` / `↓` | move in the list |
| `g` / `G` | first / last row |
| `enter` | open collection/artist, or play the selected track |
| `esc` | back one level (or switch focus filter ↔ list) |
| `tab` / `shift+tab` | focus filter / list |
| `1`–`9` `0` | jump to tab (list focus, no panel) |
| `/` or any letter | focus the filter and type |

### Actions

| Key | Action |
|-----|--------|
| `ctrl+n` | enqueue selected row |
| `ctrl+d` | remove selected row (queue removal asks for confirmation) |
| `ctrl+o` | go to album of selected/playing track |
| `ctrl+y` | go to artist of selected/playing track |
| `*` | favorite selected/playing track |
| `ctrl+j` | queue tab |
| `ctrl+f` | favorites tab |
| `ctrl+h` | history tab |
| `ctrl+l` | library panel |
| `ctrl+p` | playlists panel |
| `ctrl+a` | connect Apple Music / sign in |
| `ctrl+g` | sources panel |
| `ctrl+e` | equalizer panel |
| `ctrl+s` | rescan library |
| `ctrl+t` | cycle theme |
| `?` / `ctrl+k` / `ctrl+/` | help menu |
| `q` / `ctrl+c` | quit |

### Panels

| Panel / context | Keys |
|-----------------|------|
| Any panel | `esc` back/close, `ctrl+c` quit; `↑`/`↓` or `j`/`k` move; `enter` open/play/apply/execute |
| Queue / favorites / history | `a` enqueue, `A` add all, `f` favorite, `d` remove/forget, `J`/`K` move in queue, `X` clear queue, `p`/`n` prev/next |
| Library | `enter` open/play, `A` enqueue all, `d` forget path, `ctrl+s` rescan, `esc` back |
| Playlists | `enter` open/play, `a` enqueue, `A` enqueue all, `f` favorite, `d` remove, `r` refresh one, `R` refresh all, `esc` back |
| Help | `j`/`k` move, `enter` execute command, `/` filter, `esc` clear filter / close, `q` close |
| Sources | `j`/`k` move, `enter` edit field, `ctrl+a` connect Apple, `esc`/`ctrl+g` close; while editing: `enter` save, `esc` cancel |
| Equalizer | `←`/`h` and `→`/`l` adjust dB, `↑`/`k` and `↓`/`j` select band, `p` next preset, `enter` apply/save, `esc`/`ctrl+e` cancel |
| Notices | `r` retry the failed action, `esc` dismiss, `d` forget a restored session |

`~/.config/minitone/config.json` can rebind actions via `keybindings`.

## Config

Optional file: `~/.config/minitone/config.json` — every field has a default, so an empty or missing file works.

```json
{
  "navidrome_url": "http://localhost:4533",
  "navidrome_user": "user",
  "navidrome_pass": "pass",
  "theme": "fallout",
  "volume": 70,
  "library_paths": ["/home/you/Music"],
  "apple_music": true,
  "apple_profile": "~/.config/minitone/apple",
  "taste_genres": ["hardcore", "uptempo"],
  "taste_artists": ["Angerfist", "Miss K8"],
  "weekly_refresh_days": 7,
  "restore_session": true,
  "default_source": "apple",
  "search_debounce_ms": 300,
  "big_player": true,
  "autoplay": true,
  "eq_preset": "flat",
  "eq_bands": [0, 0, 0, 0, 0, 0, 0, 0, 0, 0],
  "eq_preamp": 0,
  "keybindings": { "queue": "ctrl+q" }
}
```

| Field | Default | Description |
|-------|---------|-------------|
| `navidrome_url` / `_user` / `_pass` | — | Navidrome (Subsonic) server |
| `theme` | `terminal` | One of the themes listed under Usage |
| `volume` | `70` | 0–100 |
| `library_paths` | `~/Music`, `~/Música`, `~/music` if present | Local library roots |
| `apple_music` | `true` | Apple Music as a source; the engine starts lazily |
| `apple_profile` | `~/.config/minitone/apple` | Chromium profile for the Apple session |
| `taste_genres` / `taste_artists` | fallback `["hardcore","uptempo"]` | Seed auto playlists and weekly discovery |
| `weekly_refresh_days` | `7` | Auto-playlist refresh interval |
| `restore_session` | `true` | Restore queue, position, volume, shuffle, repeat |
| `default_source` | `apple` | Restricts plain searches; `all` searches every source; a `/prefix` wins |
| `search_debounce_ms` | `300` | Keystroke debounce, clamped to 100–800 |
| `big_player` | `true` | Start with the expanded 11-row player when the terminal fits (72×20) |
| `autoplay` | `true` | Keep the queue going when it runs out |
| `eq_preset` | `flat` | EQ preset name, or `custom` when bands were edited |
| `eq_bands` | ten `0`s (flat) | Ten band gains in dB, -12..12 |
| `eq_preamp` | `0` | Preamp in dB, -12..12 |
| `keybindings` | — | Override actions, e.g. `{"queue": "ctrl+q"}` |

`keybindings` accepts: `enter`, `esc`, `tab`, `play_pause`, `seek_back`, `seek_forward`, `seek_back_30`, `seek_forward_30`, `volume_up`, `volume_down`, `queue`, `favorites`, `history`, `library`, `playlists`, `help`, `help_alt`, `player_alt`, `theme`, `video`, `repeat`, `shuffle`, `enqueue`, `enqueue_all`, `queue_next`, `queue_last`, `go_album`, `go_artist`, `favorite`, `details`, `delete`, `clear_queue`, `move_up`, `move_down`, `next`, `prev`, `mute`, `stop`, `rescan`, `apple`, `player`, `sources`, `eq`.

| Variable | Description |
|----------|-------------|
| `NAVIDROME_URL` / `_USER` / `_PASS` | Navidrome credentials (override the file) |
| `MINITONE_THEME` | Theme name |
| `MINITONE_VOLUME` | Volume |
| `MINITONE_RESTORE_SESSION` | `true` / `false` |
| `MINITONE_BIG_PLAYER` | `true` / `false` |
| `MINITONE_LIBRARY` | Extra library paths (`:`-separated) |
| `AMTUI_CHROME` | Explicit Chromium-family browser binary for Apple Music |
| `MINITONE_APPLE_DEBUG` | Keep the Apple browser visible with DevTools |

Data files (auto-created):

| File | Purpose |
|------|---------|
| `~/.config/minitone/favorites.json` | Favorites |
| `~/.config/minitone/history.json` | Play history (last 200) |
| `~/.config/minitone/playlists.json` | Playlists |
| `~/.config/minitone/session.json` | Queue, position, and prefs for `restore_session` |
| `~/.cache/minitone/apple.log` | Apple engine diagnostics |

## CLI

Control subcommands talk to an already-running TUI over a newline-delimited JSON Unix socket. They never start the TUI; if no instance is running they fail with `no running minitone instance`.

```bash
minitone play <search>       # play the best match
minitone search <search>     # print results (up to 40)
minitone queue <search>      # append the best match to the queue
minitone status [--json]     # show what is playing
minitone next                # advance the queue
minitone prev                # previous track / restart
minitone pause               # toggle pause
```

`--json` (or `-json`) is accepted anywhere and prints the raw response. `play`, `search`, and `queue` accept a `/source` prefix like the TUI filter; search-backed commands wait up to 15 s, the rest 3 s. The socket lives at `$XDG_RUNTIME_DIR/minitone.sock`, falling back to `$TMPDIR/minitone-<uid>.sock`. Exit codes: `0` success, `1` command failed or no instance, `2` invalid arguments.

Other flags:

```bash
minitone --apple-login
minitone --import-playlist <youtube-URL> [name]
minitone --version
minitone --help
minitone --screenshot <scenario> [w] [h] [theme]
minitone --list-screenshots
```

## Demo

![minitone playing an album from Apple Music](assets/demo.gif)

*Nine seconds of a real session: an Apple Music album playing at AAC 256 with the expanded player, its braille cover and the spectrum. [MP4 version](assets/demo.mp4).*

## Screenshots

|  |  |
| :---: | :---: |
| ![Search](assets/screenshot-search.png) | ![Big player](assets/screenshot-playing.png) |
| **Search** — one filter across every source | **Big player** — cover, queue, and spectrum |
| ![Cover grid](assets/screenshot-covers.png) | ![Artist page](assets/screenshot-artist-page.png) |
| **Cover grid** — braille artwork on the catalogue shelves | **Artist page** — songs and albums opened in place |
| ![Equalizer](assets/screenshot-eq.png) | ![Help](assets/screenshot-help.png) |
| **Equalizer** — 10 bands and preamp | **Help** — every command in one menu |

Regenerate them with `scripts/render-screenshots.sh` (or one scenario with `minitone --screenshot <scenario> [w] [h] [theme]`; `minitone --list-screenshots` lists them). The script pipes the ANSI frame through `scripts/ansi2svg.py` and `rsvg-convert`.

## Development

```bash
make build                         # ./minitone, version stamped via -ldflags
go test ./...                      # test suite
go run ./cmd/minitone --screenshot <scenario> [w] [h] [theme]
go run ./cmd/minitone --list-screenshots
scripts/render-screenshots.sh      # refresh the README PNGs (needs rsvg-convert)
go run ./cmd/apple-probe -q "daft punk" -groups
```

The probe needs `minitone` stopped — same Apple profile, one owner. See `.opencode/skills/minitone/SKILL.md` for the layout/keymap rules, package map, commands, timeouts, and recipes. `TestViewNeverOverflows` renders every screenshot scenario at 40x12 through 200x50 and is the acceptance gate for layout changes.

## Troubleshooting

| Message / problem | What to do |
|-------------------|------------|
| `mpv not installed` | Install mpv; nothing can play without it |
| `yt-dlp not installed` | YouTube is disabled; Radio Browser, Navidrome, local library, and Apple still work |
| `Radio unavailable` | Check your connection, then `r` to retry |
| `library is empty` | Set `library_paths` (or `ctrl+g`), then `ctrl+s` to scan |
| `mpv could not open …` | The stream or file is gone; move to the next track |
| `Navidrome is not configured` | Set `navidrome_url`, `navidrome_user`, `navidrome_pass` (or use `ctrl+g`) |
| `Apple Music is not connected` | Run `minitone --apple-login` or press `ctrl+a`, then `r` to retry; ensure `apple_music` is `true` |
| Apple profile in use / connection fails | Only one process may own `~/.config/minitone/apple`; stop other `minitone` instances or `apple-probe` before connecting |
| Apple signs in but will not play | Install a Chromium-family browser with Widevine (Chrome, Brave, branded Chromium), or point `AMTUI_CHROME` at one; Apple audio is AAC 256 because Widevine cannot open FairPlay |
| `no quedan temas` after autoplay | Autoplay is off (`"autoplay": true`) or the source returned nothing new; enqueue with `ctrl+n` or search another artist |
| `no running minitone instance` from CLI | Start `minitone` first, then rerun the control command |
| Cover grid seems to have no key | It has no default key in the main list; open `?` and run `grilla de carátulas` on Albums, Playlists, or Artists |
| `player grande necesita 72×20` | Enlarge the terminal to at least 72 columns × 20 rows |

## Legal / Disclaimer

`minitone` is **not** affiliated with, endorsed by, or sponsored by YouTube, Google, Apple, or any music service. It is a personal, open-source tool for playing audio you have the right to access.

YouTube (and other remote) playback is delegated to third-party, locally installed tools — `yt-dlp` for search/resolve and `mpv` for playback. `minitone` **does not host, copy, redistribute, or modify any copyrighted content**; it only builds a URL and hands it to your local player. Apple Music plays through Apple's own licensed web player in a hidden Chromium window.

You are responsible for complying with the terms of service of each source and with the copyright laws that apply in your jurisdiction. Use at your own risk.

## License

MIT — see [LICENSE](LICENSE).
