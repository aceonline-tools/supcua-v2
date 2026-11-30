# T5a Chromium/macOS overflow matrix

Base `a2bf8aa15b55a7ab35e6f1f16956000bc6a407cf`. 158.0.8127.37; macOS 26.6, Node v26.5.0, go version go1.26.5 darwin/arm64.

47 surfaces/states × 2 languages × 3 DPI scales × 2 window sizes = **564 surface scans**. Each scan also checks reachability and rescans below-fold targets. All 23 action types appear in each editor mode, with 8 editable action dialogs; 15 parameterless types are recorded as no dialog by design.

**Zero Vietnamese-only regressions**. English findings: 8308; Vietnamese findings: 7921. These are occurrence counts across scan positions, not unique problems. All baseline findings are preserved in the [JSON report](overflow-report.json); [every Vietnamese finding](overflow-report.md) is listed. The deliberately overlong Vietnamese mutation produced 2 new findings.

| Scale | Window | Outer | Client viewport | States per language | en findings | vi findings | vi-only |
|---|---|---|---|---|---|---|---|
| 100% | default | 1000x960 | 984x921 | 47 | 547 | 466 | 0 |
| 100% | minimum | 640x420 | 624x381 | 47 | 2037 | 1987 | 0 |
| 125% | default | 1250x1020 | 984x777 | 47 | 683 | 602 | 0 |
| 125% | minimum | 800x525 | 624x381 | 47 | 2037 | 1987 | 0 |
| 150% | default | 1500x1008 | 984x633 | 47 | 967 | 892 | 0 |
| 150% | minimum | 960x630 | 624x381 | 47 | 2037 | 1987 | 0 |

Main/Settings states include scripts and selections, expanded/collapsed sidebar, every Settings row, all update-check phases, process picker states, license and copy state, delete/update dialogs, and starting/failed loaders. Editor states include Toggle/Separate, all action rows including long below-fold rows, every editable action dialog, RawEditorDialog, ConflictDialog, DiscardDialog and save toast. Exact state ids, parameterless-type decisions and keyboard row measurements appear in the JSON.

The unlock row now measures **90.84px** and ends at **x958.25** within the 984px viewport, versus the former 118.67px / x986.08. Both keyboard actions use the shortened glossary wording in all row/button/type contexts. All 395 English values and all component markup/CSS files are unchanged; see [invariants](invariants.json).

Scanner repairs report every clipping ancestor, ignore inert/hidden background text and align scroll positions between languages. Per-target rescans retain the target’s own findings, in addition to the initial document scan. English baselines were regenerated with the same scanner. Unit tests cover nested clipping and inert backgrounds.

All six requested local suites passed; frontend: **413 tests**, simulator: **55 tests**, Svelte: **zero errors/warnings**. The final Go run passed serially after browser work. One earlier timing-test failure remains documented as a residual flake. [Check metadata](checks.json), [logs](checks/), [test coverage and reproduction](test-coverage.md).

Representative Vietnamese screenshots are in [screenshots/](screenshots/). They include the tight Separate mode, Key Down dialog, minimum-window save notice, collapsed Settings and update row.

Limits: this is Chromium/macOS evidence at contract client viewports, including a standalone editor preview. It does not establish native measured editor bounds, Windows WebView2/Segoe UI metrics, native tray/dialog/title behavior, full Windows live switching or persisted restart. Product mock description gaps remain; this harness uses the unchanged catalog English already matched to Go by C5. Baseline English layout problems at narrow sizes remain visible in both the results and screenshots.
