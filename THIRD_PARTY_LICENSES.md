# Third-Party Licenses and Notices

`goshot` itself is licensed under the **Apache License, Version 2.0** (see
[LICENSE](LICENSE) and [NOTICE](NOTICE)).

This file lists third-party software components used by `goshot` across four
categories:

1. **Statically compiled Go dependencies** (included in the `goshot` binary)
2. **Locally built / optionally bundled native libraries** (`lib/libtesseract.so*`, `lib/libleptonica.so*`)
3. **Optional user-downloaded OCR models** (`tessdata_fast`, not included in the repository or binary)
4. **Host / system runtime dependencies and external tools** (not bundled or distributed with `goshot`)

When distributing prebuilt binaries (e.g., `goshot` together with `lib/`),
include `LICENSE`, `NOTICE`, and this `THIRD_PARTY_LICENSES.md` file alongside
the distribution.

---

## Summary Table

### 1. Statically Compiled into the `goshot` Binary (Go)

| Component | Version | License | Notes |
|---|---|---|---|
| Go Standard Library | Go toolchain | BSD-3-Clause + Go PATENTS | Statically linked by Go compiler |
| `github.com/godbus/dbus/v5` | `v5.2.4` | BSD-2-Clause | D-Bus client (XDG Desktop Portal, Mutter) |
| `github.com/rajveermalviya/go-wayland/wayland` | `v0.0.0-20230130181619-0ad78d1310b2` | BSD-2-Clause + MIT | Wayland client; generated bindings from Wayland XML protocols (`wayland`, `xdg-shell`, `viewporter`, `xdg-output-unstable-v1`) are MIT |
| `github.com/makiuchi-d/gozxing` | `v0.1.1` | MIT + Apache-2.0 | QR/barcode decoding; Go port of ZXing (Apache-2.0) |
| `golang.org/x/image` | `v0.47.0` | BSD-3-Clause + Go PATENTS | Image scaling, font rendering |
| `golang.org/x/image/font/gofont/goregular` | `v0.47.0` | BSD-3-Clause | Embedded Go Regular TrueType font (Bigelow & Holmes Inc.) |
| `golang.org/x/image/font/basicfont` | `v0.47.0` | BSD-3-Clause | Embedded `Face7x13` (derived from public domain X11 `misc-fixed` / plan9port) |
| `golang.org/x/sys` | `v0.49.0` | BSD-3-Clause + Go PATENTS | Linux syscalls (`memfd`, `flock`, etc.) |
| `golang.org/x/text` | `v0.43.0` | BSD-3-Clause + Go PATENTS | Transitive dependency (`x/image`, `gozxing`) |
| `golang.org/x/xerrors` | `v0.0.0-20200804184101-5ec99f83aff1` | BSD-3-Clause + Go PATENTS | Transitive dependency (`gozxing`) |

### 2. Locally Built / Optionally Bundled Native Libraries (`lib/`)

Built reproducibly from pinned sources in `tesseract/sources.lock.json` via
`scripts/build-tesseract.sh` and copied into `lib/` by `scripts/build-goshot.sh`:

| Component | Version / Commit | License | Notes |
|---|---|---|---|
| Tesseract OCR | `5.5.4` (`7e548e6eff172f38f97664afe7f7ce40db36c8d6`) | Apache-2.0 | `libtesseract.so.5.5.4`; built without legacy engine, training tools, TIFF, archive, or curl |
| Leptonica | `1.87.0` (`13275a278eb55b5746e33f95fbf5a2c8f604b3ab`) | BSD-2-Clause | `libleptonica.so.6.0.0`; built without PNG/JPEG/TIFF/WebP/GIF/OpenJPEG codecs (`rbtree.c/h` derived from CC0-1.0 public domain) |

### 3. User-Downloaded OCR Language Models (Not Bundled)

| Component | Source / Commit | License | Notes |
|---|---|---|---|
| Tesseract `tessdata_fast` | `tesseract-ocr/tessdata_fast` (`87416418657359cb625c412a48b6e1d6d41c29bd`) | Apache-2.0 | Downloaded on explicit user action into `$XDG_DATA_HOME/goshot/tesseract/tessdata` |

### 4. Host / System Runtime Dependencies (Not Bundled or Distributed)

These components are provided by the host OS and are **not** included in the
`goshot` repository or binary archives:

- **Optional dynamic library loaded via `dlopen`:**
  - `libxkbcommon.so.0` (MIT) — XKB keyboard layouts and compose/dead keys.
- **Standard system C/C++ runtime & compression libraries:**
  - `glibc` (`libc.so.6`, `libm.so.6`, `libresolv.so.2`, LGPL-2.1-or-later)
  - GCC runtime (`libstdc++.so.6`, `libgcc_s.so.1`, GPL-3.0-or-later WITH GCC-exception-3.1)
  - `zlib` / `zlib-ng` (`libz.so.1`, Zlib License)
