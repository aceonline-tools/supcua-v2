# Two-column editor — review evidence

Base: `1ee3284a619efb1dcd6107ea1da876426aff1451` (v1.10.0 release).
Environment: macOS 26.6, Node 26.5.0, headless Chrome, current frontend in the
Windows sizing simulator. Every browser check explicitly runs headless; no OS
mouse/keyboard input or window activation is used. The simulator uses the shipped
bounds computation with modeled Windows frame/work-area metrics, not WebView2.

Script sits above Add action in a 600px left column; Actions is 260px wide on
the right (~70:30), with 8px between columns. At the HD 150% width clamp, left
is 598px and right stays 260px. Script contains only its settings; Add action
retains all four builder sections. Both visible columns end level (0px offset).
Natural Script/Add heights are 174/294px, with 9px bottom insets after their
last control/hint. Both Add sub-columns now end at 9px too: Mouse buttons remain at the shared 24px height; surplus space is distributed
between rows instead of leaving the former 55px bottom gap. All 22 Add-card
buttons (including the key capture) measure 24px in both languages at every
supported screen/scale. `compact-buttons.json` compares dimensions/rows with
9d80146 and records the 24/24px button heights and 9/9px sub-column gaps. Capture fields are 24px high. Changing Enabled or switching
Toggle/Separate leaves Script height and window bounds unchanged. New Script
and Edit Script also measure to the same size.

## Supported size matrix

Both languages agree. Window/work dimensions are physical pixels; row counts
are whole action rows whose DOM rectangles fit inside the list viewport with
36 actions loaded and list scrollTop=0. The five-action cases show all five.

| Screen | Scale | Work area | Window | Full rows (36 actions) | Scrollports with 5 / 36 actions |
| --- | --- | --- | --- | --- | --- |
| 1920×1080 | 100% | 1920×1032 | 912×613 | 16 | none / Actions list |
| 1920×1080 | 125% | 1920×1020 | 1140×767 | 16 | none / Actions list |
| 1920×1080 | 150% | 1920×1008 | 1368×920 | 16 | none / Actions list |
| 1366×768 | 100% | 1366×720 | 912×613 | 16 | none / Actions list |
| 1366×768 | 125% | 1366×708 | 1140×708 | 14 | left / left + Actions list |
| 1366×768 | 150% | 1366×696 | 1365×696 | 10 | left / left + Actions list |

Only HD 125/150% height-clamp; HD 150% also width-clamps by 2 CSS px. Every
left-card input/button is reachable after scrolling, and actual browser Tab
walks reach the final Unlock Keyboard button in both languages. Script and
Add action never scroll individually. All toolbar buttons stay on one row.
Window bounds never exceed the modeled work area. No button label truncates
in this matrix. The smaller 720×240 safety fixture can also pan horizontally;
it is outside the supported screen/scale matrix.

## Switch and title icons

Enabled reuses the existing Settings `Toggle`, its `.switch` styling and the
`editor.enabled` text. A label linked by id/for and aria-labelledby toggles it;
the colon is decorative and excluded from its accessible name. Space changes the bound script value,
produces a draft checkpoint, and persists through Close/reopen. The focus ring
is visible. Measured Script card height remains 174→174px.

| Title | Existing icon |
| --- | --- |
| Edit/New Script; Script card | braces |
| Add action | plus |
| Actions | list |
| Mouse | mouse |
| Keyboard | keyboard |
| Wait & Loop | repeat |
| Lock | key |

All eight icons measure 14×14px, 6px gap, centre offset 0px, aria-hidden=true,
and inherited title colour. Title weights stay unchanged. No icon paths or
catalog strings were added. The longer Vietnamese “kịch bản” wording remains
owned by the separate language PR; these titles have room for it.

See [native-layout-repair.md](native-layout-repair.md) for CI/run 46402996766
repairs, exact before/after numbers and the follow-up review changes.

## Verification

- `go test ./...`: passed on macOS (Windows-specific code is for CI).
- `npm ci`: passed, no vulnerabilities.
- `npm test -- --maxWorkers=2`: 415 tests passed, 40 files. Two workers avoid
  resource contention with headless Chrome; an earlier parallel run hit the
  5s test timeout in two unchanged i18n stress tests.
- `npm run check`: 0 errors, 0 warnings; `npm run i18n:check`: passed.
- `npm run sim:test`: 55 tests passed, 2 files.
- `editor-layout.mjs`: en/vi, all 12 screen/scale/language cells, 5/36 actions,
  New/Edit and Toggle/Separate size stability, switch Space/focus/stability,
  title icon geometry, scrollport allowlist, work-area bounds and reachability.
