# T5a repaired evidence

This supersedes rejected candidate `a9c3ea4`. The six local suites pass; the full browser matrix deliberately exits **1**, reporting **513 raw new/worsened Vietnamese findings** rather than incorrectly claiming zero. User-visible results are the **10 known-limit cases (with expected picker behaviour separated)** in [visible-clipping.md](visible-clipping.md).

48 states × 2 languages × 3 scales × 2 window sizes = **576 surface scans**. English baseline occurrences: **10630**; Vietnamese: **10282**. All 23 editor action types appear; all 8 editable dialogs run, and 15 parameterless types are documented as no dialog by design.

| Scale | Window | Main CSS | Actual editor CSS | States/language | en findings | vi findings | Raw vi regressions |
|---|---|---|---|---|---|---|---|
| 100% | default | 984x921 | 1074x444 | 48 | 870 | 816 | 12 |
| 100% | minimum | 624x381 | 720x240 | 48 | 2527 | 2465 | 159 |
| 125% | default | 984x777 | 1074x444 | 48 | 1006 | 952 | 12 |
| 125% | minimum | 624x381 | 720x240 | 48 | 2527 | 2465 | 159 |
| 150% | default | 984x633 | 1074x444 | 48 | 1173 | 1119 | 12 |
| 150% | minimum | 624x381 | 720x240 | 48 | 2527 | 2465 | 159 |

Editor default uses the actual `editor.measured` reply (1074×444 CSS), converted with `editorBounds` and `editorFrame`; minimum uses `EDITOR_MIN_CSS` 720×240. Earlier editor runs at main-window dimensions are removed. Main minimum 624×381 and editor minimum 720×240 are each one CSS layout repeated at three device scale factors; editor default also repeats 1074×444 CSS. These are raster-scale checks, not independent width cells.

Magnitude-aware pairing flags a same-key finding if x/y overflow grows by more than 1px. Unit proofs cover the supplied save-reason and update-error cases, tolerance and vertical growth. The enrollment rule has component/API negative proofs and explicit per-file exclusions; a temporary-tree Go proof exercises the reference walker and extension filters. See [test coverage](test-coverage.md) and [invariants](invariants.json).

Every raw covered finding records its `elementFromPoint` coverer. [covered-controls.json](covered-controls.json) includes all 444 control-cell rechecks for 876 raw covered findings. [Picker dismissal proof](checks/covered-dismiss-proof.json) establishes that the open popup intentionally covers the Overlay switches, capture and reset controls, and closing it restores them. Retry has two real hit-target overlaps with transparent F1/F2 hotkey spans. Visible clipping, full texts, px cuts, tooltip availability, source locations and screenshots are all in the concise known-limits source.

The raw scan retains artifacts rather than suppressing findings. [visibility-audit.json](visibility-audit.json) separates 12380 raw-finding artifacts from 7406 fitting/near-edge checks and 534 visible observations. [visible-clipping.json](visible-clipping.json) preserves per-cell evidence. The ordinary Vietnamese image row fits 179.25/182px; the 12/123-count variant clips at 205.66/182px.

Verification: `npm ci`, `npm test` (**415**), `npm run check` (**0 errors/warnings**), `npm run i18n:check`, `npm run sim:test` (**55**), and final serial `go test ./...` pass. [Metadata](checks.json), [logs](checks/), [full changed paths](changed-paths.txt). One pre-existing capture-timer failure from earlier concurrent work remains documented; no out-of-scope fix was made. All 395 English values, English baseline, generated ids, and component markup/CSS remain unchanged.

Release decision (2026-11-30): visible clipping ships as Known limits, fixed later; [visible-clipping.md](visible-clipping.md) is the canonical source. T5b manual Windows/FHD/native evidence and final A/B timing are dropped. Native vi surfaces rest on Windows CI self-tests (`-lang vi`); no manual native run or Windows metrics are claimed. CI is not watched by this task. Product MockBackend formatting gaps remain unchanged and documented.
