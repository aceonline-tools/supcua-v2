# Editor layout evidence

Browser evidence: macOS arm64, Node 26.5.0, installed Google Chrome via Playwright. The simulator emulates FHD Windows at 100%, 125% and 150%; it is not native WebView2 proof.

`layout-results.json` records three equal card bottoms (within 1 CSS pixel), no document/root/form scrolling, one-row action tools, internal list overflow at 30 actions, identical fresh window sizes at 3 and 30 actions, and capture field heights of 24 CSS pixels in all states. Outer simulator sizes are 960×656, 1200×821 and 1440×985 respectively. At 100% the outer window fits a 1366×728 work area.

`editor-<scaling>-3.png` and `editor-<scaling>-30.png` show the editor with a few and many actions; the latter list is scrolled. `after-*`, `sequence-*` and `settings-*` show fixed capture geometry, including 32-key sequences. The long hotkey display is a renderer stress case; it does not change allowed hotkey rules.

`before-*` applies the base revision ac0e496's global CSS to the unchanged HotkeyInput markup, with values set through Raw JSON. `before-heights.json` records the baseline. This isolates the field styling from the separate screen regrouping. Settings capture uses real browser key events; the editor simulator does not implement host keyboard capture, so editor hotkeys are set through Raw JSON.

Reproduce from `frontend/`:

```sh
npm ci
SIM_TAGS=none SIM_PORT=5800 npm run sim
```

In a second terminal, from the repository root (PLAYWRIGHT_DIR contains node_modules/playwright):

```sh
PLAYWRIGHT_DIR=/path/to/playwright node frontend/sim/e2e/editor-layout.mjs http://127.0.0.1:5800 /tmp/editor-layout-evidence
```

Native Windows assertions run in existing CI: fixed editor style, main style unchanged, SC_MAXIMIZE and ShowWindow(SW_MAXIMIZE) leave bounds/state unchanged, equal card bottoms and single-row tools, first-frame/painted reveal, and the unchanged open-latency bounds. The bridge test `TestOldMaximizedAndSizeIgnoredWhileStagedUntilPainted` loads an actual persisted legacy maximized/size config and asserts measured size, normal placement and no show before painted. Native execution and new latency numbers are pending Windows CI at handoff.

Existing action mapping tests pass unchanged. CSS-source test adjustments remove the editor-column gutter requirement, require hidden overflow on form columns, and replace gutter-compensated widths with natural 300/340/260px tracks. Simulator tests now expect measured dimensions at the remembered position, and its E2E expects editor resize handles absent while main handles remain.

Product strings: “Script Properties” becomes “Script”; new headings “Add action” and “Wait & Loop”. All other existing English strings remain unchanged.
