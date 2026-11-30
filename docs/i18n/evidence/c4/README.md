# C4 Settings verification and handoff

Base: `da688f52089ee3fcfdab66fe4bac31235bf621e0` (`feat/i18n-core`). Branch: `feat/i18n-settings`.

Settings now translates live, including appearance/themes, game focus, process picker, overlay style, hotkeys, configuration/restart hints, licence details and every update status. Language remains in Appearance immediately after Theme. All prior English catalogue values are unchanged; 76 new ids preserve the original English literals, with corresponding baseline entries. No CSS, layout, runtime dependency or backend behavior changed.

## Verification

Environment: macOS 26.6 arm64, Node 26.5.0, installed Google Chrome through Playwright. `verification.txt` retains command output.

- `npm test`: 38 files, 381 tests passed. Thirteen new Settings tests cover retained update and picker messages changing language without another API call, control identity, and translated accessible labels. Parity, generated-type freshness, literal scan and allowlist checks pass.
- `npm run check`: 0 errors, 0 warnings. `npm run build`: passed.
- `npm run sim:test`: 2 files, 53 tests passed.
- `go test ./locale ./bridge ./model`: all three packages passed, including the English baseline and dead-id guards.
- `GOOS=windows GOARCH=amd64 go build ./ui`: passed on macOS (compile only).
- `git diff --check`: passed.
- `overflow-report.json` / `overflow-report.md`: 18 Settings surfaces × en/vi × default/minimum at 100/125/150%, plus paired loader states. **0 Vietnamese regressions**, 4286 English findings and 4286 Vietnamese findings; every Vietnamese finding is classified against English by element index. The negative proof detects 2 deliberately introduced regressions. Focused sidebar node survives switching in every combination. Existing clipping/unreachable findings remain listed, not fixes or exemptions. Matching includes scan target, element index and (for text-outside-clip) the clipping ancestor, so offscreen viewport clipping cannot mask clipping by a different inner container. Every Settings row is separately scrolled into view, then scanned for findings within that row. Text-block count differences produce an explicit lines-length-mismatch violation instead of skipping wrap comparison.
- `tight-rows.json`: all 20 C4 `tight:true` labels/controls plus the up-to-date status measured after scrolling into view in 24 viewport/sidebar/language combinations. The JSON records element and container scrollWidth/clientWidth, available content width, rendered text width and line count. Each Vietnamese result is paired with English; a wider overflow newly introduced in Vietnamese or any extra text line is a regression. All 21 measurements fit without width clipping or added lines versus English. Inline labels have zero element clientWidth by browser convention; the file also records their actual text range and containing block dimensions.
- Browser switch proof in `overflow-report.json`: choosing Tiếng Việt changes the heading immediately, `settings.get` on the mock returns `vi`, and `loadSettings()` retains Vietnamese. Mock persistence here means the same backend instance across a settings reload, not browser storage or an application restart.
- `shots/`: 69 FHD (1920×1080) Vietnamese simulator screenshots: all 18 Settings states × 3 scales, 3 extra lower-section captures × 3 scales, and 2 loader states × 3 scales. Raw viewport screenshots remain alongside the report. Minimum viewport filenames share 624×381 and retain the final scale's capture; the JSON retains each independent scale's results.

The states are Settings sidebar expanded/collapsed; update checking, up-to-date, available, applying, offline, rate-limited, other error and stale; picker populated, empty, error, incomplete-empty, partial-populated, no matches, loading and save failure. Update screenshots scroll to the version row so the actual status/control is visible. Lower captures show overlay style, configuration and licence content.

The first complete matrix detected 51 wrap regressions: `Phiên bản` wrapped where English `Version` stayed on one line at minimum size (17 expanded-sidebar states × 3 scales). Shortening it to `Bản` removed them. No layout change or scan exemption was used.

## Scope and selectors

Fully migrated scan inputs: Settings.svelte, OverlayStyle.svelte, ProcessPicker.svelte, lib/overlayStyle.ts. The library had no user-facing literals; size/opacity limit prose lives in OverlayStyle.svelte and now uses parametrized catalogue messages. The only new allowlist entry is `px` in OverlayStyle.svelte, reason `code`: the standard pixel unit is intentionally identical in both languages. Coordinate labels X/Y and numeric ranges are invariant identifiers/values.

