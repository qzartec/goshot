#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TESS_DIR="$ROOT/tesseract"
LOCK="$TESS_DIR/sources.lock.json"
PREFIX="$TESS_DIR/install"
JOBS="${GOSHOT_TESS_JOBS:-8}"
UPDATE=0
WRITE_LOCK=0

usage() {
  cat <<'EOF'
Usage:
  scripts/build-tesseract.sh [--jobs=N]
  scripts/build-tesseract.sh --update [--write-lock] [--jobs=N]

Environment:
  GOSHOT_TESS_JOBS   parallel build jobs (default: 8)
EOF
}

for arg in "$@"; do
  case "$arg" in
    --update) UPDATE=1 ;;
    --write-lock) WRITE_LOCK=1 ;;
    --jobs=*) JOBS="${arg#--jobs=}" ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      echo "unknown argument: $arg" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [[ "$WRITE_LOCK" == 1 && "$UPDATE" == 0 ]]; then
  echo "error: --write-lock requires --update" >&2
  exit 2
fi
if ! [[ "$JOBS" =~ ^[1-9][0-9]*$ ]]; then
  echo "error: invalid job count: $JOBS" >&2
  exit 2
fi
if [[ ! -f "$LOCK" ]]; then
  echo "error: missing lock file: $LOCK" >&2
  exit 2
fi

log() { printf '\n== %s ==\n' "$*"; }

lock_get() {
  python3 - "$LOCK" "$1" <<'PY'
import json, sys
node = json.load(open(sys.argv[1], encoding="utf-8"))
for key in sys.argv[2].split("."):
    node = node[key]
print(node)
PY
}

latest_stable_tag() {
  git -C "$1" tag --list | grep -E '^[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -n 1
}

update_lock_pin() {
  local repo="$1" name="$2" tag="$3" commit date
  commit="$(git -C "$repo" rev-parse "${tag}^{commit}")"
  date="$(git -C "$repo" show -s --format=%cI "$commit")"
  python3 - "$LOCK" "$name" "$tag" "$commit" "$date" <<'PY'
import json, sys
path, name, tag, commit, date = sys.argv[1:6]
with open(path, encoding="utf-8") as fh:
    lock = json.load(fh)
lock[name]["tag"] = tag
lock[name]["commit"] = commit
lock[name]["commit_date"] = date
lock[name]["version"] = tag
with open(path, "w", encoding="utf-8") as fh:
    json.dump(lock, fh, indent=2, ensure_ascii=False)
    fh.write("\n")
PY
}

ensure_repo() {
  local dir="$1" url="$2" name="$3" want_tag want_commit
  local tag_field="$name"
  log "dependency: $name"
  if [[ ! -d "$dir/.git" ]]; then
    echo "cloning $url -> $dir"
    git clone "$url" "$dir"
  fi
  local origin
  origin="$(git -C "$dir" remote get-url origin)"
  if [[ "$origin" != "$url" ]]; then
    echo "error: $dir origin is '$origin', expected '$url'" >&2
    exit 4
  fi
  if [[ -n "$(git -C "$dir" status --porcelain)" ]]; then
    echo "error: $dir has local changes; refusing to update or rebuild a dirty dependency" >&2
    git -C "$dir" status --short >&2
    exit 3
  fi
  want_tag="$(lock_get "$tag_field.tag")"
  want_commit="$(lock_get "$tag_field.commit")"

  if [[ "$UPDATE" == 1 ]]; then
    echo "fetching tags from origin"
    git -C "$dir" fetch --tags --prune origin
    local new_tag
    new_tag="$(latest_stable_tag "$dir")"
    if [[ -z "$new_tag" ]]; then
      echo "error: no stable numeric tag found in $dir" >&2
      exit 4
    fi
    echo "current pin: $want_tag ($want_commit)"
    echo "latest tag : $new_tag ($(git -C "$dir" rev-parse "${new_tag}^{commit}"))"
    if [[ "$WRITE_LOCK" != 1 ]]; then
      echo "update differs from the lock; nothing changed (pass --write-lock to adopt it)"
      git -C "$dir" checkout --detach "$want_commit" >/dev/null 2>&1 || true
      return 0
    fi
    git -C "$dir" checkout --detach "$new_tag"
    update_lock_pin "$dir" "$name" "$new_tag"
    echo "lock updated to $new_tag"
  else
    if ! git -C "$dir" cat-file -e "$want_commit^{commit}" 2>/dev/null; then
      echo "pinned commit $want_commit is missing locally; fetching"
      git -C "$dir" fetch origin "$want_commit"
    fi
    git -C "$dir" checkout --detach "$want_commit"
  fi

  if [[ -n "$(git -C "$dir" status --porcelain)" ]]; then
    echo "error: checkout is dirty after pinning: $dir" >&2
    exit 3
  fi
  echo "pinned $name at $(git -C "$dir" rev-parse HEAD)"
}

