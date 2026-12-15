# Copyright 1999-2026 Gentoo Authors
# Distributed under the terms of the GNU General Public License v2

# Experimental: builds from the tagged source with go-module's deprecated
# EGO_SUM mechanism (one distfile per module, fetched from mirror://goproxy).
# The -bin package is the supported one. See README.md in this overlay.
EAPI=8

inherit go-module optfeature

DESCRIPTION="Terminal music player for YouTube, radio, Navidrome, local files and Apple Music"
HOMEPAGE="https://github.com/ldgnu/minitone"
SRC_URI="https://github.com/ldgnu/minitone/archive/refs/tags/v${PV}.tar.gz -> ${P}.tar.gz"

S="${WORKDIR}/${P}"

LICENSE="MIT"
SLOT="0"
KEYWORDS="~amd64 ~arm64"

RDEPEND="media-video/mpv"
BDEPEND=">=dev-lang/go-1.26 app-arch/unzip"

# Generated from go.sum with:
#   awk '{print "\t\"" $1 " " $2 "\""}' go.sum
EGO_SUM=(
	"github.com/aymanbagabas/go-osc52/v2 v2.0.1"
	"github.com/aymanbagabas/go-osc52/v2 v2.0.1/go.mod"
	"github.com/charmbracelet/bubbletea v1.3.10"
	"github.com/charmbracelet/bubbletea v1.3.10/go.mod"
	"github.com/charmbracelet/colorprofile v0.2.3-0.20250311203215-f60798e515dc"
	"github.com/charmbracelet/colorprofile v0.2.3-0.20250311203215-f60798e515dc/go.mod"
	"github.com/charmbracelet/lipgloss v1.1.0"
	"github.com/charmbracelet/lipgloss v1.1.0/go.mod"
	"github.com/charmbracelet/x/ansi v0.10.1"
	"github.com/charmbracelet/x/ansi v0.10.1/go.mod"
	"github.com/charmbracelet/x/cellbuf v0.0.13-0.20250311204145-2c3ea96c31dd"
	"github.com/charmbracelet/x/cellbuf v0.0.13-0.20250311204145-2c3ea96c31dd/go.mod"
	"github.com/charmbracelet/x/term v0.2.1"
	"github.com/charmbracelet/x/term v0.2.1/go.mod"
	"github.com/chromedp/cdproto v0.0.0-20260714215040-dc233986426f"
	"github.com/chromedp/cdproto v0.0.0-20260714215040-dc233986426f/go.mod"
	"github.com/chromedp/chromedp v0.16.0"
	"github.com/chromedp/chromedp v0.16.0/go.mod"
	"github.com/chromedp/sysutil v1.1.0"
	"github.com/chromedp/sysutil v1.1.0/go.mod"
	"github.com/erikgeiser/coninput v0.0.0-20211004153227-1c3628e74d0f"
	"github.com/erikgeiser/coninput v0.0.0-20211004153227-1c3628e74d0f/go.mod"
	"github.com/go-json-experiment/json v0.0.0-20260623181947-01eb4420fa68"
	"github.com/go-json-experiment/json v0.0.0-20260623181947-01eb4420fa68/go.mod"
	"github.com/gobwas/httphead v0.1.0"
	"github.com/gobwas/httphead v0.1.0/go.mod"
	"github.com/gobwas/pool v0.2.1"
	"github.com/gobwas/pool v0.2.1/go.mod"
	"github.com/gobwas/ws v1.4.0"
	"github.com/gobwas/ws v1.4.0/go.mod"
	"github.com/godbus/dbus/v5 v5.2.2"
	"github.com/godbus/dbus/v5 v5.2.2/go.mod"
	"github.com/godbus/dbus/v5 v5.2.3"
	"github.com/godbus/dbus/v5 v5.2.3/go.mod"
	"github.com/jfreymuth/pulse v0.1.2"
	"github.com/jfreymuth/pulse v0.1.2/go.mod"
	"github.com/lucasb-eyer/go-colorful v1.2.0"
	"github.com/lucasb-eyer/go-colorful v1.2.0/go.mod"
	"github.com/mattn/go-isatty v0.0.20"
	"github.com/mattn/go-isatty v0.0.20/go.mod"
	"github.com/mattn/go-localereader v0.0.1"
	"github.com/mattn/go-localereader v0.0.1/go.mod"
	"github.com/mattn/go-runewidth v0.0.16"
	"github.com/mattn/go-runewidth v0.0.16/go.mod"
	"github.com/muesli/ansi v0.0.0-20230316100256-276c6243b2f6"
	"github.com/muesli/ansi v0.0.0-20230316100256-276c6243b2f6/go.mod"
	"github.com/muesli/cancelreader v0.2.2"
	"github.com/muesli/cancelreader v0.2.2/go.mod"
	"github.com/muesli/termenv v0.16.0"
	"github.com/muesli/termenv v0.16.0/go.mod"
	"github.com/rivo/uniseg v0.2.0/go.mod"
	"github.com/rivo/uniseg v0.4.7"
	"github.com/rivo/uniseg v0.4.7/go.mod"
	"github.com/xo/terminfo v0.0.0-20220910002029-abceb7e1c41e"
	"github.com/xo/terminfo v0.0.0-20220910002029-abceb7e1c41e/go.mod"
	"golang.org/x/exp v0.0.0-20220909182711-5c715a9e8561"
	"golang.org/x/exp v0.0.0-20220909182711-5c715a9e8561/go.mod"
	"golang.org/x/sys v0.0.0-20210809222454-d867a43fc93e/go.mod"
	"golang.org/x/sys v0.6.0/go.mod"
	"golang.org/x/sys v0.36.0"
	"golang.org/x/sys v0.36.0/go.mod"
	"golang.org/x/sys v0.47.0"
	"golang.org/x/sys v0.47.0/go.mod"
	"golang.org/x/text v0.3.8"
	"golang.org/x/text v0.3.8/go.mod"
)
go-module_set_globals
SRC_URI+=" ${EGO_SUM_SRC_URI}"

src_compile() {
	export CGO_ENABLED=0
	ego build \
		-buildmode=pie \
		-trimpath \
		-ldflags="-s -w -X github.com/ldgnu/minitone/internal/app.Version=${PV}" \
		-o minitone ./cmd/minitone/
}

src_test() {
	ego test -short ./...
}

src_install() {
	dobin minitone
	dodoc README.md
}

pkg_postinst() {
	optfeature "YouTube search and stream resolve" net-misc/yt-dlp
	optfeature "Apple Music playback (hidden Chromium over CDP)" www-client/chromium www-client/google-chrome
	elog "Apple Music needs a one-time sign-in in a visible browser: minitone --apple-login"
}
