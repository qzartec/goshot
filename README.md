# goshot

`goshot` is a Wayland-native screenshot editor, floating Pin window, offline OCR reader, barcode/QR decoder, window capture gallery, and PipeWire MP4 screen recorder written in Go.

It renders its own fullscreen Wayland overlay (`xdg_toplevel` + `wl_shm` + `wp_viewporter`) using the XDG Desktop Portal purely as an authorized frame source, without requiring X11, `wlr-screencopy`, or any GNOME Shell extension.

## Features

- **Wayland-Native Capture**: Captures screens via XDG Desktop Portal (`org.freedesktop.portal.Screenshot`) with full `xdg_wm_base.ping`/`pong` responsiveness, HiDPI scaling, and fractional scaling via `wp_viewporter`.
- **Multi-Monitor Support**: Displays an interactive multi-monitor thumbnail picker before opening the editor when multiple displays are connected. Supports Mutter display layouts (`goshot monitors`, `goshot full -m N`), rotated outputs, and mixed display scales.
- **Annotation Editor**:
  - Resizable selection rectangle with 8 handles, drag-to-move, and live pixel dimensions.
  - Drawing and annotation tools: pencil, line, arrow, rectangular selection, rectangle, ellipse, marker, editable multi-line text, pixelate, color invert, numbered circle counter, move, and undo/redo (up to 100 steps).
  - System font selector via `fc-list` (with embedded fallback font), clickable caret placement, arrow/`Home`/`End` navigation, and `Backspace`/`Delete` editing on any previously placed text annotation.
  - Native XKB keyboard layouts, AltGr, and compose/dead keys via `libxkbcommon.so.0` (with built-in fallback).
- **Adaptive Circular Toolbar & Color Picker**:
  - Arranges circular tool buttons around the selection (bottom, right, top, left, then inside) with smooth `wl_surface.frame` hover scaling, tooltips, and reduced-motion support (`GOSHOT_REDUCED_MOTION=1` or desktop animation settings).
  - Right-click any tool button for its settings popover (8-color palette, size slider, font family, and text/counter sizing).
  - Built-in magnifying eyedropper color picker with live pixel zoom and HEX readout.
  - Preferences persist in `$XDG_CONFIG_HOME/goshot/settings.json`.
- **Floating Pin Window (`goshot pin`)**:
  - Frameless floating Wayland window with drag-to-move, edge resize handles, and a right-click context menu (`Copy`, `Save`, `Rotate Left`, `Rotate Right`, `Opacity -`, `Opacity +`, `Close`).
  - Persistent 5-item Pin history stored in `$XDG_PICTURES_DIR/goshot/pins` with thumbnail switching on the left edge.
- **Offline Local OCR**:
  - Local C-API integration with pinned **Tesseract 5.5.4** and **Leptonica 1.87.0** — screenshots and recognized text never leave your machine.
  - Automatically analyzes the visible cropped region (pixelated areas remain redacted) and copies UTF-8 text to the clipboard on left-click.
  - Right-click the OCR button to open OCR Settings: browse, search, and download any of **123 official `tesseract-ocr/tessdata_fast` language models** on demand with SHA-256 verification and offline storage in `$XDG_DATA_HOME/goshot/tesseract/tessdata` (override with `GOSHOT_TESSDATA`).
- **QR & Barcode Decoding**:
  - Built-in offline decoding of QR Code, Data Matrix, Aztec, UPC/EAN, Code 128, Code 93, Code 39, ITF, Codabar, and RSS-14 directly from the selected area.
- **Window Capture & MP4 Video Recording**:
  - Interactive Portal/PipeWire window capture gallery (`goshot window`, or `Space` in the empty editor/monitor picker) with keyboard navigation, bounded preview, and pixel-exact `GstVideoCropMeta` cropping.
  - Screen and window recording (`goshot record` or the editor Video button) producing H.264 Baseline / AAC-LC MP4 with encoder fallbacks (`x264enc` -> `openh264enc` -> `vah264enc`; `fdkaacenc` -> `avenc_aac` -> `voaacenc`), transparent orange recording outline, Pause/Resume/Stop controls (floating bar, tray, or persistent desktop notification), atomic file replacement, and configurable duration limit (`recording_limit_seconds` in `settings.json`, default 30 minutes).
