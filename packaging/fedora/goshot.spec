%global debug_package %{nil}
%global __provides_exclude_from ^%{_libexecdir}/goshot/lib/.*\.so.*$
%global __requires_exclude ^(libtesseract\.so.*|libleptonica\.so.*)$

Name:           goshot
Version:        %{?goshot_version}%{!?goshot_version:1.2.215}
Release:        1%{?dist}
Summary:        Wayland screenshot annotation editor, local OCR, and screen recorder
License:        Apache-2.0
URL:            https://github.com/qzartec/goshot
Source0:        %{name}-%{version}-linux-%{_arch}-fedora.tar.gz

Requires:       wl-clipboard
Requires:       zenity
Requires:       python3-gobject
Requires:       gtk3
Requires:       gstreamer1
Requires:       pipewire-gstreamer
Requires:       fontconfig
Requires:       pulseaudio-utils
Requires:       libxkbcommon

%description
goshot is a native Wayland screenshot editor, screen recorder, and local OCR
tool for Linux desktops. It captures monitors and windows through the XDG
Desktop Portal, provides an interactive full-screen annotation overlay,
floating pin windows, QR/barcode decoding, local Tesseract OCR, and
PipeWire/GStreamer MP4 screen recording.

%prep
%autosetup -n %{name}-%{version}

%build

%install
install -d -m 0755 %{buildroot}%{_libexecdir}/goshot/lib
install -m 0755 goshot %{buildroot}%{_libexecdir}/goshot/goshot
cp -a lib/libtesseract.so* lib/libleptonica.so* %{buildroot}%{_libexecdir}/goshot/lib/

install -d -m 0755 %{buildroot}%{_bindir}
ln -s ../libexec/goshot/goshot %{buildroot}%{_bindir}/goshot

install -d -m 0755 %{buildroot}%{_datadir}/applications
install -m 0644 goshot.desktop %{buildroot}%{_datadir}/applications/goshot.desktop

install -d -m 0755 %{buildroot}%{_datadir}/icons/hicolor/128x128/apps
install -m 0644 goshot.png %{buildroot}%{_datadir}/icons/hicolor/128x128/apps/goshot.png

%files
%license LICENSE NOTICE THIRD_PARTY_LICENSES.md
%doc README.md CHANGELOG.md
%{_bindir}/goshot
%dir %{_libexecdir}/goshot
%{_libexecdir}/goshot/goshot
%dir %{_libexecdir}/goshot/lib
%{_libexecdir}/goshot/lib/libtesseract.so*
%{_libexecdir}/goshot/lib/libleptonica.so*
%{_datadir}/applications/goshot.desktop
%{_datadir}/icons/hicolor/128x128/apps/goshot.png

%changelog
* Tue Dec 08 2026 Andrey Filatov <qzartec@users.noreply.github.com> - 1.2.215-1
- Initial Fedora RPM package with bundled Tesseract and Leptonica shared libraries
