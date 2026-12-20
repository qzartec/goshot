<p align="center">
  <img src="docs/images/hero-banner.png" alt="goshot — Wayland-native Linux screenshot annotation editor, offline Tesseract OCR reader, floating Pin window, and PipeWire MP4 screen recorder" width="100%">
</p>

<p align="center">
  <a href="https://github.com/qzartec/goshot/actions/workflows/ci.yml"><img src="https://github.com/qzartec/goshot/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/qzartec/goshot/releases"><img src="https://img.shields.io/github/v/release/qzartec/goshot?style=flat-square&amp;color=ff8c00&amp;label=release" alt="Latest Release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-38bdf8?style=flat-square" alt="Apache License 2.0"></a>
  <img src="https://img.shields.io/badge/Go-1.26%2B-00add8?style=flat-square&amp;logo=go&amp;logoColor=white" alt="Go 1.26+">
  <img src="https://img.shields.io/badge/Wayland-XDG%20Desktop%20Portal-22c55e?style=flat-square" alt="Wayland Native via XDG Desktop Portal">
  <img src="https://img.shields.io/badge/OCR-100%25%20Offline%20(123%20languages)-a855f7?style=flat-square" alt="100% Offline Tesseract OCR in 123 languages">
  <img src="https://img.shields.io/badge/Linux%20x86__64-RPM%20%C2%B7%20DEB%20%C2%B7%20AppImage%20%C2%B7%20Homebrew%20%C2%B7%20Nix-51a2da?style=flat-square&amp;logo=linux&amp;logoColor=white" alt="Linux x86_64 RPM, DEB, AppImage, Homebrew, Nix">
</p>

<p align="center">
  <a href="#why-goshot">Why goshot</a> •
  <a href="#screenshots">Screenshots</a> •
  <a href="#quick-start">Quick Start</a> •
  <a href="#installation">Installation</a> •
  <a href="#cli-reference">CLI Reference</a> •
  <a href="#keyboard--mouse-shortcuts">Shortcuts</a> •
  <a href="#architecture">Architecture</a> •
  <a href="#configuration--environment">Configuration</a> •
  <a href="#faq">FAQ</a>
</p>

---

**`goshot`** is an open-source, **Wayland-native screenshot editor, floating Pin window, offline OCR reader, QR/barcode decoder, window capture gallery, and PipeWire MP4 screen recorder for Linux** written in Go.

It captures frames through the standard **XDG Desktop Portal** (`org.freedesktop.portal.Screenshot` and `ScreenCast`) and renders its own hardware-scaled Wayland overlay (`xdg_toplevel` + `wl_shm` + `wp_viewporter`) — requiring **no X11/XWayland fallback, no `wlr-screencopy`, and no GNOME Shell extensions**. Every screenshot, OCR scan, barcode decode, and video recording runs **100% locally** with zero cloud uploads and zero telemetry.

## Why goshot

| Capability | Technical Implementation |
|---|---|
| **Wayland & HiDPI Native** | Direct `xdg_toplevel` + `wl_shm` overlay with `wp_viewporter` fractional scaling, `xdg_wm_base.ping`/`pong`, and Mutter multi-monitor topology (`DP-1` / `HDMI-1`, mixed scales, rotated outputs). |
| **Fast Annotation & Redaction** | 11 tools (pencil, line, arrow, selection, rectangle, ellipse, highlighter, editable multi-line text, pixelation redaction, color invert, numbered step counters), 100-step undo/redo, 84-swatch HEX/RGB/CMYK palette editor, and 9×9 magnifying eyedropper. |
| **100% Offline Local OCR** | Pinned **Tesseract 5.5.4 + Leptonica 1.87.0** via local C-API (`$ORIGIN/lib` RUNPATH). Browse and download any of **123 official `tessdata_fast` language models** on demand with SHA-256 verification. Pixelated areas stay redacted during OCR. |
| **Built-in QR & Barcode Reader** | Instant local decoding for QR Code, Data Matrix, Aztec, UPC/EAN, Code 128, Code 93, Code 39, ITF, Codabar, and RSS-14 directly from your selection. |
| **Floating Pin Windows** | Frameless Wayland reference windows (`goshot pin`) with drag-to-move, edge resize handles, 90° rotation, opacity controls, and a persistent **5-item Pin history dock**. |
| **PipeWire MP4 Recording** | Screen, region, and window capture to **H.264 Baseline / AAC-LC MP4** via PipeWire + GStreamer with encoder fallbacks, optional system audio, transparent recording border, Pause/Resume/Stop controls, and atomic save. |
| **Security & Privacy First** | Zero telemetry, `0600` file permissions on saved media, `O_NOFOLLOW`/`O_CLOEXEC` symlink hardening, exclusive session locking, and built-in `goshot doctor` diagnostics. |

