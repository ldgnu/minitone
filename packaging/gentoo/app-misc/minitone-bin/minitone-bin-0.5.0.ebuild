# Copyright 1999-2026 Gentoo Authors
# Distributed under the terms of the GNU General Public License v2

EAPI=8

inherit optfeature

DESCRIPTION="Terminal music player for YouTube, radio, Navidrome, local files and Apple Music"
HOMEPAGE="https://github.com/ldgnu/minitone"
# Prebuilt release asset built by `make tarball`; it is a flat tarball holding
# the binary and README.md, so S is WORKDIR.
SRC_URI="https://github.com/ldgnu/minitone/releases/download/v${PV}/minitone-${PV}-linux-amd64.tar.gz -> ${P}.tar.gz"

S="${WORKDIR}"

LICENSE="MIT"
SLOT="0"
KEYWORDS="~amd64"
# GitHub release assets are not carried by the Gentoo mirrors.
RESTRICT="mirror"

RDEPEND="media-video/mpv"
BDEPEND=""

QA_PREBUILT="usr/bin/minitone"

src_install() {
	dobin minitone
	dodoc README.md
}

pkg_postinst() {
	optfeature "YouTube search and stream resolve" net-misc/yt-dlp
	optfeature "Apple Music playback (hidden Chromium over CDP)" www-client/chromium www-client/google-chrome
	elog "Apple Music needs a one-time sign-in in a visible browser: minitone --apple-login"
}
