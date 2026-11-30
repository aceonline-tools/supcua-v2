# C3 verification and downstream handoff

Original base: `70eca98468ce1925721b78b1220b1289c519b5a0` (`feat/i18n-core`). Review revision merges main `ac0e496` through merge commit `df5763d` (#48, #49, and release #52), without conflicts. Source and evidence are committed together on `feat/i18n-main`.

The main-window UI (excluding the Settings body and editor) translates live into Vietnamese. `AppStore.init()` adopts the persisted language without mounting Settings; `settings.changed.language` applies before the settings refetch. Retained errors, save failures, update failures, recorder messages, and validation messages translate at presentation time. English catalogue values already present at the base are unchanged; baseline additions capture the migrated English literals.

## Results

- macOS 26.6 arm64, Node 26.5.0, installed Google Chrome through Playwright.
- `npm test`: 37 files, 368 tests passed, including comparison/conditional literal-scan negative proofs, saved-language startup, retained-error rendering without calls, update stale/apply failures, client timeout/disconnection, save.failed, and editor stage/recovery mapping.
- `npm run check`: 0 errors, 0 warnings.
- `npm run build` and `npm run sim:build`: passed. The simulator compiler fix affects its shell build configuration; the app build configuration is unchanged.
- `npm run sim:test`: 2 files, 53 tests passed.
- `go test ./locale ./bridge ./model`: all three packages passed.
- `overflow-report.json` and `overflow-report.md`: all 6 default/minimum × 100/125/150% combinations, 15 main-window states × 2 languages, plus 12 paired loader states. Reduced CSS viewports are 984×921, 984×777, 984×633, and minimum 624×381. **0 Vietnamese regressions**; 836 English findings and 824 Vietnamese findings remain listed. An intentionally overlong translation creates 2 detected regressions. Focused sidebar DOM node survives every language switch.
- `shots/`: 45 FHD (1920×1080) Vietnamese simulator screenshots: 13 C3 states plus 2 loader states, each at 100/125/150%. Raw viewport screenshots also live next to the reports; equal-size minimum viewport samples retain the last (150%) capture. The structured report retains every scale's independent scan.

## Reproduce

From `frontend/`:

```sh
npm test
npm run check
npm run build
npm run sim:test
npm run sim:build
SIM_TAGS=none SIM_PORT=5800 npm run sim
```

In another terminal, with Playwright already installed:

```sh
PLAYWRIGHT_DIR=<directory containing node_modules/playwright> \
PW_CHROME=<optional installed Chrome executable> \
node sim/e2e/i18n-layout.mjs --sim http://127.0.0.1:5800 \
  --out ../docs/i18n/evidence/c3
```

Without `--sim`, the harness still runs the complete geometry scan using its own Vite server. `--base` chooses an existing app dev server. The screenshot harness exposes the AppStore only by modifying the served entry module in the browser; no debug API was added to the shipped app.

## Scope and limits

The inherited diff was reviewed and completed, not treated as proof. It adds 69 catalogue ids and activates existing pending C3 entries. The seed inventory has 90 entries / 83 proposed ids in changed paths; repeated entries reuse catalogue ids. The editor's own messages among those entries remain C5, with only the necessary AppStore compatibility adapter in C3. The literal scan is the completeness guard for every listed C3 file, including unchanged Toggle.svelte and the newly authorized main.ts.

Allowlist: sidebar strings are brands; the stale-update English sentinel and ApiError class name are code identities; media queries and loader `visible` state are CSS; the three client English messages are diagnostic ApiError fallback text, rendered via their translated stable codes. No user-facing editor-failure fallback was allowlisted.

Lead authorized these additional compatibility/build files: EditorApp.svelte (ErrorRef presentation only), lib/editorWindow.test.ts (ErrorRef assertions only), LanguageSetting.svelte (remove startup sync and retain refs), main.ts (translated loader prefix), sim/vite.config.ts and sim/build-static.mjs (compile the existing transitive Svelte-rune import). Associated test fixture adaptations follow the C3 ErrorRef change. No Settings.svelte, ProcessPicker.svelte, native or editor implementation files were changed.

C5 input: AppStore uses a temporary EditorHost adapter retaining the editor's string-error interface; EditorApp renders the shared ErrorRef. C5 can replace that adapter when it migrates the editor store. C4 owns Settings body wording; the harness scans it only for changes relative to English.

Chromium/macOS evidence does not verify Windows Segoe UI glyph metrics, native boot injection, or first-paint behavior in WebView2. Native injection is supplied by C2; lang-init tests cover host-provided boot strings and the no-host English fallback. Existing minimum-window clipping is preserved as baseline evidence, not claimed fixed. Simulated loader failures intentionally retain the development-only diagnostic suffix; real ApiError suffixes use translated ErrorRefs.

The room journal rejected task `i18n-c3` with `unknown-task`; this does not affect repository verification.

## Review revision after 6fadc72

S1: `reveal` maps to `error.internal.editor_reveal`, with English `The editor stopped: the editor window could not be shown`, preserving the prefix and exact Go message. Unknown stages map to `error.internal.editor_stopped` (`The editor stopped`). The integration test reads the current Go failure stages, asserts every stage equals `The editor stopped: ${message}` and checks the Vietnamese reveal message, and verifies that shutdown is suppressed before event emission.

S2: non-ApiError exceptions retain the `error.something_wrong` identity; a thrown TypeError is rendered as `Something went wrong` / `Đã xảy ra lỗi`, without exposing diagnostic text.

N3: a request sequence rejects `settings.get` responses older than the last successfully applied response before they mutate settings or language. The applied counter advances only after settings are assigned, so a newer failed request cannot discard an older success. Two failure-order tests cover a newer failure both before and after the older response applies. A controlled out-of-order response test proves that a late English response cannot overwrite the newer Vietnamese one.

N5: layout keys now include the document element index, so two generic paragraphs cannot mask each other. Every Vietnamese finding in the final JSON/Markdown is explicitly classified against the same English element and viewport. No scan-artifact exemptions or ellipsis markers were introduced.

Wording: `common.capture` is used only for hotkey assignment in HotkeyRecorder, so `Gán phím` needs no coordinate-capture split. Other requested wording changes are applied; glossary row 39 now uses `Tách riêng`. Lead revised the status/lock wording after the initial requested table produced 246 findings across the matrix (including paired loader scans): the ready subtitle measured 184px in its 176px box; lock labels wrapped at minimum size and raised the status row from 48px to 52px. The final wording is `Sẵn sàng nhận hotkey script`, `Chuột: khóa` / `Chuột: mở khóa`, and `Bàn phím: khóa` / `Bàn phím: mở khóa`. Every other requested wording change remains. No CSS or layout changes were authored; main's merged ProcessPicker CSS is upstream work. Existing English catalogue values are unchanged.

`revision-changed-paths.txt` lists the complete delta since 6fadc72, including main's merged files; `revision-authored-paths.txt` isolates the review fixes and regenerated evidence relative to df5763d. C5 adapter and notification-label inputs remain unchanged from the original candidate. CI is dispatched on the final pushed commit and handed to Lead for a separate watch.