- **External CLI tools invoked as separate processes (`exec`):**
  - `wl-copy` (`wl-clipboard`, GPL-3.0), `xclip` (GPL-2.0-or-later),
    `zenity` (LGPL-2.1-or-later), `xdg-open` (`xdg-utils`, MIT),
    `fc-list` (`fontconfig`, MIT), `pactl` (`pulseaudio`/`pipewire-pulse`, LGPL-2.1-or-later),
    `gsettings` (`glib`, LGPL-2.1-or-later), `gst-launch-1.0` / `gst-inspect-1.0` (LGPL-2.1-or-later).
- **Separate `python3` helper processes for screen recording and window gallery (`helpers/*.py`):**
  - Python 3 (PSF-2.0), PyGObject / GTK 3 / GDK / GdkPixbuf / GLib / Gio (LGPL-2.1-or-later),
    PyCairo / cairo (LGPL-2.1-only OR MPL-1.1), GStreamer core & base/good/bad plugins
    (LGPL-2.1-or-later), PipeWire GStreamer plugin (`pipewiresrc`, MIT).
  - Host GStreamer video/audio encoder plugins discovered dynamically at runtime:
    `openh264enc` (BSD-2-Clause), `vah264enc` (LGPL-2.1-or-later),
    `x264enc` (GPL-2.0-or-later), `voaacenc` (Apache-2.0),
    `avenc_aac` (LGPL-2.1-or-later / GPL), `fdkaacenc` (Fraunhofer FDK AAC License).
  - **Packaging note:** Because Apache-2.0 is not compatible with GPL-2.0-only
    and `fdkaacenc` has a non-GPL license, do **not** bundle `x264enc` or
    `fdkaacenc` inside standalone Apache-2.0 packages (such as AppImage or
    Flatpak); rely on host plugins or bundle only license-compatible encoders
    (e.g., `openh264enc` / `vah264enc` and `voaacenc`).
- **Development / test-only tools (not used at runtime):**
  - ImageMagick (`magick`, Apache-2.0) and DejaVu Sans font (Bitstream Vera / Arev / Public Domain)
    used by `scripts/gen-ocr-fixtures.sh`.
  - `pyatspi` (LGPL-2.1-or-later) and `dbus-python` (MIT) used only by
    `scripts/goshot-live-portal-choose.py` for live desktop tests.

### 5. Project Assets and Test Fixtures

- `assets/icons/` — original icons created for `goshot`, licensed under Apache-2.0.
- `testdata/ocr/` — synthetic OCR test fixtures created for `goshot`, dedicated
  under **CC0-1.0** (see [testdata/ocr/README.md](testdata/ocr/README.md)).

---

## Verbatim License Texts

### Go Standard Library, `golang.org/x/image`, `golang.org/x/sys`, `golang.org/x/text`

```text
Copyright 2009 The Go Authors.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### `golang.org/x/xerrors` (`v0.0.0-20200804184101-5ec99f83aff1`)

```text
Copyright (c) 2019 The Go Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google Inc. nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### Go Additional IP Rights Grant (Patents)

Applies to Go Standard Library, `golang.org/x/image`, `golang.org/x/sys`,
`golang.org/x/text`, and `golang.org/x/xerrors`:

```text
Additional IP Rights Grant (Patents)

"This implementation" means the copyrightable works distributed by
Google as part of the Go project.

Google hereby grants to You a perpetual, worldwide, non-exclusive,
no-charge, royalty-free, irrevocable (except as stated in this section)
patent license to make, have made, use, offer to sell, sell, import,
transfer and otherwise run, modify and propagate the contents of this
implementation of Go, where such license applies only to those patent
claims, both currently owned or controlled by Google and acquired in
the future, licensable by Google that are necessarily infringed by this
implementation of Go.  This grant does not include claims that would be
infringed only as a consequence of further modification of this
implementation.  If you or your agent or exclusive licensee institute or
order or agree to the institution of patent litigation against any
entity (including a cross-claim or counterclaim in a lawsuit) alleging
that this implementation of Go or any code incorporated within this
implementation of Go constitutes direct or contributory patent
infringement, or inducement of patent infringement, then any patent
rights granted to you under this License for this implementation of Go
shall terminate as of the date such litigation is filed.
```

### Go Regular Font (`golang.org/x/image/font/gofont/goregular`)

```text
Copyright (c) 2016 Bigelow & Holmes Inc.. All rights reserved.

Distribution of this font is governed by the following license. If you do not
agree to this license, including the disclaimer, do not distribute or modify
this font.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

	* Redistributions of source code must retain the above copyright notice,
	  this list of conditions and the following disclaimer.

	* Redistributions in binary form must reproduce the above copyright notice,
	  this list of conditions and the following disclaimer in the documentation
	  and/or other materials provided with the distribution.

	* Neither the name of Google Inc. nor the names of its contributors may be
	  used to endorse or promote products derived from this software without
	  specific prior written permission.

DISCLAIMER: THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO,
THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE
ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT OWNER OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### `github.com/godbus/dbus/v5` (`v5.2.4`)

```text
Copyright (c) 2013, Georg Reinke (<guelfey at gmail dot com>), Google
All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions
are met:

1. Redistributions of source code must retain the above copyright notice,
this list of conditions and the following disclaimer.

2. Redistributions in binary form must reproduce the above copyright
notice, this list of conditions and the following disclaimer in the
documentation and/or other materials provided with the distribution.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
HOLDER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

### `github.com/rajveermalviya/go-wayland/wayland` (`v0.0.0-20230130181619-0ad78d1310b2`)

```text
Copyright 2021 go-wayland authors

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions
are met:

1. Redistributions of source code must retain the above copyright notice,
this list of conditions and the following disclaimer.

2. Redistributions in binary form must reproduce the above copyright
notice, this list of conditions and the following disclaimer in the
documentation and/or other materials provided with the distribution.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
HOLDER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

#### Wayland Protocol Definitions Generated into `go-wayland/wayland`

Used packages (`client`, `stable/xdg-shell`, `stable/viewporter`,
`unstable/xdg-output-v1`) include bindings generated from upstream Wayland XML
protocols under the MIT license:

```text
wayland Protocol Copyright (wayland.xml 1.21.0):
Copyright © 2008-2011 Kristian Høgsberg
Copyright © 2010-2011 Intel Corporation
Copyright © 2012-2013 Collabora, Ltd.

xdg_shell Protocol Copyright (xdg-shell.xml 1.31):
Copyright © 2008-2013 Kristian Høgsberg
Copyright © 2013      Rafael Antognolli
Copyright © 2013      Jasper St. Pierre
Copyright © 2010-2013 Intel Corporation
Copyright © 2015-2017 Samsung Electronics Co., Ltd
Copyright © 2015-2017 Red Hat Inc.

viewporter Protocol Copyright (viewporter.xml 1.31):
Copyright © 2013-2016 Collabora, Ltd.

xdg_output_unstable_v1 Protocol Copyright (xdg-output-unstable-v1.xml 1.31):
Copyright © 2017 Red Hat Inc.

Permission is hereby granted, free of charge, to any person obtaining a
copy of this software and associated documentation files (the "Software"),
to deal in the Software without restriction, including without limitation
the rights to use, copy, modify, merge, publish, distribute, sublicense,
and/or sell copies of the Software, and to permit persons to whom the
Software is furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice (including the next
paragraph) shall be included in all copies or substantial portions of the
Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.  IN NO EVENT SHALL
THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
DEALINGS IN THE SOFTWARE.
```

### `github.com/makiuchi-d/gozxing` (`v0.1.1`)

```text
MIT License

Copyright (c) 2018 Daisuke MAKIUCHI (MakKi; makki_d)

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

Original ZXing notice included in `gozxing/LICENSE`:

```text
Original zxing License
Copyright 2007-2018 ZXing authors

Licensed under the Apache License, Version 2.0 (January 2004).
See the full Apache License 2.0 text in the root LICENSE file.
```

### Tesseract OCR (`5.5.4`) and `tessdata_fast`

- Tesseract OCR: `https://github.com/tesseract-ocr/tesseract` (tag `5.5.4`,
  commit `7e548e6eff172f38f97664afe7f7ce40db36c8d6`)
- `tessdata_fast`: `https://github.com/tesseract-ocr/tessdata_fast` (commit
  `87416418657359cb625c412a48b6e1d6d41c29bd`)
- Copyright holders include Google Inc., Hewlett-Packard Ltd., and Tesseract
  community contributors.
- License: **Apache License, Version 2.0** (the verbatim upstream `LICENSE`
  file is byte-for-byte identical to the root [LICENSE](LICENSE) file,
  SHA-256 `cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30`).

### Leptonica (`1.87.0`)

Upstream: `https://github.com/DanBloomberg/leptonica` (tag `1.87.0`, commit
`13275a278eb55b5746e33f95fbf5a2c8f604b3ab`).

```text
/*====================================================================*
 -  Copyright (C) 2001-2020 Leptonica.  All rights reserved.
 -
 -  Redistribution and use in source and binary forms, with or without
 -  modification, are permitted provided that the following conditions
 -  are met:
 -  1. Redistributions of source code must retain the above copyright
 -     notice, this list of conditions and the following disclaimer.
 -  2. Redistributions in binary form must reproduce the above
 -     copyright notice, this list of conditions and the following
 -     disclaimer in the documentation and/or other materials
 -     provided with the distribution.
 -
 -  THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
 -  ``AS IS'' AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
 -  LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
 -  A PARTICULAR PURPOSE ARE DISCLAIMED.  IN NO EVENT SHALL ANY
 -  CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL,
 -  EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO,
 -  PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR
 -  PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY
 -  OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING
 -  NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
 -  SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
 *====================================================================*/
```
