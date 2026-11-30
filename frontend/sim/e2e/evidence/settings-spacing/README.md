# Settings spacing and title icons

Base: `1ee3284a619efb1dcd6107ea1da876426aff1451` (main after v1.10.0).

Production changes are limited to five card headings in `Settings.svelte` and Settings selectors in `app.css`. The existing 8px inter-card margins become 20px; the final card retains its existing 8px bottom margin. Every card's height, header padding, row height and row padding are unchanged. Heading icons use the existing `Icon` component and paths; see [icons.md](icons.md).

## Measured default FHD window

Both languages have identical values. Expanded and collapsed sidebars were measured at all scales. The logical viewports match `sim/src/sizing.ts` (984px wide; height reduced by FHD work-area clamping at higher DPI). All already scrolled before this change; no viewport gains a new scrolling state.

| Scale | Pane height | Expanded content before → after | Collapsed content before → after |
|---|---:|---:|---:|
| 100% | 921px | 1274 → 1322px | 1258 → 1306px |
| 125% | 777px | 1274 → 1322px | 1258 → 1306px |
| 150% | 633px | 1274 → 1322px | 1258 → 1306px |

All four card gaps measure 8px before and 20px after. All five icons measure 14×14px with a 0px vertical centre offset against both the heading box and its title text span, and an actual 6px gap to the text. All have `aria-hidden=true`. Card heights and every row's height/padding match the baseline in all 12 language/scale/sidebar combinations. Only headings retain bold weight.

## Evidence and reproduction

Run from `frontend/`, with `PLAYWRIGHT_DIR` pointing to a package containing Playwright. `PW_CHROME` optionally selects an installed Chrome executable. Every launch is explicitly headless; no native input or window activation is used.

```sh
PLAYWRIGHT_DIR=/path/to/playwright PW_CHROME=/path/to/chrome node sim/e2e/settings-spacing.mjs before
# apply the production Settings changes
PLAYWRIGHT_DIR=/path/to/playwright PW_CHROME=/path/to/chrome node sim/e2e/settings-spacing.mjs after
node sim/e2e/settings-spacing-compare.mjs
```

`before/measurements.json` and `after/measurements.json` contain geometry and environment details. Screenshots are `before/{en,vi}-{100,125,150}-expanded{,-bottom}.png` and `after/…`; both also include `{en,vi}-100-collapsed{,-bottom}.png`. Top and bottom views show every card despite the pre-existing scrolling. Auxiliary per-finding screenshots are omitted to avoid retaining provisional images from interrupted runs. Their screenshot references are removed from the packaged visibility audits; all measured cases, clipping geometry, artifacts, and covered-control diagnoses remain. The requested top/bottom screenshots show the exact baseline and final 14px-icon candidate.

The baseline matrix was interrupted by the room-wide stop instruction after five viewport combinations. `before/layout/overflow-report.json.gz` holds those completed combinations. The final 150% minimum combination was completed separately using:

```sh
PLAYWRIGHT_DIR=/path/to/playwright PW_CHROME=/path/to/chrome node sim/e2e/i18n-layout.mjs --settings --scaling 150 --window minimum --out sim/e2e/evidence/settings-spacing/before/layout-last
```

The comparator combines that report with the first five, replacing any partial visibility-audit entries for the final viewport. Both raw reports are retained. The `--settings` harness now skips unrelated editor scenarios; optional `--scaling` and `--window` filters support resuming a specific viewport. Unfiltered behavior is unchanged. Both existing harnesses now explicitly request headless mode.

## Limits

This is macOS Chrome/MockBackend evidence. It does not establish native Windows WebView2/Segoe UI rendering. The app already scrolls at FHD 100%; its scroll extent increases by 48px, exactly the four larger gaps. Existing stale-update-message truncation remains; raw scanner findings also include normal offscreen content. Compare user-visible clipping after user-scroll separately from those raw offscreen findings. CI is owned by Lead and was not watched here.

## Final results

- `npm ci`: pass, 0 vulnerabilities.
- `npm test`: 415 tests in 40 files pass.
- `npm run check`: 0 errors, 0 warnings.
- `npm run i18n:check`: pass.
- `npm run sim:test`: 55 tests in 2 files pass.
- `go test ./...`: pass (output in `go-test.log`).
- Tight rows: 21 rows/statuses × 24 viewport/sidebar/language combinations, zero regressions before and after; zero added English or Vietnamese clipping/wrapping against baseline.
- Layout: four existing stale-update-message Vietnamese findings in each of six viewports (24 total before and after). Both complete matrices therefore exit 1 for these known findings; this is not a clean absolute layout pass.
- `node sim/e2e/settings-spacing-compare.mjs`: pass. Twelve geometry combinations have unchanged card/row internals, 8→20px gaps, centred 14px decorative icons with 6px text gap, no new scrolling, and no new user-visible clipping. Details/counts are in `comparison.json`.

Environment: macOS, Node v26.5.0, headless installed Chrome 158.0.8127.37, MockBackend. Native Windows rendering and CI results remain outside this local evidence.

Large layout/audit JSON reports are gzip-compressed without dropping measured data, to keep reviewable source diffs small. The comparator accepts either generated `.json` or packaged `.json.gz`; `gzip -dc <file.json.gz>` reads the exact report.
