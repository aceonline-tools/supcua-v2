# PR 55 rebase verification

Original head: 87d9ea3; original base: 9a38bf3. Rebased with `git rebase origin/main` onto 321586e490d6a00013fa3481f1e905318541bfe5. All seven commits replayed without conflicts. No production change needed: the existing absolutely positioned toast occupies header whitespace and preserves card/window dimensions.

Environment: macOS arm64, Node 26.5.0, installed Google Chrome, Playwright skill installation. Simulator: `SIM_TAGS=none SIM_PORT=5800 npm run sim`. Browser commands use `PLAYWRIGHT_DIR=/Users/yanmad27/.agents/skills/playwright-skill`; save-notice also uses `PW_CHROME=/Applications/Google Chrome.app/Contents/MacOS/Google Chrome`.

- `go test ./...`: 17 packages passed, 6 packages without tests; Windows-only selftests remain for CI.
- `npm ci --no-audit --no-fund`: passed, 91 packages installed.
- `npm test`: 33 files, 343 tests passed.
- `npm run check`: zero errors/warnings.
- `npm run sim:test`: 2 files, 55 tests passed.
- `node frontend/sim/e2e/editor-layout.mjs http://127.0.0.1:5800 frontend/sim/e2e/evidence/editor-layout/rebased`: 3 scaling cases and 4 clamp cases passed. Card bottoms within 1 CSS px, normal card slack 9–11 px; reachability and capture heights passed. See layout-results.json and screenshots.
- `node frontend/sim/e2e/save-notice.mjs http://127.0.0.1:5800 frontend/sim/e2e/evidence/editor-layout/save-notice`: 16 cases passed, every combination of Toggle/Separate, FHD (1920x1080)/height-clamped (1366x400 work area), short/long reason and 100/150% scaling. Zero toast intersections with underlying controls, zero header-text intersections. Window/footer/Close/card bounds unchanged. See ../save-notice/results.json for measured rectangles and ../save-notice/save-toast-*.png for visible-toast screenshots.

Initial save-notice invocation failed because its default bundled Chromium was absent; rerunning with installed Chrome passed. This was an environment failure, not an application failure. Native Windows/WebView2 and CI are not run here. All hotfix files outside the existing layout changes remain identical to main; no key handling or save behaviour was changed in this follow-up.

changed-paths.txt lists the complete candidate diff against main, including evidence.
