# C2 native Vietnamese candidate evidence

Base: `da688f52089ee3fcfdab66fe4bac31235bf621e0` (`feat/i18n-core`).
Implementation branch: `feat/i18n-native`. Candidate identity is the commit containing this file.

## Locally verified (macOS arm64, Go 1.26.5, cross-target Windows amd64)

- `go test -json -count=1 ./...`: 644 passing test cases (including subtests), one skipped Windows-only rename test; no failures. Raw local output: `/tmp/c2-go-tests.json`.
- `GOOS=windows GOARCH=amd64 go build ./...`: pass.
- `GOOS=windows GOARCH=amd64 go vet ./...`: pass.
- Windows test binaries for `./ui` and `./ui/webview`: compile successfully; not executed on macOS.
- `npm test -- --run`: 37 files, 368 tests pass. Local output: `/tmp/c2-frontend-tests.log`.
- `npm run check`: zero errors/warnings. `npm run build`: pass. Vite's existing warnings for the three classic startup scripts remain (they are copied as public assets).
- English catalogue baseline unchanged. Native AST guard allows six reviewed OS identifier/brand/shell-verb literals plus the diagnostic hostprobe title, requires every allowance to be used, and rejects literal text in SetText/SetToolTip/MessageBox/UTF16 conversion calls.

## Focused unit evidence

- `TestStartupLanguageEarlyCallSites`: temporary vi/en/missing/corrupt configs, Vietnamese detector, selftest English policy and explicit overrides.
- `TestTrayLanguageRetainsActions`: fake retained action recorder, both languages and return switch; checked state and callbacks survive.
- `TestTrayTooltipUTF16`: 60-character and overlong Vietnamese/astral script names; <=127 UTF-16 units, preserved status and no split surrogate pair.
- `TestSettingsLanguageUpdatePersistsEmitsAndSetsCurrent`: hook follows persistence/locale assignment and is not repeated for a no-op.
- `TestSettingsLanguageHookNotCalledWhenSaveFails`: no native update or locale mutation after failed persistence.
- Windows `TestCloseOurLoadBoxesUsesShownVietnameseTitle`: exact vi title retained after switching to en; closes only windows of this process.
- Windows `TestNativeTextAndBootstrapVietnamese`: translated runtime text and synchronous `__lang`/boot catalogue injection.

## Windows evidence wired, pending execution

`app-selftest` retains the English plain/garble runs and adds plain `-selftest-production -lang vi`. The native suite runs last, uses Settings' actual language select, and records:

- all seven retained tray labels and unchanged checked state;
- native menu screenshot and real menu Toggle Active, Auto Active, Show Window, Toggle Overlay, Drag and Process callbacks;
- persisted `config.json` plus `Early` reopening it as vi (a reader/reopen proof, not a whole-app restart);
- WebView2 `document.fonts.check('12px "Segoe UI"', 'ệ ữ ặ Ữ Ộ')`;
- real missing-runtime/startup-failure boxes in vi, without opening the installer link;
- second copied executable against an owned mutex, with the real Already Running title/body in both vi and en;
- real vi load-timeout dialog auto-dismissed after `locale.Current` changes to en;
- an existing editor title switches vi → en → vi while the same window remains open.

Artifacts: `app-selftest-results/plain-prod-vi.{json,log}`, native screenshot names under `editor-window-shots/plain-vi/` (and English production directories). Existing `loader-shots/` frame capture now starts the ordinary garbled app with an explicit vi config; inspect its frames alongside the bootstrap unit test. Screenshots/logs become available from the CI run listed in the PR/handoff. No Windows pass or screenshot quality claim is made here before that run finishes.

## Locale-agnostic suite boundaries and remaining limits

Production fixture DOM rendering, pixel paint, registered hotkeys, SendInput global/script toggles, overlay visual/status tests, RCtrl latency and editor staging/gate use structural selectors, user script names or native handles. Editor open-latency resolves its Edit toolbar text through the locale catalogue. The process-picker navigation now resolves translated main navigation labels; its Settings/picker fields are still English on this base, matching C4's pending scope. It is not yet fully locale-agnostic against C4's later translations. Headless `-selftest` Settings hotkey/update checks retain English aria-label selectors and run in forced English; no claim is made for those suites under `-lang vi`.

Pending manual/Windows review: actual no-tofu/no-clipping tray/menu rendering, box rendering at 125/150%, first-frame absence of English during delayed/error loaders, whole-app restart persistence, the real Exit callback after a switch, and the collected editor title screenshots. Unit invariants and screenshot generation do not substitute for these checks. Overlay RUN/IDLE/DISABLED, hotkey behavior and editor layout are untouched.

`-lang` is session-only in a normal launch, including with read-only config; selftests persist it only in their disposable fixture directory. Detection alone never persists a language. There is no new open-path RPC.

## Repair after run 46353886438 (dca61d5)

