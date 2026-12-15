#!/usr/bin/env bash
# Render the README screenshots from the static UI scenarios.
#
# Usage: scripts/render-screenshots.sh [scenario ...]
# Env: THEME (default tokyonight), WIDTH (100), HEIGHT (28)
set -euo pipefail

cd "$(dirname "$0")/.."

THEME="${THEME:-tokyonight}"
WIDTH="${WIDTH:-100}"
HEIGHT="${HEIGHT:-28}"

if [ "$#" -gt 0 ]; then
  scenarios=("$@")
else
  scenarios=(welcome-playing search playing covers artist-page eq help queue)
fi

mkdir -p assets
tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT

for scenario in "${scenarios[@]}"; do
  svg="$tmpdir/screenshot-$scenario.svg"
  png="assets/screenshot-$scenario.png"
  go run ./cmd/minitone --screenshot "$scenario" "$WIDTH" "$HEIGHT" "$THEME" \
    | python3 scripts/ansi2svg.py "$svg"
  rsvg-convert "$svg" -o "$png"
done

python3 - "${scenarios[@]}" <<'EOF'
import os
import struct
import sys

bad = False
for scenario in sys.argv[1:]:
    path = f"assets/screenshot-{scenario}.png"
    if not os.path.isfile(path):
        print(f"MISSING {path}")
        bad = True
        continue
    size = os.path.getsize(path)
    with open(path, "rb") as f:
        header = f.read(24)
    if header[:8] != b"\x89PNG\r\n\x1a\n":
        print(f"NOT A PNG {path}")
        bad = True
        continue
    width, height = struct.unpack(">II", header[16:24])
    print(f"{path}: {width}x{height}, {size} bytes")
    if size <= 20 * 1024:
        print(f"  WARNING: {path} is unexpectedly small")
        bad = True
    if width <= 800:
        print(f"  WARNING: {path} width is too small")
        bad = True
if bad:
    sys.exit(1)
EOF