---

## Screenshots

### Fullscreen Wayland Annotation Editor

Capture a region across single or mixed-scale monitors, annotate with precision tools, pixelate sensitive tokens before sharing, and trigger instant offline OCR, QR decoding, Pin, or MP4 video recording from the grouped circular toolbar.

<p align="center">
  <img src="docs/images/editor-overview.png" alt="goshot Wayland annotation editor showing a selected screen region with numbered step counters, red highlight rectangle, pixelated API token redaction, marker highlight, arrow pointing to a QR code, top color palette, bottom annotation tools, and right action toolbar" width="100%">
</p>

### Offline Local OCR & 123-Language Model Manager

Left-click the **OCR** button to extract UTF-8 text straight to your Wayland clipboard with an interactive partial-selection preview. Right-click **OCR** to manage and SHA-256-verify offline `tessdata_fast` language packs.

<table>
  <tr>
    <td width="50%">
      <img src="docs/images/ocr-preview.png" alt="goshot offline OCR recognized text preview overlay allowing partial text selection and clipboard copy on Wayland" width="100%">
      <p align="center"><sub><b>Interactive OCR Preview</b> — Auto-copies UTF-8 text and lets you highlight any substring to re-copy.</sub></p>
    </td>
    <td width="50%">
      <img src="docs/images/ocr-settings.png" alt="goshot OCR Settings modal managing local Tesseract 5.5.4 language models stored in ~/.local/share/goshot/tesseract/tessdata" width="100%">
      <p align="center"><sub><b>OCR Language Settings</b> — Search and install from 123 offline models with SHA-256 integrity checks.</sub></p>
    </td>
  </tr>
</table>

### Tool Popovers, Magnifying Eyedropper & Color Palette Editor

Right-click any annotation tool for font and stroke controls, pick exact pixel colors with the 9×9 magnifying loupe, or right-click any toolbar color swatch to customize it in **HEX, RGB, or CMYK**.

<table>
  <tr>
    <td width="50%">
      <img src="docs/images/tool-settings.png" alt="goshot Text tool settings popover with color swatches, system font selector via fontconfig, and font size slider" width="100%">
      <p align="center"><sub><b>Tool Settings Popover</b> — System fonts via <code>fc-list</code>, live size slider, and persisted defaults.</sub></p>
    </td>
    <td width="50%">
      <img src="docs/images/color-picker.png" alt="goshot built-in 9x9 magnifying eyedropper color picker sampling pixel color #FF8C00 on Wayland" width="100%">
      <p align="center"><sub><b>Magnifying Eyedropper</b> — Pixel-accurate 9×9 zoom loupe with live HEX readout.</sub></p>
    </td>
  </tr>
</table>

<details>
  <summary><b>Preview the 84-Swatch HEX / RGB / CMYK Color Palette Editor</b></summary>
  <br>
  <p align="center">
    <img src="docs/images/color-palette.png" alt="goshot 84-swatch custom color palette editor supporting HEX, RGB, and CMYK color input" width="82%">
  </p>
</details>

### Floating Pin Windows & Multi-Monitor Thumbnail Picker

Keep reference snippets floating on screen with 5-slot persistent history, or pick a display from crisp live thumbnails before launching the overlay on multi-monitor setups.

<table>
  <tr>
    <td width="50%">
      <img src="docs/images/pin-window.png" alt="goshot floating Wayland Pin window with left 5-item history thumbnail dock, orange resize frame, and right-click context menu" width="100%">
      <p align="center"><sub><b>Floating Pin Window</b> — Rotate, adjust opacity, copy/save, and switch across your last 5 pins.</sub></p>
    </td>
    <td width="50%">
      <img src="docs/images/monitor-picker.png" alt="goshot multi-monitor Wayland thumbnail picker showing DP-1 and HDMI-1 displays with keyboard hints" width="100%">
      <p align="center"><sub><b>Multi-Monitor Picker</b> — Live thumbnails for mixed-scale displays; press <code>Space</code> for the window gallery.</sub></p>
    </td>
  </tr>
