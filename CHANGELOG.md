# Changelog

All notable changes to `goshot` are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]


## [1.3.0] - 2026-12-20

### Added

- **Multi-Channel Linux Distribution & Packaging:**
  - Added AppStream metadata (`packaging/linux/io.github.qzartec.Goshot.metainfo.xml`) with description, capabilities, screenshots, license, and release history for software centers and AppImageHub indexing.
  - Added GitHub Actions workflows for continuous integration (`.github/workflows/ci.yml`), Debian/Ubuntu `amd64` `.deb` package builds (`.github/workflows/deb.yml`), and universal `x86_64` AppImage builds (`.github/workflows/appimage.yml`) with cached pinned Tesseract/Leptonica compilation.
  - Added Nix Flake support (`flake.nix`) enabling `nix run github:qzartec/goshot` on `x86_64-linux`.
  - Added Fedora COPR source-build RPM spec (`packaging/fedora/copr/goshot.spec`) and Arch Linux AUR recipe (`packaging/aur/PKGBUILD` for `goshot-bin`).

### Changed

- **Fedora Packaging (`scripts/package-fedora.sh`, `packaging/fedora/goshot.spec`):**
  - Bundled and installed `io.github.qzartec.Goshot.metainfo.xml` under `%{_metainfodir}` and updated the default RPM spec version to `1.3.0`.
- **Documentation (`README.md`):**
  - Expanded the installation section to cover Fedora RPM, Debian/Ubuntu `.deb`, universal Linux AppImage, Homebrew tap (`qzartec/tap`), Nix Flake, Arch AUR recipe, portable tarball, and source builds.
  - Added the CI workflow badge and updated the multi-format Linux platform badge.

## [1.2.217] - 2026-12-08

### Added

- **Visual Showcase & Repository Cover Media (`docs/images/`):**
  - Added a custom `goshot` hero banner (`docs/images/hero-banner.png`) and GitHub Social Preview (`docs/images/social-preview.png`) aligned with the launcher emblem and Wayland dark UI aesthetic.
  - Added authentic UI screenshots rendered directly by `goshot` covering the fullscreen annotation editor (`docs/images/editor-overview.png`), offline OCR preview (`docs/images/ocr-preview.png`), 123-language OCR settings manager (`docs/images/ocr-settings.png`), text tool settings popover (`docs/images/tool-settings.png`), 9x9 magnifying eyedropper color picker (`docs/images/color-picker.png`), 84-swatch HEX/RGB/CMYK color palette editor (`docs/images/color-palette.png`), floating Pin window with 5-item history dock (`docs/images/pin-window.png`), and multi-monitor thumbnail picker (`docs/images/monitor-picker.png`).
- **GitHub Issue Chooser Configuration (`.github/ISSUE_TEMPLATE/config.yml`):**
  - Configured structured issue templates with direct links to private GitHub Security Advisories and Fedora release downloads.

### Changed

- **Documentation, Onboarding & Search Optimization (`README.md`, `CONTRIBUTING.md`, `assets/icons/README.md`):**
  - Overhauled `README.md` with the hero banner, status badges, quick navigation, scannable capability matrix, embedded authentic UI screenshots, 60-second quick start (including GNOME `Print` shortcut instructions), Mermaid architecture diagram, complete CLI and keyboard shortcut tables, `settings.json` and environment variable reference, security/privacy overview, and structured FAQ for user clarity and search/generative discoverability.
  - Updated build prerequisites to Go 1.26+ (matching `go.mod`) and synchronized `assets/icons/README.md` with all bundled PNG assets and optional overrides.
- **Fedora Packaging Metadata (`packaging/fedora/goshot.spec`, `packaging/fedora/goshot.desktop`):**
  - Added `Recommends` for `gstreamer1-plugins-good` and `gstreamer1-plugins-bad-free`, expanded desktop search keywords, and synchronized default RPM spec metadata.

## [1.2.216] - 2026-12-08

### Added

- **GitHub Community & Contribution Templates:**
  - Added `SECURITY.md` with supported release versions and private vulnerability reporting instructions via GitHub Security Advisories.
  - Added `CONTRIBUTING.md` covering local build setup, Go formatting/linting, SemVer/changelog expectations, code-only source file policy, and Apache License 2.0 contribution terms.
  - Added GitHub issue templates (`.github/ISSUE_TEMPLATE/bug_report.yml`, `.github/ISSUE_TEMPLATE/feature_request.yml`) and `.github/PULL_REQUEST_TEMPLATE.md`.
- **Fedora Release Packaging (`packaging/fedora/`, `scripts/package-fedora.sh`):**
  - Added FreeDesktop desktop entry (`packaging/fedora/goshot.desktop`) and Fedora RPM spec (`packaging/fedora/goshot.spec`) declaring Fedora runtime dependencies and bundled Tesseract/Leptonica shared libraries.
  - Added `scripts/package-fedora.sh` to assemble portable Fedora release tarballs, optional binary RPM packages, and `SHA256SUMS` manifests under `dist/`.

### Changed

- **Public Documentation Rewrite (English):**
  - Rewrote `README.md` in English covering core features, Fedora installation (portable tarball, RPM, and source builds), CLI commands/flags, editor and Pin shortcuts, custom icon support, known limitations, and Apache License 2.0 terms.
  - Rewrote `assets/icons/README.md` in English with an accurate inventory of all 29 icon filenames loaded by `icons.go` plus desktop launcher packaging details.

## [1.2.215] - 2026-12-08

### Added

- **Automated Comment Policy Enforcement:**
  - Added automated Go checks verifying that all Go, Python, and shell source files remain free of ordinary comments while strictly permitting mandatory Go compiler directives (`//go:build`, `// +build`, `//go:embed`, `//go:generate`, `//export`, `//line`), CGo preamble code blocks, and line-1 script shebangs (`#!/...`).

