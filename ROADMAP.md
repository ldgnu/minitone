# minitone roadmap

## Done

- [x] **Sources**: YouTube (yt-dlp + mpv over IPC), Radio Browser, Navidrome/Subsonic, local library, Apple Music (hidden Chromium + MusicKit over CDP; audio AAC 256 because Widevine cannot open FairPlay; parked on sway scratchpad and Hyprland special workspace; graceful close; persistent profile at `~/.config/minitone/apple`, one process owns it; notice when the browser dies).
- [x] **Search**: one box; unified results with sections Discos/Artistas/Playlists/Canciones + other sources; prefix filters `/youtube /radio /local /apple /all /fav`; Apple first; `default_source` default `apple`; single-flight Apple search with 4 s JS timeout; per-source status line; result counter; local filter on queue/favs/history.
- [x] **Tabs**: 1-0 (Todo, Songs, Albums, Artists, Playlists, Liked, Nuevo, Cola, Favs, Hist).
- [x] **Queue**: enter on a playlist/album replaces the queue and starts at the chosen track; single and loose results append; `ctrl+n` enqueue; `ctrl+d` remove with confirmation; repeat/shuffle; session restore; autoplay when ≤2 tracks remain (Apple recommendations, fallback artist search; other sources artist search); `autoplay: false`; reorder the playing item and clear the queue with confirmation from the command menu (direct `J/K` are typed as text in the main list).
- [x] **Player**: fixed 3-row bar (title, artist, progress, elapsed/total, volume, queue, source · codec · bitrate, shuffle/repeat); expanded 11-row player (braille cover, info, upcoming queue, two spectrum rows) default when ≥72×20; spectrum only while expanded; video mode `ctrl+v`; MPRIS media keys.
- [x] **Covers**: all sources; Apple template expanded to 320×320; cached; cover grid in Albums/Playlists/Artists (from the command menu); native placeholder when no art.
- [x] **Artist page**: top songs + albums; homonyms shown with genre; `ctrl+y` from the playing track.
- [x] **Equalizer**: 10 bands (32 Hz–16 kHz) + preamp ±12 dB, 12 presets, persisted (`eq_preset`, `eq_bands`, `eq_preamp`); applied via Web Audio on Apple and `af` on mpv.
- [x] **Quality**: `apple · aac 256k`, `youtube · opus Nk`, radio codec/bitrate, local extension.
- [x] **UI**: five-zone grid + footer; breadcrumb header; contextual action bar; focus with `tab` and visible focus; every letter types, `q` quits (from the list or an empty filter), `g/G` jump to start/end; transport `> . < ,`, `ctrl+←/→`, arrows seek ±5 s, `shift+arrows` ±30 s, `\` mute; executable help menu (41 commands, `/` filter, enter runs); sticky errors with `r` retry; 11 themes normalized; readable from 40×14 to 200×50 (layout tests cover 40×12 through 200×50).
- [x] **Sources panel**: `ctrl+g`; hides unconfigured sources from the welcome; edits navidrome and library paths; hot-applies what it can; password never drawn; config patched with 0600.
- [x] **CLI control**: `minitone play|search|queue|status [--json]|next|prev|pause` over a Unix socket (`$XDG_RUNTIME_DIR/minitone.sock`, temp-dir fallback).
- [x] **Packaging**: GitHub release with amd64/arm64 tarballs, `.deb`, AppImage; AUR `minitone` + `minitone-bin`; Gentoo overlay (bin + source ebuilds with Manifests); RPM spec; `scripts/install.sh`.
- [x] **Docs**: README, `.opencode/skills/minitone/` SKILL.md + reference.md, `.hermes/plans/`.

## Planned (wanted, not done yet)

- [ ] Apple "love"/ratings (`PUT /v1/me/ratings/songs/{id}`) so `*` also hearts in Apple (today local favorite only). (#2)
- [ ] Apple library writes: add/remove songs, albums, playlists. (#3)
- [ ] Apple playlist CRUD: create, add/remove tracks (renaming is undocumented — verify first). (#4)
- [ ] Lyrics (TTML from `/v1/catalog/{sf}/songs/{id}/lyrics` or MusicKit equivalent). (#5)
- [ ] Charts, heavy rotation, full recently-played history (beyond the 10-item endpoint cap; the engine already fetches `/v1/me/recent/played` at limit 10 but the UI does not expose it). (#6)
- [ ] Apple Music radio/stations (`ra.` ids, Apple Music 1). (#7)
- [ ] Search suggestions/hints. (#8)
- [ ] Expanded autoplay: `Remaining()` in the queue so shuffle/repeat are handled exactly; verify Apple recommendations against a real session. (#9)
- [ ] Fix: enqueueing an album/playlist row should expand it into its tracks instead of passing `kind: album` to MusicKit. (#10)
- [ ] Restore direct queue-reorder keys: `J/K` do not work in the main list because every letter is typed as text; queue reordering is currently only reachable from the command menu. (#11)
- [ ] Gentle UX: keymap parity with cliamp's focus cycling (player controls on Tab) — optional. (#12)

## Out of scope (decided)

- Lossless / Hi-Res / Dolby Atmos through this path: Widevine only opens AAC 256; lossless needs FairPlay (offline downloaders, not this player).
- Mouse support — it is a terminal app.
- First-run onboarding wizard.
- Rewriting the UI on another TUI framework.
