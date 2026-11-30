# Editor layout evidence

Browser evidence: macOS arm64, Node 26.5.0, installed Google Chrome via Playwright. FHD Windows is simulated at 100%, 125% and 150%. Native WebView2 behavior is verified separately by Windows CI.

The final layout uses Script / Add action / Actions. Mouse sits beside Keyboard, Wait & Loop and Lock inside Add action; DOM/focus order is unchanged. Start and Stop captures share one row. Toggling mode does not resize or refit the window.

`layout-results.json` records fresh window sizes with 3 and 30 actions, aligned card bottoms within 1 CSS px, content-vs-card gaps, unscrolled document/root/form columns at natural size, one-row tools, internal action-list overflow at 30 actions, and 24 CSS px capture heights. Content height below includes the card's top inset; leftover is measured conservatively to the outer bottom, including the 1 px border.

| Scaling | Mode | Script card / content / gap | Add action card / content / gap | Outer physical size |
| --- | --- | --- | --- | --- |
| 100% | Toggle and Separate | 344 / 335 / 9 CSS px | 344 / 335 / 9 CSS px | 1180 x 481 |
| 125% | Toggle and Separate | 344 / 335 / 9 CSS px | 344 / 335 / 9 CSS px | 1475 x 602 |
| 150% | Toggle and Separate | 344 / 335 / 9 CSS px | 344 / 335 / 9 CSS px | 1770 x 722 |

The 100% window fits a 1366 x 728 work area. There is no 480 CSS px height floor. Both modes have identical content height and unchanged viewport size.

`editor-<scaling>-3.png`, `editor-<scaling>-30.png`, and `editor-<scaling>-separate.png` show both layouts. The 30-action list is scrolled. `editor-clamped-125.png` exercises a 1366 x 400 physical work area: the 1365 x 400 editor uses form-only overflow, and every form control is scrolled into view and checked against its scrollport. The document/root still do not scroll. Stable gutters are present during measurement too.

`after-*`, `sequence-*` and `settings-*` show fixed capture geometry, including 32-key sequences. The long hotkey display is a renderer stress case, not a new valid hotkey rule. Settings capture uses real browser key events; the editor simulator lacks host keyboard capture, so editor hotkeys are set through Raw JSON. In paired captures the existing clear icon retains its accessible name.

`before-*` applies base revision ac0e496 global CSS to unchanged HotkeyInput markup, with values set through Raw JSON. `before-heights.json` records the baseline. This isolates field styling from the screen regrouping.

Reproduce from `frontend/`:

```sh
npm ci
SIM_TAGS=none SIM_PORT=6140 npm run sim
```

From the repository root in another terminal (PLAYWRIGHT_DIR contains node_modules/playwright):

```sh
PLAYWRIGHT_DIR=/path/to/playwright node frontend/sim/e2e/editor-layout.mjs http://127.0.0.1:6140 /tmp/editor-layout-evidence
PLAYWRIGHT_DIR=/path/to/playwright node frontend/sim/e2e/check.mjs http://127.0.0.1:6140 /tmp/editor-layout-lifecycle
```

Local checks: 331 frontend tests, 55 simulator tests, 48 lifecycle assertions including an actual border drag, Svelte check/build, Go bridge tests, Windows cross-build and Windows-targeted vet. Existing action mappings pass unchanged. CSS tests now require internal form scrolling only when content overflows; simulator/native position tests retain the original saved-size and 120 x 60 overlap validity rule while ignoring remembered dimensions for sizing.

Native Windows selftests assert fixed editor/main styles, SC_MAXIMIZE and ShowWindow(SW_MAXIMIZE), foreground-gated SendInput Win+Up/Left/Right and title-bar double-click, content gaps <=12 px in natural measure mode, first-frame/painted reveal, and unchanged latency bounds. The legacy-config bridge test loads an actual persisted maximized/size config. The picker fixture now uses a renamed selftest executable creating a plain Win32 window, avoiding variable cold PowerShell/WinForms startup. It retains stdout/stderr, exit status, window_creation_ms and the 20-second deadline. New native gesture results and helper timings await the latest CI run at handoff.

Product strings remain: "Script Properties" becomes "Script"; new headings "Add action" and "Wait & Loop". No additional English string changes in the review repairs.