check_prereqs() {
  log "prerequisites"
  local missing=0
  for tool in git cmake make pkg-config gcc g++; do
    if command -v "$tool" >/dev/null 2>&1; then
      printf '  %-10s %s\n' "$tool" "$(command -v "$tool")"
    else
      printf '  %-10s MISSING\n' "$tool"
      missing=1
    fi
  done
  printf '  %-10s %s\n' jobs "$JOBS"
  printf '  %-10s %s\n' cmake "$(cmake --version | head -n1)"
  printf '  %-10s %s\n' gcc "$(gcc --version | head -n1)"
  printf '  %-10s %s\n' git "$(git --version)"
  printf '  %-10s %s\n' platform "$(uname -srm)"
  echo "  free space: $(df -Pk "$TESS_DIR" | awk 'NR==2 {printf "%.1f GiB available", $4/1024/1024}')"
  if [[ "$missing" != 0 ]]; then
    echo "error: required build tools are missing" >&2
    exit 5
  fi
  local avail_kb
  avail_kb="$(df -Pk "$TESS_DIR" | awk 'NR==2 {print $4}')"
  if ((avail_kb < 2 * 1024 * 1024)); then
    echo "error: less than 2 GiB free in $TESS_DIR" >&2
    exit 5
  fi
}

build_leptonica() {
  local src="$TESS_DIR/leptonica-src" build="$TESS_DIR/build/leptonica"
  log "configure leptonica"
  cmake -S "$src" -B "$build" -G "Unix Makefiles" \
    -DCMAKE_BUILD_TYPE=Release \
    -DCMAKE_INSTALL_PREFIX="$PREFIX" \
    -DCMAKE_INSTALL_LIBDIR=lib \
    -DCMAKE_INSTALL_RPATH='$ORIGIN;$ORIGIN/../lib' \
    -DBUILD_SHARED_LIBS=ON \
    -DBUILD_PROG=OFF \
    -DSW_BUILD=OFF \
    -DENABLE_ZLIB=ON \
    -DENABLE_PNG=OFF \
    -DENABLE_GIF=OFF \
    -DENABLE_JPEG=OFF \
    -DENABLE_TIFF=OFF \
    -DENABLE_WEBP=OFF \
    -DENABLE_OPENJPEG=OFF
  log "build leptonica (-j$JOBS)"
  cmake --build "$build" --parallel "$JOBS"
  log "install leptonica"
  cmake --install "$build"
}

build_tesseract() {
  local src="$TESS_DIR/src" build="$TESS_DIR/build/tesseract"
  export PKG_CONFIG_PATH="$PREFIX/lib/pkgconfig${PKG_CONFIG_PATH:+:$PKG_CONFIG_PATH}"
  log "configure tesseract"
  cmake -S "$src" -B "$build" -G "Unix Makefiles" \
    -DCMAKE_BUILD_TYPE=Release \
    -DCMAKE_INSTALL_PREFIX="$PREFIX" \
    -DCMAKE_INSTALL_LIBDIR=lib \
    -DCMAKE_INSTALL_RPATH='$ORIGIN;$ORIGIN/../lib' \
    -DCMAKE_PREFIX_PATH="$PREFIX" \
    -DLeptonica_DIR="$PREFIX/lib/cmake/leptonica" \
    -DBUILD_SHARED_LIBS=ON \
    -DBUILD_TRAINING_TOOLS=OFF \
    -DBUILD_TESTS=OFF \
    -DINSTALL_CONFIGS=OFF \
    -DGRAPHICS_DISABLED=ON \
    -DDISABLED_LEGACY_ENGINE=ON \
    -DENABLE_LTO=OFF \
    -DENABLE_NATIVE=OFF \
    -DDISABLE_TIFF=ON \
    -DDISABLE_ARCHIVE=ON \
    -DDISABLE_CURL=ON \
    -DENABLE_CCACHE=OFF
  log "build tesseract (-j$JOBS)"
  cmake --build "$build" --parallel "$JOBS"
  log "install tesseract"
  cmake --install "$build"
}

