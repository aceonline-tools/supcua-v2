#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
t=$(mktemp -d); trap 'rm -rf "$t"' EXIT
printf 'fake exe' > "$t/a.exe"
h=$( (sha256sum "$t/a.exe" 2>/dev/null || shasum -a 256 "$t/a.exe") | cut -d' ' -f1)
echo "$h  supcua-v2.exe" > "$t/ok.sha256"
echo "$(printf '0%.0s' {1..64})  supcua-v2.exe" > "$t/bad.sha256"
echo "garbage" > "$t/junk.sha256"
d=$(RELEASE_DATE=2026-01-02 "$here/render.sh" v1.2.3 "$t/a.exe" "$t/ok.sha256" "$t/out")
[ "$d" = "$t/out/manifests/a/AceonlineTools/SupcuaV2/1.2.3" ] || { echo "bad path $d"; exit 1; }
[ "$(ls "$d" | wc -l)" -eq 3 ]
H=$(tr a-f A-F <<<"$h")
grep -q "InstallerSha256: $H" "$d/AceonlineTools.SupcuaV2.installer.yaml"
grep -q "download/v1.2.3/supcua-v2.exe" "$d/AceonlineTools.SupcuaV2.installer.yaml"
grep -q "PackageVersion: 1.2.3" "$d/AceonlineTools.SupcuaV2.yaml"
grep -q "releases/tag/v1.2.3" "$d/AceonlineTools.SupcuaV2.locale.en-US.yaml"
! grep -rq '@[A-Z]*@' "$d"
if "$here/render.sh" v1.2.3 "$t/a.exe" "$t/bad.sha256" "$t/o2" 2>"$t/err"; then echo "mismatch not detected"; exit 1; fi
grep -q MISMATCH "$t/err"; [ ! -e "$t/o2" ]
! "$here/render.sh" v1.2.3 "$t/a.exe" "$t/junk.sha256" "$t/o3" 2>/dev/null
! "$here/render.sh" 1.2.3 "$t/a.exe" "$t/ok.sha256" "$t/o4" 2>/dev/null
echo "render tests passed"
