# minitone Gentoo overlay

A minimal overlay with two packages:

| Package | What it does | Status |
|---|---|---|
| `app-misc/minitone-bin` | Installs the prebuilt `minitone-0.5.0-linux-amd64.tar.gz` release asset | supported |
| `app-misc/minitone` | Builds 0.5.0 from the tagged source tarball | experimental |

`minitone-bin` is the one to use: it is a `dobin minitone; dodoc README.md`
ebuild over a flat tarball, nothing to break. The source ebuild inherits
`go-module` and carries an `EGO_SUM` generated from `go.sum`, which the eclass
itself marks as deprecated (one distfile per module, fetched from
`mirror://goproxy`). It compiles and passes `src_test` (`ego test -short ./...`),
but a dependency tarball hosted next to the release would be the modern
replacement. `KEYWORDS` are `~amd64 ~arm64` for source, `~amd64` for the
prebuilt package because only `linux-amd64` is published.

Runtime dependencies stay external, exactly like every other package of
minitone: `media-video/mpv` is the only hard `RDEPEND`; `net-misc/yt-dlp`,
`www-client/chromium` (or `google-chrome`) are `optfeature`s. Apple Music also
needs a one-time `minitone --apple-login` in a visible browser.

## Add it as an overlay

```bash
# 1. where the overlay lives; any path will do
sudo mkdir -p /var/db/repos/minitone
sudo rsync -a --delete /path/to/minitone/packaging/gentoo/ /var/db/repos/minitone/

# 2. register it
sudo tee /etc/portage/repos.conf/minitone.conf >/dev/null <<'EOF'
[minitone]
location = /var/db/repos/minitone
masters = gentoo
auto-sync = no
EOF
```

From a checkout, a symlink works as well and keeps editing simple:

```bash
sudo mkdir -p /var/db/repos
sudo ln -s /path/to/minitone/packaging/gentoo /var/db/repos/minitone
```

Then:

```bash
emerge --sync                       # optional, refreshes the main tree only
emerge -av app-misc/minitone-bin
```

The overlay is unsynced (`auto-sync = no`), so no `sync-uri` is needed.

## Manifests are not committed

`Manifest` files are deliberately absent: a Manifest needs a hash for the
`v0.5.0` tag tarball and for the release assets, and neither exists until the
tag is pushed and `make release` uploads the artifacts. Committing hashes for
files that do not exist yet would either be wrong or would pin a local build.

After the tag and the release assets exist, generate them once from the
overlay directory:

```bash
cd /var/db/repos/minitone
ebuild app-misc/minitone-bin/minitone-bin-0.5.0.ebuild manifest
ebuild app-misc/minitone/minitone-0.5.0.ebuild manifest
# or, with dev-util/pkgdev installed:
pkgdev manifest
```

`app-misc/minitone` pulls ~66 distfiles (the tag tarball plus one `.mod`/`.zip`
per module); the ebuild's `EGO_SUM` list is what produces them.

Until a Manifest exists, `emerge` refuses the package with "Manifest not
found". For a quick local try before the tag, copy the artifacts into
`DISTDIR` under the names used by `SRC_URI` (`minitone-bin-0.5.0.tar.gz`,
`minitone-0.5.0.tar.gz`) and run `ebuild <ebuild> manifest`, which hashes
whatever is already in `DISTDIR` instead of downloading.

## Keeping it in sync with a new version

1. `packaging/gentoo/app-misc/minitone/minitone-YYYY.MM.DD.ebuild` — new file,
   bump `EGO_SUM` if `go.sum` changed:

   ```bash
   awk '{print "\t\"" $1 " " $2 "\""}' go.sum
   ```

2. Copy it to `minitone-bin-<version>.ebuild`, keeping the `-bin` specifics
   (`S="${WORKDIR}"`, `QA_PREBUILT`, `KEYWORDS="~amd64"`, no `EGO_SUM`).
3. Drop the old ebuild(s), regenerate the Manifest (above).
4. `pkgcheck scan` / `pkgdev manifest` if you have `dev-util/pkgcheck`.

## What was verified here

- `ebuild <file> manifest` for both packages (with local distfiles in
  `DISTDIR`), `bash -n` on both ebuilds.
- `ebuild app-misc/minitone-bin/... unpack` and
  `ebuild app-misc/minitone/... unpack prepare compile test` — the source
  ebuild builds `minitone 0.5.0` and its tests pass with `GOPROXY` pointing at
  the distfiles only.
- Not verified: the `install`/`qmerge` phases (they need root or
  `fakeroot`, which this machine does not have; `dobin`/`dodoc` are the only
  calls) and the real tag tarball hashes.
