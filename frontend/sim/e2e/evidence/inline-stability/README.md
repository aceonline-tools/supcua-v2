# Inline action editing: display -> edit stability

Headless Chromium via the FHD sim (`frontend/sim/e2e/inline-stability.mjs`; `before` = origin/main 953c1ca, `after` = this branch).
A real pointer click lands on the displayed value; the script then measures the input that opens vs the displayed value (x, y, width, height), every row's top, and focus.
`before.json` / `after.json` hold the raw rects and deltas; `--assert` fails above 1 px.

- `{before,after}-00-delay-display.png` — a wait row in display state
- `{before,after}-NN-<type>-edit.png` — each inline-editable type right after the click (delay, mouse_move, key_press, key_down, key_up, wait_for_image, loop)

Re-run: `PLAYWRIGHT_DIR=<dir with node_modules/playwright> node frontend/sim/e2e/inline-stability.mjs <sim URL> <out dir> after --assert`

## Display text, before -> after (en)

The hover title of every display row is the full host row text (as before). Row text before / visible text now:

| type | before | now |
|---|---|---|
| delay | Delay: 250ms | Wait 250 ms |
| mouse_move | Mouse Move → (640, 360) | Move X: 640 Y: 360 |
| key_press | Key Press: ctrl+a → b · 50ms apart | Press [keycaps] Key delay 50 ms (2+ keys) |
| key_down / key_up | Key Down: w | Key Down [keycap] |
| wait_for_image | Wait For Image (timeout: 5000ms) | Wait for image Timeout: 5000 ms ✓ Use found position |
| loop | Loop ×3 (0 actions) / Loop ×∞ (0 actions) | Loop 3 (0 actions) / Loop 0 ∞ (0 actions) |
| if_image | If Image (then: 0, else: 0) | If image ✓ Use found position (then: 0, else: 0) |
| mouse_move (found) | unchanged (no inline editor) | unchanged |
