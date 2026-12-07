# winget packaging

`.github/workflows/winget.yml` renders and validates a winget **portable** manifest for a GitHub Release
(`supcua-v2.exe`, x64) and uploads it as the artifact `winget-manifest-<tag>`. It does **not** publish anything.

- Package identifier: `AceonlineTools.SupcuaV2` — **provisional** (Publisher.Package; publisher matches the exe's `CompanyName` = `aceonline-tools`). Pass a different id as the 5th arg of `render.sh` if you change it.
- License is `Proprietary` (the repo has no license file); winget-pkgs accepts that value.
- Runs: `workflow_dispatch` (tag input), `workflow_call` (from release-please.yml), and PRs touching these files (validates the latest release).
- Render locally: `packaging/winget/render.sh v1.16.1 supcua-v2.exe supcua-v2.exe.sha256 out/` (fails on exe/sidecar hash mismatch). Tests: `packaging/winget/test/render_test.sh`.

## Submit the first version (manual, one time per release)

1. Download the artifact: `gh run download <run-id> -n winget-manifest-v1.16.1 --dir manifests` (re-run `gh workflow run winget.yml -f tag=vX.Y.Z` if needed). That gives `manifests/a/AceonlineTools/SupcuaV2/<version>/` with three YAML files.
2. Fork `microsoft/winget-pkgs`, create a branch, copy the `manifests/` tree into the fork root, commit, and open a PR to `microsoft/winget-pkgs`. Its bot validates the manifest and a moderator reviews; once merged, `winget install AceonlineTools.SupcuaV2` works.
3. Alternative: `wingetcreate update AceonlineTools.SupcuaV2 --version <ver> --urls https://github.com/aceonline-tools/supcua-v2/releases/download/v<ver>/supcua-v2.exe --submit` for later releases (first submission: `wingetcreate new <exe url>`).

Note: winget-pkgs may flag unsigned/SmartScreen-reputation issues for an unsigned exe; the PR bot reports it.

## Limits

- The workflow needs winget on the runner (`windows-latest` ships v1.11.510). If it is missing the job fails closed; there is no fallback provisioning, so pin a runner image that ships winget or add signature-verified provisioning of App Installer + dependencies.
