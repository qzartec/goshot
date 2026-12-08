# Custom Icons (Optional)

`goshot` embeds its default PNG icon set and can also load custom PNG icons from external directories. Any missing file falls back to the embedded icon or a built-in vector glyph, so custom icon packs can be partial.

## Supported Styles

Two icon styles are supported and detected automatically:

- **Circular badge** (such as the bundled `assets/icons/` set): an opaque circular button with a background and colored glyph. Drawn as-is with original colors preserved; active and hover states add a highlight ring.
- **Transparent glyph**: a single-color drawing on a transparent background. Only the alpha channel is sampled and tinted to the button's active color.

Style detection checks the ratio of opaque pixels: more than 50% opaque pixels is treated as a circular badge; 50% or less is treated as a transparent glyph.

## Lookup Order

Directories are checked in the following priority order (highest priority first):

1. `$GOSHOT_ICONS`
2. `~/.local/share/goshot/icons`
3. `<goshot executable directory>/assets/icons`
4. `assets/icons` relative to the current working directory
5. Embedded default icons compiled into the binary

## Requirements

- Format: PNG (`128x128` recommended, or `256x256` for HiDPI)
- Transparent glyph style: transparent background with roughly 10% padding
- Circular badge style: circular badge filling most of the canvas on a transparent background
- Filenames: must match the table below

## Icon Filenames

The following filenames are loaded by `icons.go` for the editor toolbar and Pin window menus:

| Filename | Control |
|---|---|
| `pencil.png` | Pencil tool |
| `line.png` | Line tool |
| `arrow.png` | Arrow tool |
| `selection.png` | Rectangular selection |
| `rectangle.png` | Rectangle tool |
| `ellipse.png` | Ellipse / circle tool |
| `marker.png` | Highlighter / marker tool |
| `text.png` | Text tool |
| `pixelate.png` | Pixelate tool |
| `invert.png` | Color invert tool |
| `circle-counter.png` | Numbered circle counter |
| `move.png` | Move selection |
| `undo.png` | Undo |
| `redo.png` | Redo |
| `copy.png` | Copy to clipboard |
| `save.png` | Save PNG |
| `cancel.png` | Exit / cancel |
| `pin.png` | Pin to floating window |
| `plus.png` | Increase tool size |
| `minus.png` | Decrease tool size |
| `picker.png` | Eyedropper color picker *(optional override; uses built-in vector glyph by default)* |
| `rotate-left.png` | Rotate Pin left (90° CCW) |
| `rotate-right.png` | Rotate Pin right (90° CW) |
| `opacity-minus.png` | Decrease Pin opacity |
| `opacity-plus.png` | Increase Pin opacity |
| `close.png` | Close Pin window |
| `video.png` | Start video recording |
| `ocr.png` | Copy recognized OCR text / OCR settings |
| `settings.png` | Settings |

Additional bundled PNGs in this directory:

- `launcher.png` — Desktop application icon installed by Fedora packaging (`goshot.desktop`).
- `accept.png`, `record-start.png`, `record-pause.png`, `record-stop.png` — Matching circular assets reserved for confirm and recording control themes.