Additional shared files explicitly authorized by Lead: Sidebar.svelte (test IDs only), HotkeyRecorder.svelte (test ID only), TextSetting.svelte (optional testid prop passed to input). No wording/CSS/behavior changes there. Selftest_process_picker_windows.go changes only four selector lines, preserving PR #55's diagnostics scope.

Added data-testid values:

- `nav-settings`, `nav-scripts`;
- `capture-${field}`, rendered as `capture-global_hotkey`, `capture-capture_hotkey`, `capture-overlay_hotkey`;
- `game-process-name`, `pick-process`, `filter-processes`;
- `check-updates`.

The three Windows selftest files use these locale-independent selectors. The update suite now derives expected visible labels and statuses with locale.T and the same version/tag parameters; en runs additionally retain independent exact English byte checks. The other two suites compare invariant hotkey values, helper process identities and state tokens, not translated text. Their assertion behavior is unchanged. This is source inspection and cross-build evidence; no Windows runtime run is claimed.

## Reproduce

From `frontend/`, run `npm ci`, `npm test`, `npm run check`, `npm run build`, `npm run sim:test`. Start the simulator:

```sh
SIM_TAGS=none SIM_PORT=5800 npm run sim
```

Then, with Playwright installed (the same convention as C3):

```sh
PLAYWRIGHT_DIR=<directory containing node_modules/playwright> \
PW_CHROME=<optional installed Chrome executable> \
node sim/e2e/i18n-layout.mjs --settings --sim http://127.0.0.1:5800 \
  --out ../docs/i18n/evidence/c4

PLAYWRIGHT_DIR=<directory containing node_modules/playwright> \
PW_CHROME=<optional installed Chrome executable> \
node sim/e2e/i18n-settings-tight.mjs --base http://127.0.0.1:5804/
```

Omit `--settings` to include the C3 surfaces and C4 together. Omit `--sim` to run geometry scans without shell screenshots. The picker save-failure fixture invokes the DOM row handler directly because Playwright's automatic scroll-into-view could not complete on the existing popup; layoutScan independently reports reachability and coverage against the English baseline.

## Remaining evidence

Chromium/macOS does not verify Windows Segoe UI glyph metrics, WebView2 behavior, native controls, or `-selftest-production -lang vi`. The Windows cross-build is not runtime evidence. CI is dispatched after the draft PR is pushed and handed to Lead without a watch, as requested; its final result must be checked before acceptance. The original candidate CI run 46354002257 was green; that is not CI evidence for this revision. No merge or release is authorized.

## Review revision after 0c2cdb7

Applied the requested wording: `Hotkey lấy tọa độ`; `Tự kích hoạt khi focus game`; `Tự kích hoạt khi game được focus.`; `Đã là bản mới nhất ({current})`; `Cho phép kéo overlay`; `Tệp .exe phải là cửa sổ đang được focus.`; the full position explanation ending `Kéo overlay sẽ cập nhật các giá trị này.`; `Danh sách chưa đầy đủ. Tải lại hoặc nhập tên.`; `Không tìm thấy cửa sổ nào.`; `Kiểm tra cập nhật thất bại`; `xanh lá`; `Theo hệ thống`. Kept the expressly approved `Bản` and rate-limit wording. The two process messages both describe incomplete enumeration: one occurs with zero rows, the other accompanies a nonempty partial list. Their ids and their distinct Vietnamese phrases are retained.

The previous candidate's one-position clipping scan and presence-only tight-row file did not prove that below-fold rows fit. Those claims are superseded by this revision's row-by-row scans and paired width/line measurements. Results below remain limited to Chromium/macOS and the chosen fixtures/viewports; baseline findings can still affect usability. No claim is made that every row has zero absolute clipping.

Reverted the unrelated Unicode re-encoding in i18n-allow.json. No C2 merge-order changes were made. `revision-paths.txt` enumerates the complete delta since 0c2cdb7.

Updated matrix totals: **4286 en findings, 4286 vi findings, 0 vi regressions**. These are finding occurrences across initial and per-row scroll targets, not unique broken controls. The retained negative proof detects 2 deliberately introduced regressions. All 69 FHD simulator screenshots were regenerated. The measured tight/status file has 21 entries × 24 viewport/sidebar/language combinations and zero Vietnamese regressions. All requested wording was applied; no new wording exception was needed.
