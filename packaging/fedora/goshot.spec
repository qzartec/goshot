%global debug_package %{nil}
%global __provides_exclude_from ^%{_libexecdir}/goshot/lib/.*\.so.*$
%global __requires_exclude ^(libtesseract\.so.*|libleptonica\.so.*)$

Name:           goshot
Version:        %{?goshot_version}%{!?goshot_version:1.3.0}
Release:        1%{?dist}
Summary:        Wayland-native screenshot editor, offline OCR, Pin window, and MP4 recorder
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
Recommends:     gstreamer1-plugins-good
Recommends:     gstreamer1-plugins-bad-free

%description
goshot is a Wayland-native screenshot annotation editor, floating Pin window,
offline Tesseract OCR reader, QR/barcode decoder, and PipeWire MP4 screen
recorder for Linux desktops. It captures monitors and windows via the XDG
Desktop Portal without X11, wlr-screencopy, or shell extensions, bundles
pinned Tesseract and Leptonica shared libraries for 100% local OCR, and records
H.264/AAC MP4 video via PipeWire and GStreamer.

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

install -d -m 0755 %{buildroot}%{_metainfodir}
install -m 0644 io.github.qzartec.Goshot.metainfo.xml %{buildroot}%{_metainfodir}/io.github.qzartec.Goshot.metainfo.xml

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
%{_metainfodir}/io.github.qzartec.Goshot.metainfo.xml
%{_datadir}/icons/hicolor/128x128/apps/goshot.png

%changelog
* Sun Dec 20 2026 Andrey Filatov <qzartec@users.noreply.github.com> - 1.3.0-1
- Add AppStream metainfo and expand multi-channel Linux packaging

* Tue Dec 08 2026 Andrey Filatov <qzartec@users.noreply.github.com> - 1.2.217-1
- Add GStreamer codec Recommends and expand package metadata and documentation

* Tue Dec 08 2026 Andrey Filatov <qzartec@users.noreply.github.com> - 1.2.215-1
- Initial Fedora RPM package with bundled Tesseract and Leptonica shared libraries
