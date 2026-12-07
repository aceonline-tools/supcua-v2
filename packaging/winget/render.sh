#!/usr/bin/env bash
# Usage: render.sh <tag> <exe> <sha256-sidecar> <out-dir> [package-id]
# Fails if the exe hash differs from the sidecar. Env: RELEASE_DATE (YYYY-MM-DD) overrides the date.
set -euo pipefail
[ $# -ge 4 ] || { echo "usage: $0 <tag> <exe> <sidecar> <out-dir> [package-id]" >&2; exit 2; }
tag=$1 exe=$2 sidecar=$3 out=$4 id=${5:-AceonlineTools.SupcuaV2}
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "bad tag: $tag" >&2; exit 2; }
[[ $id =~ ^[A-Za-z0-9]+(\.[A-Za-z0-9]+)+$ ]] || { echo "bad package id: $id" >&2; exit 2; }
version=${tag#v}
here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
if command -v sha256sum >/dev/null; then actual=$(sha256sum < "$exe" | cut -d' ' -f1); else actual=$(shasum -a 256 < "$exe" | cut -d' ' -f1); fi
expected=$(awk 'NR==1{sub(/^\\/,"",$1);print $1}' "$sidecar")
[[ $expected =~ ^[0-9a-fA-F]{64}$ ]] || { echo "sidecar has no valid sha256" >&2; exit 1; }
actual=$(tr a-f A-F <<<"$actual"); expected=$(tr a-f A-F <<<"$expected")
[ "$actual" = "$expected" ] || { echo "SHA256 MISMATCH: exe=$actual sidecar=$expected" >&2; exit 1; }
date=${RELEASE_DATE:-$(date -u +%F)}
url="https://github.com/aceonline-tools/supcua-v2/releases/download/$tag/supcua-v2.exe"
letter=$(tr A-Z a-z <<<"${id:0:1}")
dest="$out/manifests/$letter/${id%%.*}/${id#*.}/$version"
mkdir -p "$dest"
for t in "$here"/templates/*.yaml; do
  name=$(basename "$t"); name=${name//@ID@/$id}
  sed -e "s|@ID@|$id|g" -e "s|@VERSION@|$version|g" -e "s|@TAG@|$tag|g" \
      -e "s|@DATE@|$date|g" -e "s|@URL@|$url|g" -e "s|@SHA@|$actual|g" "$t" > "$dest/$name"
done
echo "$dest"