- **Session Safety & Diagnostics**:
  - Exclusive capture session lock in `XDG_RUNTIME_DIR` (starting a new capture replaces an idle editor/picker while keeping Pin windows and active recordings intact).
  - 10-minute inactivity timeout with a 30-second countdown (paused during text input, dialogs, and OCR downloads; Pin windows never time out).
  - New PNG and MP4 files are created with `0600` permissions; built-in `goshot doctor` inspects portal, clipboard, display, OCR, and recording dependencies.

## Installation on Fedora

### Runtime Dependencies

Install the runtime packages used for clipboard, dialogs, font discovery, XKB layouts, and PipeWire/GStreamer recording:

```bash
sudo dnf install \
  wl-clipboard zenity python3-gobject gtk3 \
  gstreamer1 pipewire-gstreamer gstreamer1-plugins-good gstreamer1-plugins-bad-free \
  fontconfig pulseaudio-utils libxkbcommon
```

### From GitHub Releases (Portable Tarball or RPM)

Download the latest release assets from [GitHub Releases](https://github.com/qzartec/goshot/releases) and verify their checksums with `sha256sum -c SHA256SUMS`.

**Portable tarball:**

```bash
tar -xzf goshot-<VERSION>-linux-x86_64-fedora.tar.gz
cd goshot-<VERSION>
./goshot doctor
./goshot
```

The `goshot` binary uses `$ORIGIN/lib` RUNPATH to load the bundled `libtesseract` and `libleptonica` shared libraries directly from `./lib/` without setting `LD_LIBRARY_PATH`.

**RPM package (when provided in the release):**

```bash
sudo dnf install ./goshot-<VERSION>-1.*.x86_64.rpm
```

### Building from Source

Prerequisites on Fedora: Go 1.24+, `gcc`, `gcc-c++`, `cmake`, `make`, `git`, `pkgconf-pkg-config`, and `zlib-devel`.

`goshot` builds pinned versions of Tesseract 5.5.4 and Leptonica 1.87.0 out-of-source from `tesseract/sources.lock.json` (no system Tesseract headers required):

```bash
git clone https://github.com/qzartec/goshot.git
cd goshot
bash scripts/build-tesseract.sh
bash scripts/build-goshot.sh
```

To build a Fedora portable archive (and RPM if `rpmbuild` is installed) into `dist/`:

```bash
bash scripts/package-fedora.sh
```

For manual Go commands against the local Tesseract prefix:

```bash
. scripts/goshot-env.sh
go build -buildvcs=false -o goshot .
go vet ./...
```

## CLI Usage

```bash
goshot                         # Select monitor (if multiple), then capture region in editor
goshot full                    # Capture all monitors in one frame
goshot full -m 2               # Capture only monitor 2 (see goshot monitors)
goshot full -o ~/shot.png      # Save full-screen capture to a file
goshot window                  # Select an application window and open in editor
goshot window --raw -o win.png # Save a captured window directly without opening editor
goshot record                  # Record a window or monitor to MP4
goshot pin ~/shot.png          # Open an image in a floating Pin window
goshot region -o - | wl-copy   # Write PNG output to stdout
goshot monitors                # Print detected monitor layout and scales
goshot doctor                  # Check portal, clipboard, OCR, and recording dependencies
goshot version                 # Print version
goshot help                    # Print CLI help
```

### Common Flags

| Flag | Description |
|---|---|
| `-m, --monitor N` | For `full`: crop to monitor `N` |
| `-o, --output PATH` | Output file path, directory, or `-` for stdout (`Save` defaults to `~/Pictures/goshot-*.png`) |
| `-c, --clipboard` | Copy result to clipboard (default `true`; pass `--no-clipboard` to disable) |
| `--raw` | For `window`: skip the editor (requires `-o` or clipboard) |
| `--keep` | Keep the portal temporary screenshot file |
| `--open` | Open the saved result in the default image viewer |
| `-d, --delay SEC` | Delay before capture in seconds |
| `-t, --timeout SEC` | Portal timeout in seconds (default: `300` for `region`, `60` for `full`) |
| `-q, --quiet` | Suppress printing the saved file path |

## Keyboard & Mouse Shortcuts

### Editor

| Input | Action |
|---|---|
| `1`–`8`, `9`, `0`, `-`, `=` | Select annotation tool |
| `Ctrl+Z` / `Ctrl+Y` (`Ctrl+Shift+Z`) | Undo / Redo |
| `Ctrl+C` / `Ctrl+S` | Copy to clipboard / Save PNG |
| `Enter` | Accept selection (copy to clipboard) |
| `Esc` | Cancel capture |
| `Space` (empty editor or monitor picker) | Open window capture gallery |
| Right-click (canvas) | Clear selection or exit |
| Right-click (tool button) | Open tool settings (color, size, font) |
| Right-click (OCR button) | Open OCR language settings |
| `T` + click existing text | Edit any previously placed text annotation |
| `←` / `→`, `Home` / `End`, `Backspace` / `Delete` | Move caret and edit text |
| Mouse wheel / `↑` `↓` in font list | Scroll system fonts |
| `Page Up` / `Page Down` | Switch toolbar pages on compact screens |

### Pin Window

| Input | Action |
|---|---|
| Left-click drag (image) | Move Pin window |
| Drag edge handles | Resize Pin window |
| Right-click | Open context menu (`Copy`, `Save`, `Rotate Left`, `Rotate Right`, `Opacity -`, `Opacity +`, `Close`) |
| Double-click / `Esc` / close button | Close Pin window |
| Click left-edge thumbnail | Switch between last 5 pinned images |
| `C` / `S` | Copy PNG / Save to `~/Pictures` |

## Custom Icons

`goshot` embeds a complete icon set and also supports external PNG icon packs (full or partial) loaded from `$GOSHOT_ICONS`, `~/.local/share/goshot/icons`, `<binary dir>/assets/icons`, or `./assets/icons`. Missing icons automatically fall back to embedded icons or built-in vector glyphs.

See [assets/icons/README.md](assets/icons/README.md) for supported filenames, sizing, and style detection.

## Known Limitations

- **Window placement on Wayland**: The Wayland `xdg-shell` protocol does not allow clients to set absolute coordinates for top-level windows; Pin window initial placement and keep-above hints are controlled by the compositor.
- **Mixed-scale multi-monitor fallback**: When displays have different scale factors, monitor layout relies on Mutter D-Bus metadata. If Mutter is unavailable, the overlay falls back safely to the first monitor.
- **System IME**: Native XKB layouts, AltGr, and compose/dead keys are supported via `libxkbcommon.so.0`, while full system IME integration (IBus/Fcitx preedit) is not yet implemented.
- **OCR limits**: Input is bounded to 16 MP with a 15-second recognition deadline; accuracy depends on font clarity, contrast, and scale.
- **Recording audio/codecs**: H.264/AAC availability depends on installed GStreamer plugins on your distribution. If `pactl` or AAC encoders are absent, recording automatically falls back to video-only MP4.
- **Compositor testing**: Primary testing targets GNOME on Wayland (Fedora); behavior on other Wayland compositors may vary.

## License

Copyright 2026 Andrey Filatov (Qzartec).

`goshot` is licensed under the **Apache License, Version 2.0**. See [LICENSE](LICENSE) for the full license text, [NOTICE](NOTICE) for project attributions, and [THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md) for third-party component licenses and notices.
