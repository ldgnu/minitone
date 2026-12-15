#!/usr/bin/env bash
# Build dist/minitone-<version>-x86_64.AppImage.
#
# The AppImage bundles ONE file: the minitone binary. mpv (playback), yt-dlp
# (YouTube) and chromium/google-chrome (Apple Music) stay external on purpose —
# they are large, licensed differently and the user usually already has them.
# `minitone` finds them on PATH like it does from a distro package; nothing in
# the AppDir shadows them.
#
# Usage: scripts/build-appimage.sh [version]
#   version defaults to VERSION in the Makefile.
#
# Environment:
#   APPIMAGE_TOOL_CACHE  where to keep appimagetool (default /tmp/opencode)
#   APPIMAGETOOL         path to an existing appimagetool, skips the download
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

APP=minitone
VERSION="${1:-$(sed -n 's/^VERSION[[:space:]]*:=[[:space:]]*//p' Makefile | head -1)}"
[[ -n "${VERSION}" ]] || { echo "could not read VERSION from the Makefile" >&2; exit 1; }

HOST_ARCH="$(uname -m)"
case "${HOST_ARCH}" in
	x86_64|amd64) APPIMAGE_ARCH=x86_64; GOARCH=amd64 ;;
	aarch64|arm64) APPIMAGE_ARCH=aarch64; GOARCH=arm64 ;;
	*) echo "unsupported arch ${HOST_ARCH} (AppImage targets x86_64/aarch64)" >&2; exit 1 ;;
esac

DIST="${ROOT}/dist"
APPDIR="${DIST}/${APP}.AppDir"
OUT="${DIST}/${APP}-${VERSION}-${APPIMAGE_ARCH}.AppImage"
TOOL_CACHE="${APPIMAGE_TOOL_CACHE:-/tmp/opencode}"
TOOL="${APPIMAGETOOL:-${TOOL_CACHE}/appimagetool-${APPIMAGE_ARCH}.AppImage}"

echo "==> ${APP} ${VERSION} (${APPIMAGE_ARCH})"

rm -rf "${APPDIR}"
mkdir -p "${APPDIR}/usr/bin" \
	"${APPDIR}/usr/share/applications" \
	"${APPDIR}/usr/share/icons/hicolor/256x256/apps"

# 1. the binary, statically linked and version-stamped the same way `make build`
#    does it; CGO off so the AppImage does not depend on the host libc.
echo "==> go build"
CGO_ENABLED=0 go build -trimpath \
	-ldflags="-s -w -X github.com/ldgnu/minitone/internal/app.Version=${VERSION}" \
	-o "${APPDIR}/usr/bin/${APP}" ./cmd/minitone/

# 2. icon: 256x256 is what the hicolor theme and appimagetool want. Render it
#    from assets/icon.svg when rsvg-convert is around, otherwise use the
#    committed PNG, otherwise make a plain placeholder so the build never stops
#    on a missing asset.
ICON="${APPDIR}/usr/share/icons/hicolor/256x256/apps/${APP}.png"
if [[ -f assets/icon.svg ]] && command -v rsvg-convert >/dev/null; then
	echo "==> icon from assets/icon.svg"
	rsvg-convert -w 256 -h 256 -o "${ICON}" assets/icon.svg
elif [[ -f assets/icon.png ]]; then
	echo "==> icon from assets/icon.png"
	cp assets/icon.png "${ICON}"
else
	echo "==> icon placeholder"
	python3 - "$ICON" <<'PY'
import struct, sys, zlib
w = h = 256
row = b"\x00" + bytes((26, 27, 38, 255)) * w
raw = b"".join(row for _ in range(h))
def chunk(t, d):
    return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d) & 0xFFFFFFFF)
png = (b"\x89PNG\r\n\x1a\n"
       + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 6, 0, 0, 0))
       + chunk(b"IDAT", zlib.compress(raw, 9))
       + chunk(b"IEND", b""))
open(sys.argv[1], "wb").write(png)
PY
fi

# 3. desktop entry. Terminal=true because the UI is a TUI, and the category
#    string is the one freedesktop defines for players.
cat > "${APPDIR}/usr/share/applications/${APP}.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=minitone
GenericName=Music Player
Comment=Terminal music player for YouTube, radio, Navidrome, local files and Apple Music
Exec=${APP}
Icon=${APP}
Terminal=true
Categories=AudioVideo;Audio;Player;
Keywords=music;audio;player;terminal;tui;youtube;radio;navidrome;apple;
StartupNotify=false
EOF

# 4. AppRun and the root-level copies appimagetool expects.
cat > "${APPDIR}/AppRun" <<'EOF'
#!/bin/sh
# Run the bundled binary; args are passed through untouched.
HERE="$(dirname "$(readlink -f "$0")")"
exec "${HERE}/usr/bin/minitone" "$@"
EOF
chmod +x "${APPDIR}/AppRun"
ln -sf "usr/share/applications/${APP}.desktop" "${APPDIR}/${APP}.desktop"
ln -sf "usr/share/icons/hicolor/256x256/apps/${APP}.png" "${APPDIR}/${APP}.png"
ln -sf "${APP}.png" "${APPDIR}/.DirIcon"

# 5. appimagetool, fetched once into the cache. The AppImage runtime needs FUSE
#    to mount itself; without it (containers, minimal installs) the same binary
#    runs with APPIMAGE_EXTRACT_AND_RUN=1, which extracts to a temp dir first.
if [[ ! -x "${TOOL}" ]]; then
	echo "==> downloading appimagetool to ${TOOL}"
	mkdir -p "$(dirname "${TOOL}")"
	curl -fL --retry 3 -o "${TOOL}" \
		"https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-${APPIMAGE_ARCH}.AppImage"
	chmod +x "${TOOL}"
fi

if "${TOOL}" --version >/dev/null 2>&1; then
	:
else
	echo "==> no FUSE, using APPIMAGE_EXTRACT_AND_RUN=1"
	export APPIMAGE_EXTRACT_AND_RUN=1
fi

echo "==> appimagetool"
ARCH="${APPIMAGE_ARCH}" "${TOOL}" --no-appstream "${APPDIR}" "${OUT}"

rm -rf "${APPDIR}"
echo "==> ${OUT}"
ls -lh "${OUT}"
