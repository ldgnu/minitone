#!/usr/bin/env bash
# Check that packaging/aur/.SRCINFO{,-bin} still describe packaging/aur/PKGBUILD{,-bin}.
#
# `makepkg --printsrcinfo` is the real generator (make aur-srcinfo); this script
# is for machines without makepkg (CI, Gentoo, macOS): it compares the field
# values of each PKGBUILD with its committed .SRCINFO, ignoring order. It cannot
# judge the *order* makepkg would emit, so regenerate with makepkg when you can.
set -euo pipefail

AUR_DIR="$(cd "$(dirname "$0")/../packaging/aur" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

check() {
	local pkgbuild=$1 srcinfo=$2
	(
		CARCH=x86_64
		# shellcheck disable=SC1090
		source "${AUR_DIR}/${pkgbuild}"
		for v in pkgdesc pkgver pkgrel epoch url license arch makedepends checkdepends \
			depends optdepends provides conflicts replaces source sha256sums \
			source_x86_64 sha256sums_x86_64 source_aarch64 sha256sums_aarch64; do
			[[ -n ${!v+x} ]] || continue
			if [[ $(declare -p "$v") == "declare -a"* ]]; then
				declare -n ref="$v"
				for item in "${ref[@]}"; do
					printf '%s = %s\n' "$v" "$item"
				done
			else
				printf '%s = %s\n' "$v" "${!v}"
			fi
		done
	) | sort >"${tmp}/${pkgbuild}.pkg"

	sed -n '2,$p' "${AUR_DIR}/${srcinfo}" |
		sed '/^[[:space:]]*$/d' |
		sed 's/^\t//' |
		grep -v '^pkgname = ' |
		sort >"${tmp}/${pkgbuild}.src"

	if diff -u "${tmp}/${pkgbuild}.src" "${tmp}/${pkgbuild}.pkg"; then
		echo "ok: ${pkgbuild} matches ${srcinfo}"
	else
		echo "error: ${srcinfo} is stale; run 'make aur-srcinfo' (needs makepkg)" >&2
		return 1
	fi
}

check PKGBUILD .SRCINFO
check PKGBUILD-bin .SRCINFO-bin
