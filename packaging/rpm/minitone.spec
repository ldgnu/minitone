Name:           minitone
Version:        0.5.0
Release:        1%{?dist}
Summary:        TUI music player for YouTube, Radio Browser, Navidrome, local files and Apple Music
%global debug_package %{nil}

License:        MIT
URL:            https://github.com/ldgnu/minitone
# The downloaded tarball is named minitone-%{version}.tar.gz, so
# %setup -q -n minitone-%{version} finds the extracted directory.
Source0:        https://github.com/ldgnu/minitone/archive/refs/tags/v%{version}.tar.gz

# go.mod requires golang 1.26.4; Fedora stable may still ship an older
# toolchain, so build on a release that has it (or with an updated golang).
BuildRequires:  golang >= 1.26.4
Requires:       mpv
Recommends:     yt-dlp
# Apple Music needs a Chromium with Widevine; Fedora's Chromium lacks it,
# so Google Chrome is recommended (or set AMTUI_CHROME to another browser).
Recommends:     google-chrome-stable

%description
minitone is a single-binary terminal music player with a unified search
across YouTube, Radio Browser, Navidrome (Subsonic), a local library,
favorites and Apple Music. It exposes Apple Music catalogue, playlists and
liked songs through MusicKit in a hidden Chromium over CDP (AAC 256), and
plays everything else through mpv. Includes fuzzy search, multiple themes,
a queue with shuffle/repeat, autoplay, playlists, history, an equalizer
and a cover grid.

%prep
%setup -q -n %{name}-%{version}

%build
export CGO_ENABLED=0
go build -ldflags="-s -w -X github.com/ldgnu/minitone/internal/app.Version=%{version}" \
    -o minitone ./cmd/minitone/

%install
install -Dm755 minitone %{buildroot}%{_bindir}/minitone
install -Dm644 README.md %{buildroot}%{_datadir}/doc/%{name}/README.md
install -Dm644 LICENSE %{buildroot}%{_datadir}/licenses/%{name}/LICENSE

%files
%{_bindir}/minitone
%{_datadir}/doc/%{name}/README.md
%{_datadir}/licenses/%{name}/LICENSE

%changelog
* Mon Dec 14 2026 ldgnu <ldgnu@users.noreply.github.com> - 0.5.0-1
- Apple Music source (MusicKit through hidden Chromium/CDP, AAC 256)
- single-binary TUI with unified search, playlists, EQ, cover grid and
  big player
- refresh summary, description, Source0 and dependencies for 0.5.0
* Fri Jul 10 2026 ldgnu <ldgnu@users.noreply.github.com> - 0.2.5-1
- action shortcuts moved to Ctrl (ctrl+t theme, ctrl+f fav, ctrl+h hist,
  ctrl+j queue, ctrl+s stop, ctrl+n/p next/prev, ctrl+m mute, ctrl+r repeat,
  ctrl+u shuffle, ctrl+v video, ctrl+/ help); esc returns back
- footer bar with shortcuts and info
- YouTube video mode: ctrl+v plays videos with video in mpv
* Fri Jul 10 2026 ldgnu <ldgnu@users.noreply.github.com> - 0.2.3-1
- all letters type in search; single-key shortcuts work with empty box
* Fri Jul 10 2026 ldgnu <ldgnu@users.noreply.github.com> - 0.2.2-1
- terminal (system) theme uses default fg; type j/k in search
* Fri Jul 10 2026 ldgnu <ldgnu@users.noreply.github.com> - 0.2.1-1
- fix typing j/k in search
* Fri Jul 10 2026 ldgnu <ldgnu@users.noreply.github.com> - 0.2.0-1
- multi-source TUI player (YouTube, Radio, Navidrome, library)
