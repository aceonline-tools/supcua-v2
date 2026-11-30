# C5 editor evidence

Implementation: `3a035f4`, simulator reply fix `ee16f50`, on `feat/i18n-core`, after merge `be8211a` of main `fb8282e` (PR #55). Original i18n base: `6616eac`.

## Scope and merge

The merge had three additive conflicts. `HotkeyInput.svelte` keeps translated text and the new hotkey tooltip. `editorWindow.test.ts` keeps `errorMessage` and removes obsolete scrollbar imports (main removed those exports). `main.go` retains both language initialization and the process-picker helper exit. No behavior choice or Go diagnostic translation was needed.

C5 enrolls EditorApp, EditorScreen, ActionDialog, ConflictDialog, DiscardDialog, RawEditorDialog, GroupCombobox, KeySequenceInput, editor.svelte.ts, editorWindow.ts and keySequence.ts. HotkeyInput, HotkeyRecorder, DeleteDialog, ProcessPicker and format.ts were already enrolled. DeleteDialog belongs to the main script list; ProcessPicker belongs to Settings, and neither is mounted in the editor window. Existing main/Settings tests remain green.

Authorized scope additions: the store's temporary EDITOR_TEXT adapter is replaced by an ErrorRef pass-through, so retained editor errors translate at render time. icon-rendered.test.ts and saveError.test.ts now establish dialog/save state through the real guard instead of assigning English strings. The simulator rejection serializer preserves ApiError.body; it previously dropped field/conflicts and produced an empty conflict dialog. This simulator-only fix changes no production bridge behavior.

135 new keys: [complete English/Vietnamese table](c5-new-keys.md), also available as c5-new-keys.json. All 237 pre-existing catalogue English values and all 229 pre-existing en-baseline entries are unchanged. Intentional untranslated content is Script/ms/X/Y, key names, JSON wire data, user-provided names/groups, and the simulator's own English window chrome. Production native editor-title translation was implemented by C2; simulator chrome does not verify it.

## Environment and results

macOS 26.6 arm64, Go 1.26.5, Node 26.5.0, system Google Chrome driven by Playwright. The browser simulator is Chromium evidence, not Windows WebView2/Segoe UI evidence.

- `go test ./...`: pass, including catalogue/native literal checks and English baseline.
- `cd frontend && npm ci`: pass.
- `npm test`: 40 files, 400 tests pass. Editor.i18n.test.ts proves settings.changed preserves draft object/text, dirty state, focused element and selection; retained raw/save/close errors re-render; every catalogued action/sequence validation branch translates; removing editor.saveTitle.vi is rejected by the real catalogue validator.
- `npm run check`: zero errors/warnings.
- `npm run i18n:check`: pass.
- `npm run sim:test`: 55 tests pass.
- `editor-layout.mjs`: en and vi pass at 1920×1080, 100/125/150%; clamp cases 1366×400, 1366×728, 1280×728 at 125%, and 1024×720 at 100%. Equal card bottoms; content slack Script 11px / builder 9px in both languages; Toggle/Separate content height stable; capture/sequence fields remain 24px; every clamped form control reachable; no button truncation or window/layout jumps.
- `save-notice.mjs`: all 16 cases pass in each language (Toggle/Separate × FHD/clamped × short/long reasons × 100/150%). Toast avoids all controls/header text, matches close-dialog reason, and moves neither cards/footer nor Close.
- `editor-coverage.mjs`: both languages exercise navigation-key capture/save/reopen, actual settings.changed delivery while main is disabled with draft/focus/selection retained, every action label and every editable action dialog, invalid key/JSON, a real cross-mode conflict with the matched Start field, and actual failed-save toast/close dialog.
- `error-reply.mjs`: focused en/vi simulator regression for full ApiError field/conflicts round-trip and plain-error fallback.

The initial concurrent browser save run crashed a browser target; its isolated rerun passed. The first real-conflict attempt exposed the serializer omission above; it was fixed and re-run. These were not accepted as passes.

## Reproduction

Start `SIM_TAGS=none SIM_PORT=5800 npm run sim` in frontend. Set PLAYWRIGHT_DIR to an installation containing node_modules/playwright and, for save-notice, PW_CHROME to the system Chrome executable. From the repository root:

```sh
node frontend/sim/e2e/editor-layout.mjs http://127.0.0.1:5800 /tmp/c5-layout-en en
node frontend/sim/e2e/editor-layout.mjs http://127.0.0.1:5800 /tmp/c5-layout-vi vi
node frontend/sim/e2e/save-notice.mjs http://127.0.0.1:5800 /tmp/c5-save-en en
node frontend/sim/e2e/save-notice.mjs http://127.0.0.1:5800 /tmp/c5-save-vi vi
node frontend/sim/e2e/editor-coverage.mjs http://127.0.0.1:5800 /tmp/c5-coverage
node frontend/sim/e2e/error-reply.mjs http://127.0.0.1:5800 /tmp/c5-coverage
```

Committed screenshots and JSON results: `frontend/sim/e2e/evidence/i18n/editor/{layout-vi,save-vi,coverage}/`. Local command logs and the English layout/save result JSON are copied to that directory's `checks/`. `changed-paths.txt` lists every path changed from 6616eac, including inherited PR #55 layout artifacts; `c5-paths.txt` lists changes after the merge.

## Remaining T5 evidence

Windows CI/native selftests are not run or watched here. Windows WebView2/Segoe UI Vietnamese glyphs, native title/tray/dialogs, real monitor DPI 100/125/150%, persistence across application restart, and the full Windows live-language path remain T5. The event-path browser test does not establish OS-native delivery. RCtrl preview-on-down/action-on-release and overlay fixes are untouched by C5; existing tests pass, Windows-specific proof stays with CI/T5.
