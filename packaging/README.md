# Packaging minitone

Four ways out of this tree, all driven from the root `Makefile`:

| Target | Output | Needs |
|---|---|---|
| `make deb` | `dist/minitone_0.5.0_amd64.deb` | `dpkg-deb` |
| `make tarball` | `dist/minitone-0.5.0-linux-amd64.tar.gz` | `tar` |
| `make appimage` | `dist/minitone-0.5.0-x86_64.AppImage` | `appimagetool` (downloaded) |
| `make package` | `.deb` + tarball | as above |

Every package depends on `mpv` and recommends `yt-dlp`; Apple Music needs
`chromium` (or `google-chrome`) and a one-time `minitone --apple-login`. Those
are never bundled — they are external programs exactly like they are for a
`go build` from source.

`VERSION` lives in the `Makefile` and is stamped into the binary through
`-ldflags`, so one bump covers every format below (plus `app.Version` in
`internal/app/app.go` for plain `go build`).

## Debian / Ubuntu (`.deb`)

```bash
make build
make deb
# → dist/minitone_0.5.0_amd64.deb

sudo dpkg -i dist/minitone_*.deb
# if deps are missing:
sudo apt-get install -f
```

Requires `dpkg-deb` (package `dpkg-dev`).

## Arch Linux (AUR)

`packaging/aur/` holds two packages, both at `pkgver=0.5.0`:

| File | Package | Source |
|---|---|---|
| `PKGBUILD` | `minitone` | the tagged tarball, built with `go` |
| `PKGBUILD-bin` | `minitone-bin` | the prebuilt `linux-amd64`/`linux-arm64` release assets |
| `minitone.install` | — | post-install hints for both |

Notes:

- `pkgdesc` mentions Apple Music, and `optdepends` list `chromium` and
  `google-chrome` for it; `mpv` stays the only hard dependency.
- `sha256sums` are `SKIP` until the `v0.5.0` tag and the release assets exist.
  Fill them afterwards with `updpkgsums` (or `curl -sL <url> | sha256sum`, then
  edit the two arrays in `PKGBUILD-bin`).
- `.SRCINFO` / `.SRCINFO-bin` are committed for AUR, and are regenerated with:

  ```bash
  make aur-srcinfo        # needs makepkg
  make aur-check          # no makepkg: compares PKGBUILD vs .SRCINFO only
  ```

  `aur-check` runs `scripts/check-aur-srcinfo.sh`; it is the guard for editing
  the PKGBUILD on a non-Arch machine (order of fields is not checked, so run
  `aur-srcinfo` where you can).
- `make aur-push` copies the files into `~/minitone` and `~/minitone-bin` and
  prints the two `git push` commands; it never pushes by itself.

Local test without a release tag:

```bash
make tarball          # fake the release asset the -bin package wants
cd packaging/aur
makepkg -si           # after adapting source=() to the local tarball
```

## Gentoo (overlay)

`packaging/gentoo/` is a minimal overlay (`metadata/layout.conf`,
`profiles/repo_name`) with two packages:

| Package | What it installs |
|---|---|
| `app-misc/minitone-bin` | the prebuilt `linux-amd64` release asset — the supported one |
| `app-misc/minitone` | built from the tagged tarball with `go-module` + `EGO_SUM` — experimental |

```bash
sudo ln -s /path/to/minitone/packaging/gentoo /var/db/repos/minitone
sudo tee /etc/portage/repos.conf/minitone.conf >/dev/null <<'EOF'
[minitone]
location = /var/db/repos/minitone
masters = gentoo
auto-sync = no
EOF
sudo emerge -av app-misc/minitone-bin
```

No `Manifest` is committed: the hashes depend on the tag tarball and on the
release assets, neither of which exists yet. After tagging, run
`ebuild app-misc/minitone-bin/minitone-bin-0.5.0.ebuild manifest` (and the same
for `app-misc/minitone`) inside the overlay; `packaging/gentoo/README.md` has
the full recipe, the `EGO_SUM` regeneration step and what was verified.

## AppImage

```bash
make appimage
# → dist/minitone-0.5.0-x86_64.AppImage

./dist/minitone-0.5.0-x86_64.AppImage --version      # minitone 0.5.0
./dist/minitone-0.5.0-x86_64.AppImage
# no FUSE (containers, minimal systems):
./dist/minitone-0.5.0-x86_64.AppImage --appimage-extract-and-run --version
```

`scripts/build-appimage.sh` builds a `CGO_ENABLED=0` binary into an AppDir with
`usr/bin/minitone`, a `minitone.desktop` (`Categories=AudioVideo;Audio;Player`,
`Terminal=true`), a 256x256 icon rendered from `assets/icon.svg`, and an
`AppRun` that execs the binary. `appimagetool` is downloaded to
`/tmp/opencode` on first use (`APPIMAGETOOL=` and `APPIMAGE_TOOL_CACHE=` override
that) and the script switches to `APPIMAGE_EXTRACT_AND_RUN=1` when the host
cannot mount AppImages. The output lands in `dist/`, which is gitignored.

Only the binary is bundled: `mpv`, `yt-dlp` and `chromium`/`google-chrome`
remain external and are picked up from `PATH`, so the AppImage plays YouTube,
radio and local files as soon as `mpv` is installed, and Apple Music after
`minitone --apple-login`.

## Generic tarball

```bash
make tarball
# → dist/minitone-0.5.0-linux-amd64.tar.gz   (binary + README.md, flat)
```

## RPM

`packaging/rpm/minitone.spec` is the Fedora/openSUSE spec, at `Version: 0.5.0`.
It points at the `v0.5.0` GitHub tarball and recommends `yt-dlp` and
`google-chrome-stable` (Apple Music needs Widevine). Build it on a Fedora with
Go 1.26.4+ (`rpmbuild -ba packaging/rpm/minitone.spec`). Not built in this
repo's 0.5.0 pass: `rpmbuild` was not available on the build host.

## Release checklist

1. Bump `VERSION` in `Makefile` and `app.Version` in `internal/app/app.go`
2. `make release` (test + vet + `.deb` + tarball) and `make appimage`
3. Tag `vX.Y.Z` and push
4. Upload `dist/*` as GitHub release assets
5. `make aur-srcinfo` and replace the AUR `SKIP` sums with the real ones
6. `ebuild <file> manifest` in `packaging/gentoo` for both packages
7. `make aur-push`, review, `git push` in the two AUR clones