</table>

---

## Quick Start

1. **Install runtime dependencies** and download the latest RPM or portable tarball from [GitHub Releases](https://github.com/qzartec/goshot/releases).
2. **Verify your Wayland portal, clipboard, OCR, and recording stack:**

   ```bash
   goshot doctor
   ```

3. **Capture and annotate a screen region:**

   ```bash
   goshot
   ```

4. **Bind `goshot` to your `Print` key on GNOME Wayland** *(recommended)*:
   - Open **Settings → Keyboard → View and Customize Shortcuts → Custom Shortcuts**.
   - Click **Add Shortcut** (`+`):
     - **Name:** `goshot Screenshot`
     - **Command:** `goshot` *(or full path `/usr/bin/goshot`)*
     - **Shortcut:** `Print` *(or `Ctrl+Print`)*
   - Optionally add a second shortcut for `goshot record` (e.g., `Shift+Print`) or `goshot window` (e.g., `Alt+Print`).

---

## Installation

### Pre-built Releases & Package Managers

Download verified release artifacts from [GitHub Releases](https://github.com/qzartec/goshot/releases) and verify integrity with `sha256sum -c SHA256SUMS`:

- **Fedora Linux x86_64 (Direct RPM — recommended):**
  ```bash
  sudo dnf install -y https://github.com/qzartec/goshot/releases/download/v1.3.0/goshot-1.3.0-1.fc45.x86_64.rpm
  ```
  Installs `/usr/bin/goshot`, bundled `libtesseract`/`libleptonica` shared libraries under `/usr/libexec/goshot/lib/`, the FreeDesktop launcher (`goshot.desktop`), AppStream metainfo, and the application icon. A source-build spec for Fedora COPR is also included at [`packaging/fedora/copr/goshot.spec`](packaging/fedora/copr/goshot.spec).

- **Debian / Ubuntu / Linux Mint x86_64 (`.deb` package):**
  ```bash
  curl -LO https://github.com/qzartec/goshot/releases/download/v1.3.0/goshot_1.3.0_amd64.deb
  sudo apt install ./goshot_1.3.0_amd64.deb
  ```

- **Linux x86_64 (Universal AppImage — Ubuntu, Debian, Mint, Arch, Fedora):**
  ```bash
  curl -LO https://github.com/qzartec/goshot/releases/download/v1.3.0/goshot-1.3.0-x86_64.AppImage
  chmod +x goshot-1.3.0-x86_64.AppImage
  ./goshot-1.3.0-x86_64.AppImage
  ```

- **Linux x86_64 (Homebrew):**
  ```bash
  brew tap qzartec/tap && brew install goshot
  ```

- **Nix / NixOS (Flake):**
  ```bash
  nix run github:qzartec/goshot
  ```

- **Arch Linux (`AUR` PKGBUILD ready):**
  A `goshot-bin` recipe is provided in [`packaging/aur/PKGBUILD`](packaging/aur/PKGBUILD) and installs from the official release AppImage.

- **Portable Tarball (No Root Required):**
  ```bash
  tar -xzf goshot-1.3.0-linux-x86_64-fedora.tar.gz
  cd goshot-1.3.0
  ./goshot doctor
  ./goshot
  ```
  > **Zero `LD_LIBRARY_PATH` setup:** The `goshot` executable is linked with `$ORIGIN/lib` RUNPATH so it automatically loads its pinned `libtesseract` and `libleptonica` shared libraries directly from `./lib/`.

### Runtime Dependencies

For portable tarballs or AppImages on minimal desktops, make sure the system provides Wayland clipboard integration, dialogs, system fonts, native XKB keyboard layouts, and PipeWire/GStreamer MP4 recording:

```bash
# Fedora
sudo dnf install \
  wl-clipboard zenity python3-gobject gtk3 \
  gstreamer1 pipewire-gstreamer gstreamer1-plugins-good gstreamer1-plugins-bad-free \
  fontconfig pulseaudio-utils libxkbcommon

# Debian / Ubuntu
sudo apt install \
  wl-clipboard zenity python3-gi gir1.2-gtk-3.0 \
  gstreamer1.0-tools gstreamer1.0-pipewire gstreamer1.0-plugins-good gstreamer1.0-plugins-bad \
  fontconfig pulseaudio-utils libxkbcommon0
```

### Build from Source

**Prerequisites on Fedora:** Go 1.26+, `gcc`, `gcc-c++`, `cmake`, `make`, `git`, `pkgconf-pkg-config`, and `zlib-devel`.

`goshot` builds pinned **Tesseract 5.5.4** and **Leptonica 1.87.0** out-of-source from [`tesseract/sources.lock.json`](tesseract/sources.lock.json) — no system Tesseract development headers are required:

```bash
git clone https://github.com/qzartec/goshot.git
cd goshot
bash scripts/build-tesseract.sh
bash scripts/build-goshot.sh
```

To assemble a Fedora portable archive, optional binary RPM (when `rpmbuild` is installed), and `SHA256SUMS` under `dist/`:

```bash
bash scripts/package-fedora.sh
```

To run `go` commands manually against the local Tesseract prefix:

```bash
. scripts/goshot-env.sh
go build -buildvcs=false -o goshot .
go vet ./...
```

---

## Feature Deep Dive

### Annotation Editor & Color Tools
- **Selection & Transform:** Resizable selection rectangle with 8 handles, drag-to-move, live `W × H` pixel readout, and right-click canvas reset.
- **11 Built-in Tools:** Pencil, Line, Arrow, Rectangular Selection, Rectangle, Ellipse, Highlighter/Marker, Editable Multi-Line Text, Pixelate Redaction, Color Invert, and Numbered Circle Counter — backed by a 100-step Undo/Redo history.
- **Rich Text Editing:** System font selector via `fc-list` (with embedded fallback font), clickable caret placement, `←`/`→`/`Home`/`End` navigation, `Backspace`/`Delete`, and re-editing any placed text block.
- **Native Keyboard Input:** Full XKB keyboard layouts, AltGr, and compose/dead keys via `libxkbcommon.so.0` (with built-in fallback).
- **Adaptive Circular Toolbar:** Places color swatches + eyedropper above the selection, annotation tools + undo/redo + size controls below, and action buttons (Close, Save, Copy, Pin, OCR, QR/Barcode, Video) along the right edge, with smooth `wl_surface.frame` hover magnification and reduced-motion support.
- **Custom Palette & Eyedropper:** Customize any of the 7 preset color swatches (plus custom slot) via the 84-swatch HEX/RGB/CMYK palette editor, or sample any on-screen pixel with the 9×9 magnifying loupe.

### Offline Local OCR & Barcode Decoding
- **Local C-API Tesseract 5.5.4 + Leptonica 1.87.0:** Runs completely offline; screenshots never leave your machine.
- **Redaction-Safe Recognition:** Pixelated regions drawn in the editor stay masked in the OCR input snapshot.
- **123 On-Demand Language Models:** Right-click the **OCR** button to search, select, download, or delete official `tesseract-ocr/tessdata_fast` models with SHA-256 verification.
- **Interactive Preview Card:** Left-click **OCR** to copy recognized UTF-8 text immediately and optionally select a specific word or substring from the overlay preview.
- **1D & 2D Barcodes:** Offline decoding for **QR Code, Data Matrix, Aztec, UPC/EAN, Code 128, Code 93, Code 39, ITF, Codabar, and RSS-14**.

### Window Gallery & PipeWire MP4 Screen Recording
- **Window Capture Gallery (`goshot window`):** Press `Space` in the empty editor or monitor picker (or run `goshot window`) to browse live Portal/PipeWire window thumbnails with keyboard navigation and pixel-exact `GstVideoCropMeta` cropping.
- **H.264 / AAC-LC MP4 Recording (`goshot record`):** Record a monitor, window, or selected editor region with automatic encoder fallback chains (`x264enc` → `openh264enc` → `vah264enc`; `fdkaacenc` → `avenc_aac` → `voaacenc`), optional system audio via `pactl` (graceful video-only fallback), transparent orange monitor outline, Pause/Resume/Stop controls (floating bar, system tray, or persistent notification), atomic MP4 replacement, and configurable max duration (`recording_limit_seconds`, default 30 minutes).

### Floating Pin Windows
- **Always-Handy Reference (`goshot pin`):** Pin any editor capture or local PNG (`goshot pin ~/shot.png`, or pipe via `goshot pin -`) into a frameless floating Wayland window.
- **Quick Controls:** Drag to move via `xdg_toplevel.move`, drag edge handles to resize, double-click or press `Esc` to close, or right-click for `Copy`, `Save`, `Rotate Left`, `Rotate Right`, `Opacity −`, `Opacity +`, and `Close`.
- **Persistent 5-Item History Dock:** Hover or click the left-edge thumbnail strip to switch seamlessly among your last 5 pinned images stored in `$XDG_PICTURES_DIR/goshot/pins`.

---

## CLI Reference

### Commands

| Command | Aliases | Description |
|---|---|---|
| `goshot` | `region`, `area`, `select`, `gui` | Select monitor (if multiple), then capture and annotate a region in the overlay editor *(default)* |
| `goshot full` | `screen` | Capture all monitors in one frame (or use `-m N` for a specific monitor) |
| `goshot window` | — | Choose an application window via Portal/PipeWire gallery and open in editor (or `--raw` to save directly) |
| `goshot record` | `video` | Record a window or monitor to H.264/AAC-LC MP4 |
| `goshot pin FILE` | — | Open a PNG file (or `-` from stdin) in a floating Pin window |
| `goshot monitors` | `displays` | Print detected monitor layout, logical coordinates, and scale factors |
| `goshot doctor` | `check` | Inspect Wayland session, XDG Portal, clipboard, OCR, and GStreamer/PipeWire dependencies (`--test` takes a live test capture) |
| `goshot version` | — | Print the embedded semantic version |
| `goshot help` | — | Print CLI usage help |

### Flags

| Flag | Description |
|---|---|
| `-m, --monitor N` | For `full`: crop capture to monitor `N` (inspect numbering with `goshot monitors`) |
| `-o, --output PATH` | Output file path, target directory, or `-` for PNG stdout (`Save` defaults to `~/Pictures/goshot-*.png`) |
| `-c, --clipboard` | Copy result to clipboard (default `true`; pass `--no-clipboard` to disable) |
| `--raw` | For `window`: skip the editor and write directly (requires `-o` or clipboard) |
| `--keep` | Keep the portal temporary screenshot file |
| `--open` | Open the saved result in your default image viewer |
| `-d, --delay SEC` | Delay before capture in seconds |
| `-t, --timeout SEC` | Portal wait timeout in seconds (default: `300` for `region`, `60` for `full`) |
| `-q, --quiet` | Suppress printing the saved file path |

### Practical CLI Examples

```bash
goshot                            # Interactive region capture & annotation editor
goshot -d 3                       # Wait 3 seconds (e.g., to open a hover menu), then capture
goshot full                       # Capture all connected monitors into one PNG
goshot full -m 2 -o ~/mon2.png    # Capture monitor 2 only and save to file
goshot window --raw -o ~/win.png  # Capture a single window directly without opening editor
goshot record                     # Record a window or monitor to ~/Videos/goshot-*.mp4
goshot pin ~/diagram.png          # Open a PNG in a floating Pin window
goshot region -o - | wl-copy      # Stream edited PNG directly to stdout and pipe to wl-copy
goshot doctor --test              # Run full diagnostics including a live XDG Portal capture check
```

---

## Keyboard & Mouse Shortcuts

### Annotation Tool Keys

| Key | Tool | Key | Tool |
|---|---|---|---|
| `1` | Pencil | `7` | Highlighter / Marker |
| `2` | Line | `8` or `T` | Editable Multi-Line Text |
| `3` | Arrow | `9` | Pixelate (Redaction) |
| `4` | Rectangular Selection | `0` | Color Invert |
| `5` | Rectangle | `-` | Numbered Circle Counter |
| `6` | Ellipse | | |

### Editor Actions

| Input | Action |
|---|---|
| `Enter` / `Ctrl+C` | Accept selection and copy PNG to clipboard |
| `Ctrl+S` | Save annotated PNG to disk |
| `Ctrl+Z` / `Ctrl+Y` (`Ctrl+Shift+Z`) | Undo / Redo (up to 100 steps) |
| `Esc` | Close active popover, or cancel capture |
| `Space` *(empty canvas or monitor picker)* | Open Portal/PipeWire window capture gallery |
| Right-click *(canvas)* | Clear selection, or exit when no selection is active |
| Right-click *(tool button)* | Open tool settings popover (color, thickness, system font, text/counter size) |
| Right-click *(color swatch)* | Open 84-swatch Color Palette Editor (`HEX` / `RGB` / `CMYK`) |
| Right-click *(OCR button)* | Open OCR Settings & 123-language model manager |
| `T` + click existing text | Edit any previously placed text annotation |
| `←` / `→`, `Home` / `End`, `Backspace` / `Delete` | Move text caret and edit text |
| Mouse wheel / `↑` `↓` *(in font list)* | Scroll system fonts |
| `Page Up` / `Page Down` | Switch toolbar pages on compact viewports |

### Floating Pin Window

| Input | Action |
|---|---|
| Left-click drag *(image)* | Move Pin window via compositor |
| Drag edge handles | Resize Pin window proportionally |
| Right-click | Open context menu (`Copy`, `Save`, `Rotate Left`, `Rotate Right`, `Opacity −`, `Opacity +`, `Close`) |
| `C` / `S` | Copy PNG to clipboard / Save PNG to `~/Pictures` |
| Double-click / `Esc` / close button | Close Pin window |
| Click left-edge thumbnail | Switch between your last 5 pinned images |

---

## Architecture

`goshot` uses standard FreeDesktop portals for compositor-authorized frame acquisition while rendering every interactive UI surface natively over Wayland shared memory:

```mermaid
flowchart LR
  User["User / Global Shortcut"] --> CLI["goshot CLI (Go)"]
  CLI --> Portal["XDG Desktop Portal (D-Bus)"]
  Portal -->|"Screenshot PNG"| Overlay["Wayland Overlay (xdg_toplevel + wl_shm + wp_viewporter)"]
  Portal -->|"PipeWire Stream"| Rec["Window Gallery & GStreamer H.264/AAC Recorder"]
  Overlay -->|"Annotated PNG"| Export["Clipboard (wl-copy) / File (0600) / Pin Window"]
  Overlay -->|"Cropped RGBA"| OCR["Local Tesseract 5.5.4 + Leptonica 1.87.0 (C-API)"]
  Overlay -->|"Cropped RGBA"| QR["Offline QR & Barcode Decoder (gozxing)"]
  Rec -->|"Atomic Save"| MP4["MP4 Video (~/Videos)"]
```

---

## Configuration & Environment

### Persistent Settings (`settings.json`)

Tool preferences, customized color swatches, OCR language selections, and the maximum recording duration are stored automatically in `$XDG_CONFIG_HOME/goshot/settings.json` (typically `~/.config/goshot/settings.json`):

```json
{
  "recording_limit_seconds": 1800,
  "color": "#ff453a",
  "thick": 3,
  "text_size": 20,
  "number_size": 20,
  "font": "Adwaita Sans",
  "ocr": {
    "enabled": true,
    "languages": ["eng"]
  }
}
```

### Environment Variables & Storage Paths

| Variable / Path | Purpose |
|---|---|
| `GOSHOT_TESSDATA` | Override the offline OCR language model directory (default: `$XDG_DATA_HOME/goshot/tesseract/tessdata`) |
| `GOSHOT_ICONS` | Highest-priority directory for custom PNG icon packs |
| `GOSHOT_REDUCED_MOTION=1` | Disable toolbar hover magnification animations (also respects GNOME desktop animation settings) |
| `$XDG_CONFIG_HOME/goshot/settings.json` | Persistent editor, palette, OCR, and recording preferences |
| `$XDG_PICTURES_DIR/goshot/pins` | Persistent 5-item Pin window history |
| `$XDG_RUNTIME_DIR` | Exclusive capture session lock (replaces idle overlays while keeping Pin windows and active recordings alive) |

### Custom PNG Icon Packs

`goshot` embeds its complete circular icon set into the binary and supports full or partial external PNG overrides loaded in priority order from `$GOSHOT_ICONS`, `~/.local/share/goshot/icons`, `<binary dir>/assets/icons`, or `./assets/icons`. Missing icons fall back automatically to embedded icons or built-in vector glyphs.

See [`assets/icons/README.md`](assets/icons/README.md) for all supported filenames, dimensions, and circular-badge vs. transparent-glyph style detection.

---

## Security & Privacy

- **100% Local Processing:** Screenshots, annotations, OCR text, decoded barcodes, and MP4 recordings never leave your device. Network access occurs **only** when you explicitly click **Download selected languages** inside OCR Settings, and every downloaded `.traineddata` model is verified against its pinned **SHA-256** digest.
- **Hardened Local Files & Locks:** Saved PNGs and MP4s are created with `0600` permissions; OCR model verification, session locks, and recording outputs enforce `O_NOFOLLOW`/`O_CLOEXEC` and regular-file checks to prevent symlink/TOCTOU issues.
- **Session Hygiene:** Idle capture overlays automatically close after 10 minutes (with a 30-second countdown paused during text editing, dialogs, or model downloads), while Pin windows never time out.
- **Vulnerability Reporting:** See [`SECURITY.md`](SECURITY.md) for supported versions and private reporting via GitHub Security Advisories.

---

## FAQ

### Does goshot work on GNOME Wayland without shell extensions?
Yes. `goshot` uses the standard `org.freedesktop.portal.Screenshot` and `org.freedesktop.portal.ScreenCast` D-Bus portals for frame capture and draws its own native Wayland overlay (`xdg_toplevel` + `wl_shm` + `wp_viewporter`). No X11 session, `wlr-screencopy`, or GNOME Shell extension is needed.

### Does goshot send screenshots or OCR text to the cloud?
No. All OCR runs locally inside the `goshot` process using bundled **Tesseract 5.5.4** and **Leptonica 1.87.0** shared libraries. Even pixelated regions drawn in the editor remain redacted before OCR runs.

### How do I install additional OCR languages?
Open `goshot`, select any area, and **right-click the OCR button** on the right toolbar. In **OCR settings**, search and pick from 123 official `tessdata_fast` languages, click **Download selected languages** (SHA-256 verified), and click **Apply**. Models are cached offline in `~/.local/share/goshot/tesseract/tessdata`.

### How does goshot handle mixed-scale HiDPI multi-monitor setups?
When multiple displays are connected, `goshot` queries Mutter display metadata to handle mixed scale factors (for example, `1.25×` and `1.0×`) and rotated outputs cleanly, showing an interactive multi-monitor thumbnail picker before launching the editor on the chosen display.

### Can goshot record Wayland screen video with system audio?
Yes. Run `goshot record` or click the **Video** button in the editor to record a monitor, window, or selected region to H.264 Baseline / AAC-LC MP4 via PipeWire and GStreamer. If `pactl` or AAC encoders are unavailable, `goshot` falls back gracefully to video-only MP4.

### Why did `goshot` not prompt for `LD_LIBRARY_PATH` in the portable tarball?
The binary is compiled with `$ORIGIN/lib` RUNPATH, allowing it to locate the bundled `libtesseract` and `libleptonica` libraries relative to the executable automatically.

---

## Troubleshooting & Known Limitations

Run `goshot doctor --test` first whenever capture, clipboard, OCR, or recording behaves unexpectedly — it checks your Wayland display, portal backends, `wl-copy`, local Tesseract libraries, and GStreamer H.264/AAC encoders in one command.

- **Wayland window placement:** The `xdg-shell` protocol does not let clients specify absolute screen coordinates; initial placement and keep-above behavior for floating Pin windows are managed by your Wayland compositor.
- **Mixed-scale multi-monitor fallback:** Mixed-scale display topology relies on Mutter D-Bus metadata. On compositors without Mutter, the overlay falls back safely to the primary monitor.
- **System IME preedit:** Native XKB keyboard layouts, AltGr, and compose/dead keys work via `libxkbcommon.so.0`; full IBus/Fcitx preedit composition is not yet implemented.
- **OCR bounds:** OCR input is capped at 16 MP with a 15-second recognition deadline; recognition accuracy depends on source contrast and font clarity.
- **Recording codecs:** H.264/AAC availability depends on your distribution's GStreamer plugin packages (`gstreamer1-plugins-good`, `gstreamer1-plugins-bad-free`).
- **Primary test target:** `goshot` is primarily developed and tested on **Fedora Linux with GNOME on Wayland**; behavior on other Wayland compositors may vary.

---

## Contributing

Contributions, bug reports, and feature ideas are welcome! Please read [`CONTRIBUTING.md`](CONTRIBUTING.md) before opening a pull request, and use the structured templates under [`.github/ISSUE_TEMPLATE/`](.github/ISSUE_TEMPLATE/) when filing issues.

## License

Copyright 2026 Andrey Filatov (Qzartec).

`goshot` is licensed under the **Apache License, Version 2.0**. See [`LICENSE`](LICENSE) for the full license text, [`NOTICE`](NOTICE) for project attributions, and [`THIRD_PARTY_LICENSES.md`](THIRD_PARTY_LICENSES.md) for third-party component licenses and verbatim notices.
