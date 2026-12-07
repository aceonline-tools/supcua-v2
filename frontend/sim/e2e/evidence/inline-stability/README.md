# Inline action editing: display -> edit stability

Headless Chromium via the FHD sim (`frontend/sim/e2e/inline-stability.mjs`; `before` = origin/main 953c1ca, `after` = this branch).
A real pointer click lands on the displayed value; the script then measures the input that opens vs the displayed value (x, y, width, height), every row's top, and focus.
`before.json` / `after.json` hold the raw rects and deltas; `--assert` fails above 1 px.

- `{before,after}-00-delay-display.png` — a wait row in display state
- `{before,after}-NN-<type>-edit.png` — each inline-editable type right after the click (delay, mouse_move, key_press, key_down, key_up, wait_for_image, loop)

Re-run: `PLAYWRIGHT_DIR=<dir with node_modules/playwright> node frontend/sim/e2e/inline-stability.mjs <sim URL> <out dir> after --assert`
