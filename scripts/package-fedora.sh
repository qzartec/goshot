#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

VERSION_FILE="$ROOT/VERSION"
if [[ ! -f "$VERSION_FILE" ]]; then
  echo "error: VERSION file is missing at $VERSION_FILE" >&2
  exit 2
fi

APP_VERSION="$(tr -d '[:space:]' < "$VERSION_FILE")"
if [[ -z "$APP_VERSION" ]]; then
  echo "error: VERSION file is empty" >&2
  exit 2
fi

ARCH="$(uname -m)"
FEDORA_TAG="fedora"
if [[ -r /etc/os-release ]]; then
  OS_ID=""
  OS_VERSION_ID=""
  while IFS='=' read -r k v; do
    v="${v%\"}"
    v="${v#\"}"
    case "$k" in
      ID) OS_ID="$v" ;;
      VERSION_ID) OS_VERSION_ID="$v" ;;
    esac
  done < /etc/os-release
  if [[ "$OS_ID" == "fedora" && -n "$OS_VERSION_ID" ]]; then
    FEDORA_TAG="fc${OS_VERSION_ID}"
  fi
fi

echo "== packaging goshot $APP_VERSION ($ARCH, $FEDORA_TAG) =="

need_build=0
if [[ ! -x "$ROOT/goshot" ]]; then
  need_build=1
fi
if ! compgen -G "$ROOT/lib/libtesseract.so*" >/dev/null; then
  need_build=1
fi
if ! compgen -G "$ROOT/lib/libleptonica.so*" >/dev/null; then
  need_build=1
fi

if [[ "$need_build" -eq 1 ]]; then
  echo "== binary or bundled libraries missing; running scripts/build-goshot.sh =="
  bash "$ROOT/scripts/build-goshot.sh"
fi

for req in \
  "$ROOT/LICENSE" \
  "$ROOT/NOTICE" \
  "$ROOT/THIRD_PARTY_LICENSES.md" \
  "$ROOT/README.md" \
  "$ROOT/CHANGELOG.md" \
  "$ROOT/packaging/fedora/goshot.desktop" \
  "$ROOT/packaging/fedora/goshot.spec" \
  "$ROOT/packaging/linux/io.github.qzartec.Goshot.metainfo.xml" \
  "$ROOT/assets/icons/launcher.png"; do
  if [[ ! -f "$req" ]]; then
    echo "error: required file is missing: $req" >&2
    exit 2
  fi
done

DIST_DIR="$ROOT/dist"
rm -rf "$DIST_DIR"
mkdir -p "$DIST_DIR"

WORK_DIR="$(mktemp -d /tmp/goshot-pkg-XXXXXX)"
cleanup() {
  rm -rf "$WORK_DIR"
}
trap cleanup EXIT

STAGE_NAME="goshot-${APP_VERSION}"
STAGE_DIR="$WORK_DIR/$STAGE_NAME"
mkdir -p "$STAGE_DIR/lib"

cp -a "$ROOT/goshot" "$STAGE_DIR/goshot"
cp -a "$ROOT"/lib/libtesseract.so* "$STAGE_DIR/lib/"
cp -a "$ROOT"/lib/libleptonica.so* "$STAGE_DIR/lib/"
cp -a "$ROOT/LICENSE" "$STAGE_DIR/LICENSE"
cp -a "$ROOT/NOTICE" "$STAGE_DIR/NOTICE"
cp -a "$ROOT/THIRD_PARTY_LICENSES.md" "$STAGE_DIR/THIRD_PARTY_LICENSES.md"
cp -a "$ROOT/README.md" "$STAGE_DIR/README.md"
cp -a "$ROOT/CHANGELOG.md" "$STAGE_DIR/CHANGELOG.md"
cp -a "$ROOT/packaging/fedora/goshot.desktop" "$STAGE_DIR/goshot.desktop"
cp -a "$ROOT/packaging/linux/io.github.qzartec.Goshot.metainfo.xml" "$STAGE_DIR/io.github.qzartec.Goshot.metainfo.xml"
cp -a "$ROOT/assets/icons/launcher.png" "$STAGE_DIR/goshot.png"

TARBALL_NAME="goshot-${APP_VERSION}-linux-${ARCH}-fedora.tar.gz"
TARBALL_PATH="$DIST_DIR/$TARBALL_NAME"
tar -C "$WORK_DIR" -czf "$TARBALL_PATH" "$STAGE_NAME"
echo "created tarball: $TARBALL_PATH"

if command -v rpmbuild >/dev/null 2>&1; then
  RPM_TOPDIR="$WORK_DIR/rpmbuild"
  RPM_TMPDIR="$WORK_DIR/tmp"
  mkdir -p "$RPM_TOPDIR"/{BUILD,BUILDROOT,RPMS,SOURCES,SPECS,SRPMS} "$RPM_TMPDIR"
  cp -a "$TARBALL_PATH" "$RPM_TOPDIR/SOURCES/$TARBALL_NAME"
  cp -a "$ROOT/packaging/fedora/goshot.spec" "$RPM_TOPDIR/SPECS/goshot.spec"

  echo "== building Fedora RPM =="
  rpmbuild -bb \
    --define "_topdir $RPM_TOPDIR" \
    --define "_tmppath $RPM_TMPDIR" \
    --define "goshot_version $APP_VERSION" \
    "$RPM_TOPDIR/SPECS/goshot.spec"

  rpm_count=0
  while IFS= read -r -d '' rpm_file; do
    cp -a "$rpm_file" "$DIST_DIR/"
    echo "created rpm: $DIST_DIR/$(basename "$rpm_file")"
    rpm_count=$((rpm_count + 1))
  done < <(find "$RPM_TOPDIR/RPMS" -type f -name '*.rpm' -print0)

  if [[ "$rpm_count" -eq 0 ]]; then
    echo "error: rpmbuild succeeded but produced no .rpm files" >&2
    exit 3
  fi
else
  echo "rpmbuild not found; skipping RPM package build"
fi

echo "== generating SHA256SUMS =="
(
  cd "$DIST_DIR"
  mapfile -t artifacts < <(find . -maxdepth 1 -type f ! -name 'SHA256SUMS' -printf '%f\n' | LC_ALL=C sort)
  if [[ "${#artifacts[@]}" -eq 0 ]]; then
    echo "error: no release artifacts found in $DIST_DIR" >&2
    exit 3
  fi
  sha256sum "${artifacts[@]}" > SHA256SUMS
  cat SHA256SUMS
)

echo "== done =="