### Changed

- **Comment-Free Source Code:**
  - Removed ordinary comments and docstrings from all Go, Python, and shell source files without altering runtime behavior, preserving compiler directives, CGo preambles, and script shebangs.
  - Updated `scripts/build-tesseract.sh` `usage()` output to use an inline heredoc instead of reading header comments from `$0`.

## [1.2.214] - 2026-12-08

Initial public release of `goshot` under the Apache License, Version 2.0.

### Added

- **Wayland Screenshot Capture & Multi-Monitor Support:**
  - Native XDG Desktop Portal (`org.freedesktop.portal.Screenshot`) screen capture without X11 or `wlr-screencopy` dependencies.
  - Custom fullscreen Wayland overlay (`xdg_toplevel` + `wl_shm`) with proper `xdg_wm_base.ping`/`pong` handling, `wp_viewporter` fractional scaling, HiDPI UI scaling, and Mutter display layout integration (`goshot monitors`, `goshot full -m N`).
  - Interactive multi-monitor thumbnail picker shown prior to region selection when multiple displays are present.
- **Annotation Editor:**
  - Selection rectangle with 8 resize handles, drag/move support, and live dimension readout.
  - Drawing and annotation tools: pencil, line, arrow, rectangular selection, rectangle, ellipse, marker, editable multi-line text (clickable caret placement, arrow/Home/End navigation, Backspace/Delete, system fonts via `fc-list` with embedded Go Regular fallback), pixelate, color invert, numbered circle counter, move, and undo/redo (capped at 100 snapshots).
  - Adaptive circular toolbar arranged around the selection (bottom, right, top, left, then inside) with smooth `wl_surface.frame` hover scaling, reduced-motion support, tooltips, tool settings popover, 8-color palette, and built-in magnifying eyedropper color picker.
  - Persistent user preferences stored in `$XDG_CONFIG_HOME/goshot/settings.json`.
  - Optional external PNG icon sets (`assets/icons/`, `$GOSHOT_ICONS`, `~/.local/share/goshot/icons`) with built-in vector fallbacks.
  - Native XKB keyboard layout and compose/dead-key support via optional `libxkbcommon.so.0` (`dlopen`) with built-in fallback.
- **Floating Pin Window (`goshot pin`):**
  - Always-on-top frameless Wayland window with system move, edge resize handles, double-click/Esc/button close, right-click context menu (Copy, Save, Rotate Left/Right, Opacity -/+, Close), and 5-item persistent Pin history (`$XDG_PICTURES_DIR/goshot/pins`).
- **Offline Local OCR:**
  - Local C-API integration with pinned Tesseract 5.5.4 and Leptonica 1.87.0 (`scripts/build-tesseract.sh`, `scripts/build-goshot.sh`, `$ORIGIN/lib` RUNPATH).
  - In-editor OCR Settings panel with 123-language catalog (`tesseract-ocr/tessdata_fast`), search, multi-language selection, on-demand HTTPS downloads with SHA-256 verification, model deletion, interactive recognized-text preview/selection, and UTF-8 clipboard copy.
- **Barcode & QR Recognition:**
  - Built-in decoding for QR Code, Data Matrix, Aztec, UPC/EAN, Code 128, Code 93, Code 39, ITF, Codabar, and RSS-14 directly from the selected region using one-shot Wayland wakes.
- **Window Capture & MP4 Video Recording:**
  - Portal/PipeWire window capture gallery (`goshot window`, `--raw`) with keyboard navigation, proportional preview, and pixel-exact `GstVideoCropMeta` cropping.
  - Screen and window recording (`goshot record` and editor Video action) producing H.264 Baseline / AAC-LC MP4 with encoder fallbacks (`x264enc`/`openh264enc`/`vah264enc`, `fdkaacenc`/`avenc_aac`/`voaacenc`), transparent monitor recording outline, Pause/Resume/Stop controls (XWayland floating bar, tray, or persistent notifications), atomic file replacement, and configurable duration limit (default 30 minutes).
- **Session Lifecycle & Diagnostics:**
  - Exclusive capture session handling via `XDG_RUNTIME_DIR`, 10-minute inactivity timeout with 30-second countdown (paused during text input, dialogs, and downloads), `goshot doctor` environment diagnostics, clipboard retry support, and exclusive `0600` file creation.
- **Licensing, Versioning & Release Infrastructure:**
  - Apache License 2.0 release files: canonical `LICENSE`, `NOTICE` (Copyright 2026 Andrey Filatov (Qzartec)), and `THIRD_PARTY_LICENSES.md` with full dependency inventory and verbatim third-party notices.
  - Single-source `VERSION` file embedded via `version.go`, `scripts/build-goshot.sh` with SemVer/changelog validation and `--bump patch|minor|major`, and automated policy tests (`version_test.go`).
  - Comprehensive stability, concurrency, memory-safety, and edge-case regression test suite.

### Security

- Symlink/TOCTOU hardening for OCR model verification (`O_RDONLY|O_NOFOLLOW|O_NONBLOCK|O_CLOEXEC` and `io.LimitReader`), `os.Lstat` regular-file checks in `doctor`, `O_NOFOLLOW|O_CLOEXEC` with `EINTR`-safe `flockRetry` on lock files, and regular-file destination checks (`regularDestination`) before replacing recorded MP4 files.
- Bounded memory, cache, and I/O limits across font parsing (`parsedFonts`), face caching (`faceCache2`), scaled icons (`iconAsset.scaled`), undo history, recorder child logs (`limitedBuffer`), and PNG reads (`portalPNGMaxBytes`), along with guaranteed Wayland proxy (`delete_id`) and `wl_shm`/`mmap` buffer cleanup.
