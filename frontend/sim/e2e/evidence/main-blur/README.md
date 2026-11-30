# Main-window blur evidence

Base: 1ee3284a619efb1dcd6107ea1da876426aff1451 (main, v1.10.0 plus startup instrumentation).
Environment: macOS arm64, Go toolchain from go.mod, Node 26.5.0, npm lockfile install, installed Chrome via Playwright. The reusable check now always launches headless; no local window activation or input injection is permitted. Browser simulation is not WebView2.

Run from frontend:

```sh
SIM_TAGS=none SIM_PORT=5920 npm run sim
PLAYWRIGHT_DIR=/path/to/playwright-install node sim/e2e/main-blur.mjs http://127.0.0.1:5920 sim/e2e/evidence/main-blur
```

`{en,vi}-{100,125,150}-open.png` shows the main content blurred behind the clear editor. `*-main-blurred.png` captures just main content while disabled; `*-closed.png` shows it restored. All six combinations passed. `results.json` records identical before/during/after boxes for the shell, sidebar, main content, toolbar and main buttons, and identical scrollbar extents. Computed filter during open is `blur(3px) brightness(0.72)`, then `none`. The editor filter stays `none`. Each combination also checks independent early main.syncEnabled resynchronization while disabled. Reduced motion is enabled; there is no transition.

## Lifecycle proof

- `bridge/main_blur_lifecycle_test.go`: actual controller open + save, discard, renderer error recovery, forced app shutdown, watchdog close, synchronous create rollback, and main renderer reset followed by editor recovery. Duplicate close/session-close aliases were removed; they had exercised the discard branch.
- `frontend/src/lib/mainBlur.test.ts`: actual AppStore + App mount through shared MockHub: save, discard and renderer failure clear the blur class; disabled state restores for a newly attached main store even when boot, state, script-list or settings initialization fails; hotkey-gate changes and editor-ready never control main blur. Shutdown/reset aliases were removed because MockHub did not exercise distinct shutdown/reset behavior.
- `ui/webview/main_modality_test.go`: no synchronous delivery on the open path; queued callback reads current native enablement after intervening recovery; the dedicated main-only sync republishes disabled state for first attach and reload, then enabled state after close, without invoking app.ready; editor sync is rejected.
- `readiness-negative-proof.txt`: restoring the erroneous app.ready-in-finally behavior makes all four failed-initialization cases fail; production source restored.
- `negative-proof.txt`: deliberately skipping the clear made eight tests fail (exit 1). Production source restored; full suite subsequently passed.

A main-renderer reset intentionally leaves a separate live editor untouched. It must retain blur, then resync immediately after the main.enabled subscription, rather than incorrectly clearing while native main remains disabled. There is no distinct `session.closed` event in this architecture: closing the session goes through the editor controller's normal teardown. The tests call that route.

## Single source and latency

`ui/webview/window_windows.go` calls the asynchronous publisher immediately after its existing `EnableWindow`. That native enabled bit is the sole source. Close teardown and startup rollback already re-enable main before destroy. The hotkey gate can remain raised during recovery, so `state.editor_open` is deliberately not used. A separate main-only `main.syncEnabled` RPC requests this publication immediately after subscribing, before boot/state/scripts/settings loads. It is fire-and-forget and never gates boot, calls recovery.Ready or marks boot healthy. `app.ready` remains success-only inside the original init try block. Four failed-load cases assert no app.ready; a pending-reply case proves boot and readiness proceed without waiting for modality; a rejected-sync case proves sync failure does not stop healthy initialization. Main-only `main.enabled` events update AppStore; only App.svelte owns the blur wrapper. Tray and game overlay do not load this component.

The added open-path work is one nonblocking queue post. The Win32 read, encoding, event dispatch, Svelte update and paint run afterward. There is no RPC, await, sleep, COM call or frontend measurement added before editor show. `ui/open_latency_selftest_windows.go` and editor layout/sizing are unchanged. Actual Windows latency remains for existing CI to measure.

## Local verification

- `go test ./...`: pass.
- `npm ci`: pass, zero vulnerabilities reported.
- `npm test`: 41 files, 426 tests passed.
- `npm run check`: zero errors/warnings.
- `npm run i18n:check`: pass.
- `npm run sim:test`: 55 tests passed.
- Windows amd64 cross-compile of ui, ui/webview and bridge test binaries: pass (`GOOS=windows GOARCH=amd64 go test ... -run '^$' -exec=true`); execution intentionally skipped on macOS.
- Browser e2e: six combinations passed; no page errors, no box or scrollbar changes.

Windows runtime assertions were added to the existing CI realEditorSuite: main root/content existence, DOM class, computed filter and native enabled bit during editor open, after normal save close, after a dirty DiscardDialog close, after clean close without edits, after watchdog recovery, and after a real main Reload followed by its app.ready while editor remains open. A channel observes the actual reload-ready call; no retry loop is added. The existing native shutdown-with-editor-open case now also asserts blur before shutdown. These are compiled locally but have not run on macOS. CI is watched by Lead. Shutdown limitation: after the ordered shutdown destroys the main WebView, no DOM remains to assert an off state; native post-shutdown DOM clearing is not claimed. The controller unit test verifies re-enablement during forced shutdown, and the existing native AfterRun checks destruction/recovery.
