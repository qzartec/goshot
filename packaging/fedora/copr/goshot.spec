%global debug_package %{nil}

Name:           goshot
Version:        1.3.0
Release:        1%{?dist}
Summary:        Wayland-native screenshot editor, offline OCR, Pin window, and MP4 recorder
License:        Apache-2.0
URL:            https://github.com/qzartec/goshot
Source0:        https://github.com/qzartec/goshot/archive/refs/tags/v%{version}.tar.gz#/%{name}-%{version}.tar.gz

BuildRequires:  golang >= 1.26
BuildRequires:  gcc
BuildRequires:  gcc-c++
BuildRequires:  pkgconf-pkg-config
BuildRequires:  tesseract-devel
BuildRequires:  leptonica-devel
BuildRequires:  desktop-file-utils
BuildRequires:  libappstream-glib

Requires:       wl-clipboard
Requires:       zenity
Requires:       python3-gobject
Requires:       gtk3
Requires:       gstreamer1
Requires:       pipewire-gstreamer
Requires:       fontconfig
Requires:       pulseaudio-utils
Requires:       libxkbcommon
Recommends:     gstreamer1-plugins-good
Recommends:     gstreamer1-plugins-bad-free

%description
goshot is a Wayland-native screenshot annotation editor, floating Pin window,
offline Tesseract OCR reader, QR/barcode decoder, and PipeWire MP4 screen
recorder for Linux desktops. It captures monitors and windows via the XDG
Desktop Portal without XWayland or shell extensions, runs 100% local OCR via
Tesseract and Leptonica, and records H.264/AAC MP4 video via PipeWire and
GStreamer.

%prep
%autosetup -n %{name}-%{version}

%build
CGO_ENABLED=1 go build -buildvcs=false -o goshot .

%install
install -Dm0755 goshot %{buildroot}%{_bindir}/goshot
install -Dm0644 packaging/fedora/goshot.desktop %{buildroot}%{_datadir}/applications/goshot.desktop
desktop-file-validate %{buildroot}%{_datadir}/applications/goshot.desktop
install -Dm0644 packaging/linux/io.github.qzartec.Goshot.metainfo.xml %{buildroot}%{_metainfodir}/io.github.qzartec.Goshot.metainfo.xml
install -Dm0644 assets/icons/launcher.png %{buildroot}%{_datadir}/icons/hicolor/128x128/apps/goshot.png

%files
%license LICENSE NOTICE THIRD_PARTY_LICENSES.md
%doc README.md CHANGELOG.md
%{_bindir}/goshot
%{_datadir}/applications/goshot.desktop
%{_metainfodir}/io.github.qzartec.Goshot.metainfo.xml
%{_datadir}/icons/hicolor/128x128/apps/goshot.png

%changelog
* Sun Dec 20 2026 Andrey Filatov <qzartec@users.noreply.github.com> - 1.3.0-1
- Add Fedora COPR source-build spec with AppStream metainfo