verify_install() {
  log "verify install"
  local tbin="$PREFIX/bin/tesseract"
  local -a libs
  mapfile -t libs < <(find "$PREFIX/lib" -maxdepth 1 -type f \
    \( -name 'libtesseract.so.*' -o -name 'libleptonica.so.*' \) | sort)
  if [[ ! -x "$tbin" ]]; then
    echo "error: $tbin is missing" >&2
    exit 6
  fi
  if [[ ${#libs[@]} -eq 0 ]]; then
    echo "error: shared libraries were not installed under $PREFIX/lib" >&2
    exit 6
  fi

  "$tbin" --version 2>&1 | sed -n '1,8p'
  PKG_CONFIG_PATH="$PREFIX/lib/pkgconfig" pkg-config --modversion tesseract lept
  echo "--- ldd libtesseract ---"
  ldd "$(find "$PREFIX/lib" -maxdepth 1 -type f -name 'libtesseract.so.*' | sort | head -n1)" | sed -n '1,15p'
  echo "--- ldd libleptonica ---"
  ldd "$(find "$PREFIX/lib" -maxdepth 1 -type f -name 'libleptonica.so.*' | sort | head -n1)" | sed -n '1,15p'
  echo "--- ldd local tesseract binary ---"
  ldd "$tbin" | sed -n '1,15p'
  echo "--- rpath/runpath ---"
  readelf -d "$tbin" | grep -E 'RPATH|RUNPATH' || true
  readelf -d "$(find "$PREFIX/lib" -maxdepth 1 -type f -name 'libtesseract.so.*' | sort | head -n1)" | grep -E 'RPATH|RUNPATH' || true

  python3 - "$LOCK" "$PREFIX" <<'PY'
import hashlib, json, os, subprocess, sys, glob
lock_path, prefix = sys.argv[1], os.path.abspath(sys.argv[2])

def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()

def rel(path):
    return os.path.relpath(path, os.path.dirname(lock_path))

candidates = [
    "bin/tesseract",
    "lib/pkgconfig/tesseract.pc",
    "lib/pkgconfig/lept.pc",
]
for pattern in ("lib/libtesseract.so.*", "lib/libleptonica.so.*"):
    for path in sorted(glob.glob(os.path.join(prefix, pattern))):
        if os.path.islink(path):
            continue
        candidates.append(os.path.relpath(path, prefix))

artifacts = {}
for name in candidates:
    path = os.path.join(prefix, name)
    if os.path.isfile(path):
        artifacts[rel(path)] = {"sha256": sha256(path), "size": os.path.getsize(path)}

with open(lock_path, encoding="utf-8") as fh:
    lock = json.load(fh)
lock["artifacts"] = artifacts
lock["build"] = {
    "jobs": int(os.environ.get("GOSHOT_TESS_JOBS", "8")),
    "cmake": subprocess.check_output(["cmake", "--version"], text=True).splitlines()[0],
    "compiler": subprocess.check_output(["gcc", "--version"], text=True).splitlines()[0],
    "completed_at": subprocess.check_output(["date", "-Iseconds"], text=True).strip(),
}
with open(lock_path, "w", encoding="utf-8") as fh:
    json.dump(lock, fh, indent=2, ensure_ascii=False)
    fh.write("\n")
print("\nrecorded artifacts in", lock_path)
for name, meta in artifacts.items():
    print(f"  {meta['sha256']}  {meta['size']:>10}  {name}")
PY
}

check_prereqs
ensure_repo "$TESS_DIR/leptonica-src" "https://github.com/DanBloomberg/leptonica.git" leptonica
ensure_repo "$TESS_DIR/src" "https://github.com/tesseract-ocr/tesseract.git" tesseract
build_leptonica
build_tesseract
verify_install
log "done"
echo "prefix: $PREFIX"
echo "use:    source scripts/goshot-env.sh"
