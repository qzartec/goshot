#!/usr/bin/env bash
_goshot_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
export GOSHOT_TESS_PREFIX="${GOSHOT_TESS_PREFIX:-$_goshot_root/tesseract/install}"
export GOSHOT_TESSDATA="${GOSHOT_TESSDATA:-$_goshot_root/tesseract/tessdata}"
export PKG_CONFIG_PATH="$GOSHOT_TESS_PREFIX/lib/pkgconfig${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
export LD_LIBRARY_PATH="$GOSHOT_TESS_PREFIX/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
export CGO_ENABLED=1
unset _goshot_root
