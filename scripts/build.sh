#!/usr/bin/env bash
# Single build path for supcua-v2.exe, shared by release.sh, CI and the
# release-build action: frontend -> ui/webview/assets/dist -> go-winres -> go build.
# Never tags, pushes or uploads, and never calls git.
#
# Usage: scripts/build.sh [--plain] [--version X] [--out DIR]
#   --plain      accepted and ignored (the build is always plain)
#   --version X  value for version.Version and the exe VERSIONINFO (default: dev)
#   --out DIR    output directory (default: repository root)
# Env: BUILD_ROOT overrides the repository root (used by the composite action).
#
# VERSIONINFO (winres/winres.tmpl.json carries the static fields): FileVersion and
# ProductVersion strings are the full --version value. The numeric fixed
# FILEVERSION/PRODUCTVERSION is X.Y.Z.0 from the leading numeric X.Y.Z of the
# version (1.12.3 -> 1.12.3.0, 0.0.0-ci.abc -> 0.0.0.0, 1.2.3-rc.1 -> 1.2.3.0)
# and 0.0.0.0 when the version does not start with X.Y.Z (dev, 0.0.0-test -> 0.0.0.0).
set -euo pipefail

MODULE="github.com/yanmad27/supcua-v2"
EXE="supcua-v2.exe"

die() { echo "build.sh: $*" >&2; exit 1; }
need() { command -v "$1" >/dev/null 2>&1 || die "$1 not found in PATH${2:+ ($2)}"; }

VERSION=dev
OUT=
while [ $# -gt 0 ]; do
  case "$1" in
    --plain) shift ;;
    --version) [ $# -ge 2 ] || die "--version needs a value"; VERSION="$2"; shift 2 ;;
    --out) [ $# -ge 2 ] || die "--out needs a value"; OUT="$2"; shift 2 ;;
    -h|--help) sed -n '2,17p' "$0"; exit 0 ;;
    *) die "unknown argument: $1" ;;
  esac
done
[[ "$VERSION" =~ ^[0-9A-Za-z._+-]+$ ]] || die "invalid version: $VERSION"

ROOT="${BUILD_ROOT:-$(cd "$(dirname "$0")/.." && pwd)}"
[ -n "$OUT" ] || OUT="$ROOT"
mkdir -p "$OUT"
OUT="$(cd "$OUT" && pwd)"
cd "$ROOT"

if command -v go1.25.0 >/dev/null 2>&1; then
  GOROOT="$(go1.25.0 env GOROOT)"
  export GOROOT
  PATH="$GOROOT/bin:$PATH"
fi

need go
need go-winres "go install github.com/tc-hib/go-winres@v0.3.3"

DIST="ui/webview/assets/dist"
BACKUP="$(mktemp -d)"
SYSO=rsrc_windows_amd64.syso
WINRES_JSON=winres/winres.gen.json
shopt -s nullglob
SYSOS=(*.syso)
shopt -u nullglob
[ ${#SYSOS[@]} -eq 0 ] || die "pre-existing .syso would be linked into the exe: ${SYSOS[*]} - remove it and rerun"
cp -Rp "$DIST/." "$BACKUP/"
cleanup() {
  rm -rf "$DIST"
  mkdir -p "$DIST"
  cp -Rp "$BACKUP/." "$DIST/"
  rm -rf "$BACKUP"
  rm -f "$WINRES_JSON" "$SYSO"
}
trap cleanup EXIT

if [ -d frontend ]; then
  need node
  need npm
  echo "==> Building frontend..."
  (cd frontend && npm ci --ignore-scripts && npm run build)
  [ -f frontend/dist/index.html ] || die "frontend build produced no dist/index.html"
  rm -rf "$DIST"
  mkdir -p "$DIST"
  cp -R frontend/dist/. "$DIST/"
  rm -f "$DIST/.gitkeep"
else
  echo "==> No frontend/ directory; building with the placeholder UI"
fi

NUMVER=0.0.0.0
if [[ "$VERSION" =~ ^([0-9]+\.[0-9]+\.[0-9]+)([^0-9].*)?$ ]]; then NUMVER="${BASH_REMATCH[1]}.0"; fi
echo "==> Generating icon, manifest and VERSIONINFO resource ($VERSION, fixed $NUMVER)..."
sed -e "s/@VERSION@/$VERSION/g" -e "s/@NUMVER@/$NUMVER/g" winres/winres.tmpl.json > "$WINRES_JSON"
go-winres make --in "$WINRES_JSON" --arch amd64 --out rsrc

export GOOS=windows GOARCH=amd64
LDFLAGS="-H windowsgui -s -w -X $MODULE/version.Version=$VERSION"

echo "==> Building $EXE (version $VERSION) with $(go version)"
go build -buildvcs=false -trimpath -ldflags="$LDFLAGS" -o "$OUT/$EXE" .

if command -v sha256sum >/dev/null 2>&1; then HASH="$(sha256sum "$OUT/$EXE")"; else HASH="$(shasum -a 256 "$OUT/$EXE")"; fi
echo "==> Built $OUT/$EXE ($(wc -c < "$OUT/$EXE" | tr -d ' ') bytes)"
echo "sha256 ${HASH%% *}"