- `save-notice.mjs`: 16 cases per language (32 total), short/long failures,
  Toggle/Separate, FHD/extreme clamp, 100/150%; no overlap with controls or
  header text, full tooltip, unchanged editor/footer/Close bounds.
- `editor-coverage.mjs`: both languages; every action/dialog presentation,
  actual capture event and save/reopen, live-language draft/focus preservation,
  invalid Raw JSON, conflict field, failed save/discard. Capture injection now
  waits for the acknowledged hotkey operation rather than a stale mouse ID.
- `editor-interactions.mjs`: both languages, natural and HD 150% clamped;
  all 21 Add buttons produce the original action payloads; draft checkpoints,
  Raw JSON, Close/reopen, Enabled Space/persistence, drag order and insertion
  caret, fixed capture height, 32→0-key sequence field stability. Drag testing
  caught a trailing grip click resetting selection; row clicks now ignore the
  grip so the insertion caret remains after the moved action.

The broad `i18n-layout.mjs --no-visible` scan is recorded separately and is
**not a green check**: 591 raw findings, versus the recorded baseline’s 513.
The +78 are six deliberate toast-ellipsis findings and 72 initial off-scroll
findings in the unsupported safety fixture. It includes unrelated main/Settings surfaces, deliberate
ellipsis and the unsupported 720×240 safety fixture. The full report, baseline
comparison and exact counts are in `i18n-summary.json` / `i18n-report.json.gz`.
Supported editor button clipping/reachability and toast behaviour are verified
by the passing focused checks above; the raw scanner is not silently exempted.

No Go/TS bounds computation, measurement handshake, capture/RCtrl/overlay rules,
Settings/main-list/status-bar/language files changed. No extra calls, waits or
measurement rounds were added on open. Native Windows focus/snap/maximize,
WebView2 rendering and open latency remain CI verification; the headless sim
cannot establish those outcomes. No CI watch, release, merge or tags performed.

## Files and reproduction

- `<en|vi>-<fhd|hd>-<100|125|150>-<5|36>.png`: 24 clean editor-only screenshots.
- `*-36-left-bottom.png`: four extra clamped screenshots showing lower controls.
- `en-save-toast.png`, `vi-save-toast.png`: representative long-reason toast proof.
- `layout-results-en.json`, `layout-results-vi.json`: per-case geometry, rows,
  scrollports, controls/Tab reachability and icon measurements.
- `interactions.json`, `coverage-results.json`, `save-notice-{en,vi}.json`:
  interaction and toast results; `unit-tests.txt`: local suite output.

From `frontend`, start `SIM_TAGS=none SIM_PORT=5810 npm run sim`. Then run from
repository root (PLAYWRIGHT_DIR points to an installation with Playwright; install its bundled
Chromium, or set PW_CHROME to an explicit headless-compatible Chrome executable):

```sh
PLAYWRIGHT_DIR=/path/to/playwright node frontend/sim/e2e/editor-layout.mjs http://127.0.0.1:5810 frontend/sim/e2e/evidence/editor-tall en
PLAYWRIGHT_DIR=/path/to/playwright node frontend/sim/e2e/editor-layout.mjs http://127.0.0.1:5810 frontend/sim/e2e/evidence/editor-tall vi
PLAYWRIGHT_DIR=/path/to/playwright node frontend/sim/e2e/editor-interactions.mjs http://127.0.0.1:5810 /tmp/editor-interactions
PLAYWRIGHT_DIR=/path/to/playwright node frontend/sim/e2e/editor-coverage.mjs http://127.0.0.1:5810 /tmp/editor-coverage
PLAYWRIGHT_DIR=/path/to/playwright node frontend/sim/e2e/save-notice.mjs http://127.0.0.1:5810 /tmp/save-en en
PLAYWRIGHT_DIR=/path/to/playwright node frontend/sim/e2e/save-notice.mjs http://127.0.0.1:5810 /tmp/save-vi vi
PLAYWRIGHT_DIR=/path/to/playwright node frontend/sim/e2e/i18n-layout.mjs --out /tmp/i18n --no-visible
```

Stop the simulator when finished. All browser/simulator processes launched for these checks were closed.
The superseded preflight A/B screenshots
and prototype measurements are excluded from this deliverable.