Observed failures in `app-selftest-results/plain-prod.log`: lines 365, 368, 371, 372 (tray callback state assertions), 377 and 379 (second-instance exit timeouts). The garbled build repeats the same six failures. Translated title/body checks passed before both instance timeouts (plain lines 376 and 378), and the Vietnamese timeout box still auto-dismissed (381). Thus the child reached MessageBox after Early; this was not an Early-reader startup hang.

The tray harness treated Home/Down/Enter plus popup disappearance as successful selection without observing an action event. It also tested manual global activation while the preceding process-picker's auto-active watcher was enabled. That setup permits the watcher to undo a manual global toggle. The old logs have no event counters and cannot establish which action received the keyboard input; they do not establish a product handler regression. Product inspection confirms ApplyLanguage only calls SetText on retained actions and that SetText does not replace Triggered handlers.

The repair clicks the text-verified native menu item's GetMenuItemRect screen rectangle, observes exactly one Triggered event on that retained action, and still requires the original state change. It first tests/disables Auto Active through its real menu action, then tests manual global activation without interference. Restore operations now have their own assertions and diagnostic details contain item text, coordinates, click error and event counts. This strengthened harness must pass on Windows before the callback failures can be considered resolved; macOS compilation alone cannot establish it.

The second-instance harness posted a synthetic WM_COMMAND/IDOK without a button HWND or input-result check. The visible modal remained open until the test killed its process. The repair verifies the dialog PID, locates the real IDOK button, checks foreground activation, clicks its screen rectangle with SendInput, then requires the original process exit assertion. This avoids relying on an unverified posted command. The precise Windows reason that command was ignored was not captured by the old harness.

The loader screenshot producer was skipped after the failed production step, while upload ran under always() and required its nonexistent directory. The workflow now uses PR #55's producer-id/outcome conditional: upload is skipped only when its producer was skipped; missing files remain an error if the producer ran.


## Review repair after 929c54d

Production -lang no longer writes config or fails on a read-only config: configureStartupLanguage uses locale.Set for the normal session, and writes only selftest fixture config. Tests cover writable/read-only production config and English/vi selftest policy. Invalid -lang is logged and ignored rather than calling log.Fatal.

Tooltip fitting reserves one UTF-16 unit for … when truncating, clamps even an overlong prefix, and keeps surrogate pairs intact; unit cases cover exact fit, truncation, emoji and long prefixes. Revised Vietnamese tray/dialog wording preserves all English entries. The existing native-menu screenshot producer captures the new text; actual fit/no-tofu review of the new screenshots remains pending Windows CI.

Native tray selection searches all native items for the expected translated text. Each click still requires one Triggered event and its original state effect. The Process action check now begins on Scripts and verifies Settings' active navigation state after dispatch. CreateMutex's returned handle is deferred for closure even on ERROR_ALREADY_EXISTS. CI relies on process exit and the aggregate pass result rather than a stale minimum native-step count.

The optional AST guard extension covers root Go files, SetTitle, concatenated literals, fmt.Sprintf expressions and keyed Title fields, with a negative coverage test. Picker selectors and their imports remain unchanged pending the requested C4 rebase.

## Follow-up after run 46355307220 (929c54d)

The native callbacks now dispatch successfully. Remaining evidence failures:

- `plain-prod.log:377` (also garble:377) shows the Drag restore compared the visible ON label against an OFF fallback, not an empty native item. The preceding callback and restore each incurred approximately the five-second onUI timeout. The harness requested the dynamic action text through the host UI queue after TrackPopupMenuEx entered its modal loop, which does not drain that queue. The repair snapshots counters and the dynamic text on the UI thread **before opening** the menu, then selects the native item by that verified text. Text-based lookup alone in 56fb7d8 did not remove the modal-queue dependency; this follow-up does.
- `plain-prod.log:383/386` and `garble-prod.log:383/386` report no direct child button with id 1, followed by child-process timeouts. Source main.go uses MB_OK; the installer's Yes/No wording is a different dialog. The harness now enumerates actual visible Button descendants, identifies the default using DM_GETDEFID/BS_DEFPUSHBUTTON (or the sole visible button), logs every real control ID/text/style, then clicks its actual screen rectangle. Thus it handles control hierarchy/ID differences rather than guessing another command number. Exact IDs and successful en/vi child exit remain to be confirmed by the new Windows run.
- Runtime-missing failed once at plain:380 and passed at garble:380. The prior check waited for the caption HWND, then sampled body text once before ensuring visibility; its failed-run screenshot captured underlying Settings. No locale writes occur between the previous native suite steps and this check. This is a dialog-readiness sampling race, not evidence of locale switching. The repair waits for visible dialog **and** exact translated body together, records before/after locale plus body-match state, and requires foreground activation for screenshots.

Windows execution is pending for this follow-up. No previous failed assertion has been removed.
