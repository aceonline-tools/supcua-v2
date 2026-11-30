# Vietnamese “kịch bản” terminology

Base: `1ee3284a619efb1dcd6107ea1da876426aff1451` (main). Owner decision: 2026-11-30.

35 Vietnamese catalogue entries change. `changes.md` lists every old/new value. English raw JSON values and every other catalogue field are identical (`english-parity.json`). `{script}` is an interpolation parameter, not visible wording. No non-catalogue Vietnamese native literals or tests forbidding “kịch bản” were found. Existing Vietnamese assertions and plural fixtures are updated. The catalogue terminology test has plain, capitalized, and plural negative proofs and an allowed-parameter proof.

Fit rewordings: the status hint uses “Chờ hotkey kịch bản”; the file-save reason uses “Kiểm tra” instead of “Hãy kiểm tra” and the more specific “quyền ghi thư mục”. These preserve readiness, disk-space, and write-permission advice. At the 720×240 minimum editor size, the existing reason overflow drops from 331 px on main to 309 px; the tooltip still carries the full reason. A straight substitution produced 8 px of new horizontal clipping in the default editor toast; the final wording removes that regression and compensates for the longer notice title at minimum width.

Environment: macOS arm64, Node v26.5.0, installed Google Chrome; exact browser version is recorded in the matrix. Fresh filtered clone; source base is unchanged. Windows native rendering, tray interaction, and native font metrics are untested.

Validation logs are under `checks/`: Go suite, `npm ci`, 415 frontend tests, Svelte checks, generated i18n consistency, 55 simulator tests, tight Settings rows, editor layout, and save-notice checks. Save-notice coverage now includes 100/125/150% (24 Toggle/Separate × FHD/clamped × short/long cases).

The full matrix uses the production default and minimum client sizes at 100/125/150%. Main’s accepted T5a baseline is preserved compressed, with source and digest in `baseline-source.json`. The recorded T5a matrix contains a different script-list fixture in later cells (e.g. Auto attack is element 191 versus 125), so raw element-index deltas against that file cannot establish a wording regression. A fresh detached worktree at the exact main base runs the unchanged harness with identical initial fixtures, alongside this candidate. Compare all Vietnamese geometry findings and metric regressions with that fresh main run using `python3 docs/i18n/evidence/kich-ban/compare-fit.py`. This preserves per-axis growth >1 px and new wrapping/layout/scroll findings. Only the incidental `.chosen` class is normalized to allow theme-state differences; the same element index and clipping ancestor are still required. No finding is exempted because it is offscreen or shared with English.

Reproduction (from `frontend/`; substitute your Playwright installation and Chrome path):

```sh
export PLAYWRIGHT_DIR=/Users/yanmad27/.agents/skills/playwright-skill
export PW_CHROME='/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
# Run from the candidate repo root. Prepare a fresh detached main worktree first.
MATRIX_ROOT=/tmp/vi-kichban-baseline MATRIX_PORT=5897 MATRIX_OUT=/tmp/vi-kichban/docs/i18n/evidence/kich-ban/fresh-main node docs/i18n/evidence/kich-ban/run-matrix.mjs
MATRIX_ROOT=/tmp/vi-kichban MATRIX_PORT=5898 MATRIX_OUT=/tmp/vi-kichban/docs/i18n/evidence/kich-ban/paired-final node docs/i18n/evidence/kich-ban/run-matrix.mjs
python3 docs/i18n/evidence/kich-ban/compare-fit.py
# Each raw matrix returns 1 for existing baseline findings; compare against main separately.
cd frontend
SIM_TAGS=none SIM_PORT=5890 npm run sim
# In another terminal, from frontend/:
node ../docs/i18n/evidence/kich-ban/run-headless-e2e.mjs sim/e2e/i18n-settings-tight.mjs --base http://127.0.0.1:5894 --out ../docs/i18n/evidence/kich-ban/tight-rows.json
node ../docs/i18n/evidence/kich-ban/run-headless-e2e.mjs sim/e2e/editor-layout.mjs http://127.0.0.1:5890 ../docs/i18n/evidence/kich-ban/editor-layout vi
node ../docs/i18n/evidence/kich-ban/run-headless-e2e.mjs sim/e2e/save-notice.mjs http://127.0.0.1:5890 ../docs/i18n/evidence/kich-ban/save-notice vi
```

Screenshots retained in `screenshots/` show the main list header, editor title, and a hotkey conflict with a real matched-field label. `New Script` and `Shield refresh` in these shots are mock user names, outside the translated catalogue. The capture script can be run with the playwright-skill executor; set `KICH_BAN_APP_URL` and `PW_ARTIFACT_DIR` as needed. Selected editor/save screenshots accompany their numeric reports. Full JSON evidence is retained as deterministic `.json.gz` archives; `compare-fit.py` reads both compressed and uncompressed reports. Bulk intermediate screenshots are omitted from the committed evidence.

All final local browser checks run fully headless; no windows are opened or focused. The captured URLs are local test endpoints, never port 5710. No CSS or markup changes. No CI watch, merge, release, or tag action.

The full six-cell paired matrix is complete: **0 new or worsened Vietnamese findings**. Existing raw en→vi findings decrease from 513 on main to 465 on this candidate; these existing findings remain a limitation, not a zero-total-clipping claim. Both raw harnesses return 1 for those inherited findings; the comparison against main returns 0. Both sensitivity proofs detect deliberately overlong text.

| Scale | Default: new/worse | Minimum: new/worse |
|---|---:|---:|
| 100% | 0 | 0 |
| 125% | 0 | 0 |
| 150% | 0 | 0 |

Review follow-up: [four consistency edits, C5 evidence synchronization, comparator hardening, and fresh fit results](follow-up-changes.md). All final browser checks remain headless.
