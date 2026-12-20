#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

BUMP=""
ALLOW_UNRELEASED=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --bump)
      if [[ $# -lt 2 ]]; then
        echo "error: --bump requires one of: patch, minor, major" >&2
        exit 2
      fi
      BUMP="$2"
      shift 2
      ;;
    --allow-unreleased)
      ALLOW_UNRELEASED=1
      shift
      ;;
    -h|--help)
      echo "Usage: bash scripts/build-goshot.sh [--bump patch|minor|major] [--allow-unreleased]"
      exit 0
      ;;
    *)
      echo "error: unknown option: $1" >&2
      exit 2
      ;;
  esac
done

VERSION_FILE="$ROOT/VERSION"
CHANGELOG_FILE="$ROOT/CHANGELOG.md"

if [[ ! -f "$VERSION_FILE" ]]; then
  echo "error: VERSION file is missing at $VERSION_FILE" >&2
  exit 2
fi

if [[ -n "$BUMP" ]]; then
  python3 - "$VERSION_FILE" "$CHANGELOG_FILE" "$BUMP" <<'PY'
import datetime
import re
import sys
from pathlib import Path

version_path = Path(sys.argv[1])
changelog_path = Path(sys.argv[2])
part = sys.argv[3]

if part not in ("patch", "minor", "major"):
    sys.exit(f"error: unsupported bump level {part!r}; use patch, minor, or major")

cur = version_path.read_text(encoding="utf-8").strip()
m = re.fullmatch(r"(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)", cur)
if not m:
    sys.exit(f"error: VERSION {cur!r} must be MAJOR.MINOR.PATCH before bumping")

major, minor, patch = map(int, m.groups())
if part == "major":
    major, minor, patch = major + 1, 0, 0
elif part == "minor":
    minor, patch = minor + 1, 0
else:
    patch += 1

new_ver = f"{major}.{minor}.{patch}"
today = datetime.date.today().isoformat()

if not changelog_path.is_file():
    sys.exit("error: CHANGELOG.md is missing")

text = changelog_path.read_text(encoding="utf-8")
unreleased_re = re.compile(r"^## \[Unreleased\]\s*$", re.MULTILINE)
um = unreleased_re.search(text)
if not um:
    sys.exit("error: CHANGELOG.md must contain a '## [Unreleased]' heading")

start = um.end()
next_heading = re.search(r"^## \[", text[start:], re.MULTILINE)
end = start + next_heading.start() if next_heading else len(text)
unreleased_body = text[start:end].strip()

has_bullet = any(line.strip().startswith("- ") for line in unreleased_body.splitlines())
if not has_bullet:
    sys.exit(
        f"error: cannot bump to {new_ver}: '## [Unreleased]' in CHANGELOG.md has no detailed bullet entries; "
        "document the release changes in English under '## [Unreleased]' first"
    )

replacement = f"\n\n## [{new_ver}] - {today}\n\n{unreleased_body}\n\n"
updated = text[:start] + replacement + text[end:].lstrip("\n")

version_path.write_text(new_ver + "\n", encoding="utf-8")
changelog_path.write_text(updated, encoding="utf-8")
print(f"bumped version: {cur} -> {new_ver} ({today})")
PY
fi

APP_VERSION="$(tr -d '[:space:]' < "$VERSION_FILE")"
echo "== version: $APP_VERSION =="

python3 - "$APP_VERSION" "$CHANGELOG_FILE" "$ALLOW_UNRELEASED" <<'PY'
import re
import sys
from pathlib import Path

ver = sys.argv[1]
changelog_path = Path(sys.argv[2])
allow_unreleased = sys.argv[3] == "1"

semver_re = re.compile(
    r"^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)"
    r"(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?"
    r"(?:\+([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?$"
)
if not semver_re.fullmatch(ver):
    sys.exit(f"error: VERSION {ver!r} does not follow Semantic Versioning 2.0.0")

if allow_unreleased:
    sys.exit(0)

if not changelog_path.is_file():
    sys.exit("error: CHANGELOG.md is missing")

text = changelog_path.read_text(encoding="utf-8")
for ch in text:
    if "\u0400" <= ch <= "\u04ff":
        sys.exit("error: CHANGELOG.md must be written strictly in English")

header_re = re.compile(rf"^## \[{re.escape(ver)}\] - \d{{4}}-\d{{2}}-\d{{2}}\s*$", re.MULTILINE)
m = header_re.search(text)
if not m:
    sys.exit(
        f"error: CHANGELOG.md is missing section '## [{ver}] - YYYY-MM-DD'; "
        "document this build's changes in English before building"
    )

rest = text[m.end():]
nxt = re.search(r"^## \[", rest, re.MULTILINE)
section = rest[:nxt.start()] if nxt else rest
if not any(line.strip().startswith("- ") for line in section.splitlines()):
    sys.exit(f"error: CHANGELOG.md section for {ver} must contain detailed bullet items")
PY

if [[ ! -x "$ROOT/tesseract/install/bin/tesseract" ]]; then
  echo "error: tesseract/install is missing; run scripts/build-tesseract.sh first" >&2
  exit 2
fi
. "$ROOT/scripts/goshot-env.sh"

echo "== go build =="
go build -buildvcs=false -o goshot .
echo "build exit=$?"

echo "== bundle shared libraries =="
mkdir -p lib
for pattern in 'libtesseract.so*' 'libleptonica.so*'; do
  for f in "$GOSHOT_TESS_PREFIX/lib/"$pattern; do
    [[ -e "$f" ]] || continue
    cp -a "$f" lib/
  done
done
ls -l lib

echo "== runtime check without LD_LIBRARY_PATH =="
out="$(env -u LD_LIBRARY_PATH ldd ./goshot | grep -E 'libtesseract|leptonica')"
printf '%s\n' "$out"
if ! grep -Eq "$ROOT(/[.])?/lib/libtesseract" <<<"$out"; then
  echo "error: goshot does not load libtesseract from $ROOT/lib" >&2
  exit 3
fi
if ! grep -Eq "$ROOT(/[.])?/lib/libleptonica" <<<"$out"; then
  echo "error: goshot does not load libleptonica from $ROOT/lib" >&2
  exit 3
fi

echo "== portable layout smoke =="
portable="$(mktemp -d /tmp/goshot-portable-XXXXXX)"
cp ./goshot "$portable/"
cp -a lib "$portable/"
got_ver=""
if got_ver="$( cd "$portable" && env -u LD_LIBRARY_PATH ./goshot version 2>/dev/null )"; then
  if [[ "$got_ver" != "goshot $APP_VERSION" ]]; then
    echo "error: portable goshot reported '$got_ver', expected 'goshot $APP_VERSION'" >&2
    rm -rf "$portable"
    exit 4
  fi
  echo "portable version run: ok ($got_ver)"
else
  echo "error: portable goshot failed to start" >&2
  rm -rf "$portable"
  exit 4
fi
rm -rf "$portable"

echo "== done =="
echo "binary: $ROOT/goshot ($APP_VERSION)"
echo "for tests: source scripts/goshot-env.sh"
