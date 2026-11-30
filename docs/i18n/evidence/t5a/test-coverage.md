# T5a test coverage and reproduction

Base: `a2bf8aa15b55a7ab35e6f1f16956000bc6a407cf` (PR #51).
Environment: macOS arm64, Node v26.5.0, Go go1.26.5, installed Google Chrome 158.0.8127.37.

The existing `locale/catalog_test.go` and `frontend/src/i18n/i18n.test.ts` suites were extended; there is no second parity/literal suite.

| Rule | Production check | Negative proof |
|---|---|---|
| Every catalog id has nonempty Vietnamese | Go `TestCatalogParity`; frontend `has no problems` | Every id is cloned independently and its Vietnamese removed; both runners require that id's `missing vi` error |
| Referenced ids exist | Go `TestReferencedIDsExistAndNoDeadIDs`; frontend reference scan now includes generated ids | Temporary unknown `locale.T`, `locale.TL`, frontend `t`, and generated-id references; frontend also deletes a referenced entry from a cloned catalog |
| Migrated files contain no unapproved UI literals | Existing literal scan and stale/reason checks | Synthetic Svelte text, a11y attributes, expression and binding literals; temporary unlisted hit/stale entry/bad reason |
| No silent unenrolled component/library with UI text | New enrollment audit runs the same scanner across all component/library source files | Existing scanner negative proofs establish text sensitivity; audit rejects any detected text outside enrolled files |
| Vietnamese equals English only with `same:true` and `why` | Existing catalog validation | Cloned entry with Vietnamese replaced by English; cloned identical entry with `same:true` but `why` removed |
| English is unchanged | Existing English baseline test and generated-id freshness | Existing suite; baseline and generated ids are unchanged in T5a |

All runtime components/libraries are enrolled. The only non-enrolled library files are `src/lib/icon-scan.ts` (test scanner, no product UI) and `src/lib/test-editor.ts` (test fixture, no product UI). Diagnostic source, layout-scan diagnostic messages, and SVG path data are enrolled with exact per-literal allowlist entries (`diagnostic`, `dev-only`, `code`). No product UI text was found outside the enrolled set.

The matrix found the unassigned-hotkey placeholder at 70px inside 65–67px boxes in Separate mode. `common.none` is shortened from “(không có)” to “(trống)” without component/CSS changes.

N1: `editor.actionKeyDown`, `editor.keyDown`, and `editor.typeKeyDown` use “Giữ phím”; Key Up remains “Nhả phím”. Assertions preserve the distinction from Key Press “Nhấn phím”. Glossary §9 row 43 agrees.

The layout scanner now reports every clipping ancestor rather than stopping at the first one. A shorter Vietnamese string may fit an inner ellipsis box while both languages still exceed the same outer clip. Reporting all ancestors retains the English outer finding, rather than falsely treating that Vietnamese outer finding as new. A nested-clipping unit test covers both ancestors; no findings are exempted.

Reproduce local suites from the repository root:

```sh
go test ./...
npm --prefix frontend ci
npm --prefix frontend test
npm --prefix frontend run check
npm --prefix frontend run i18n:check
npm --prefix frontend run sim:test
```

Reproduce browser matrix from `frontend/` with a simulator serving this checkout:

```sh
SIM_TAGS=none SIM_PORT=5860 npm run sim
# separate terminal; PLAYWRIGHT_DIR contains node_modules/playwright
PLAYWRIGHT_DIR=/path/to/playwright-installation \
PW_CHROME='/Applications/Google Chrome.app/Contents/MacOS/Google Chrome' \
node sim/e2e/i18n-layout.mjs --base http://127.0.0.1:5864 \
  --out ../docs/i18n/evidence/t5a/run
```

Editor states are driven in the production editor preview on the same simulator-served working tree. Action descriptions use the unchanged catalog English already matched to Go by C5's literal proof, and the production Vietnamese formatter. The harness replaces only its English fixture labels: the mock omits `wait_for_image`/`if_image`, ignores `mouse_move.source='found'`, and differs for loop wording. Product MockBackend and Go are untouched; their incomplete simulator parity remains a residual outside this task. This is Chromium/macOS evidence only: Windows WebView2/Segoe UI metrics, native surfaces, cross-window live switch, and persisted restart were not manually exercised; T5b was dropped for this release.

ActionDialog coverage follows the accepted clarification: every catalog action appears in EditorScreen; only types with `params.length > 0` open an ActionDialog. Parameterless types return without a dialog in `frontend/src/lib/editor.svelte.ts:187–191`; each is recorded as “no dialog by design” in `actionCoverage` in the machine-readable results.

Below-fold scans reset scroll positions before each language. Each action row, action tool, builder control, and footer is scrolled into view and rescanned for its own descendants, in addition to the initial whole-document scan. Modal backgrounds are treated as inert in the browser test, as in the existing main-window harness. Text in inert/hidden subtrees is excluded; the active dialog still receives the full clipping/reachability scan. A unit test covers inert background text. Every remaining Vietnamese finding is reported, including baseline violations.

During a parallel Chrome/test run, `go test ./...` failed once in the pre-existing `bridge.TestCaptureLateTimerAndSerializedBackend`: the test gives capture a 40ms inactivity deadline and relies on 20ms sleeps. Earlier full runs passed. The failure log is retained in the evidence; the final full Go run is performed after browser work to avoid conflating this timing-sensitive check with i18n changes.

The accepted keyboard pair is “Khóa phím / Mở khóa phím” in action rows, builder buttons, and type titles. The former unlock row measured 118.67px from x867.41 to x986.08 against viewport right984px; English ended at x977.30px. The contract glossary records the abbreviation. Final `rowMeasurements` record both languages at every scale and window size.

## Repair of the first candidate

Same-key clipping is now compared by x/y pixel amount; a growth greater than 1px is a regression. Unit proofs cover save-reason 524/479 → 552/485, update-error 230/200 → 255/200, the 1px tolerance, and vertical growth. Editor tests use actual `editor.measured` data through `editorBounds`/`editorFrame` for default, and `EDITOR_MIN_CSS` 720×240 for minimum. Main minimum 624×381 and editor minimum 720×240 are each one CSS layout repeated at three raster scales, not three independent width tests.

Enrollment is checked across every frontend source, including API files. `frontend/src/i18n/enrollment-exclusions.json` gives an explicit per-file reason for API infrastructure/fixtures, generated types, re-exports and test scanners. Negative proofs introduce unenrolled component/API prose and remove an existing file from enrollment. The Go `collectRefsRoots` temporary-tree test exercises nested .go/.ts/.svelte files and excludes test files, wrong extensions, generated ids and third_party.

Every raw covered finding records its hit-test coverer. The visibility audit scrolls only user-scrollable auto/scroll ancestors, waits for paint, rechecks hit tests and captures each deduplicated visible case. `i18n-covered-proof.mjs` establishes that closing ProcessPicker restores all five affected Settings targets in both languages.

Release decision, 2026-11-30: visible clipping ships as known limits; T5b manual Windows/FHD/native evidence and final A/B timing are dropped. Native vi coverage rests on Windows CI self-tests (`-lang vi`); no manual native evidence is claimed. `visible-clipping.md` is the known-limits source.

To reproduce the open/closed picker hit-test proof:

```sh
PLAYWRIGHT_DIR=/path/to/playwright-installation \
node frontend/sim/e2e/i18n-covered-proof.mjs http://127.0.0.1:5864 /tmp/covered-dismiss-proof.json
```

The full browser matrix now exits 1 because magnitude-aware regressions are reported as known limits, rather than suppressed. This is distinct from the passing Go/frontend/type/catalog/simulator suites. The measured editor default is 1074×444 CSS and the minimum is 720×240 CSS; earlier editor evidence at main-window client sizes is removed.
