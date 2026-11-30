# Tray click investigation

Base: `1ee3284a619efb1dcd6107ea1da876426aff1451`.

The failures in Windows runs 46399360655 and 46400833860 establish that a
popup closed without the retained action's Triggered event. They do not record
whether the popup still owned the pointer when button-down was delivered.

The pinned Walk NotifyIcon implementation calls SetForegroundWindow, then
TrackPopupMenuEx with TPM_NOANIMATION | TPM_RETURNCMD, then raises the returned
action synchronously. It does not use WM_COMMAND for selection and does not post
WM_NULL afterwards. ApplyLanguage changes the retained action texts; it does not
replace the menu or action IDs. Overlay visibility uses SW_SHOWNOACTIVATE.
The Lead classifies the failures as a test-only readiness artifact based on this
code inspection and the baseline versus readiness stress results below.

The test now moves to the measured item center and waits for native
MF_HILITE on that exact item, before one SendInput button
down/up pair. It still requires the handler count to increase by exactly one and
the popup to close. It never retries a click. Readiness failures report the
native state, foreground window, and point owner instead of being counted as
successful selections.

For opt-in Windows evidence, dispatch CI on the branch with tray_stress=true.
SUPCUA_TRAY_STRESS=1 repeats up to 50 single-click overlay selections per language
(en and vi), stopping at the first failure in each language. The production
suite runs for plain and garble builds; results are in app-selftest-results.
Stress requires both workflow_dispatch and the explicit tray_stress input. Normal
CI sets SUPCUA_TRAY_STRESS=0 and executes zero stress cycles. Unsuccessful
readiness checks remain failures.

The first readiness experiment (02dd5ca, run 46403536613) used an invalid
WindowFromPoint equality requirement: every menu highlighted the intended item,
but WindowFromPoint returned another HWND. No stress clicks were sent in that
revision (0/50 for both languages/builds). The revised check uses MF_HILITE on
the exact measured item, which establishes that the menu processed the hover.

## Accepted classification and evidence

Under the Lead's HOLD disposition, proceed with the test-only classification:
the helper must establish native item tracking before injecting a click. The
readiness wait preserves exactly-once dispatch and closure, without click retries.
No product tray changes are required by this decision.

| Windows run | Plain en | Plain vi | Garble en | Garble vi |
| --- | --- | --- | --- | --- |
| Baseline 46403332483 | 50/50 | 27/50 | 34/50 | 44/50 |
| Readiness 46405685659 | 50/50 | 50/50 | 50/50 | 50/50 |

The separate Vietnamese-start plain suite in the readiness run adds another
50/50 per language, totaling 300/300 single-click dispatches. Application
self-tests passed. The rejected WindowFromPoint experiment above is not a pass.

Normal-CI stress overhead is zero cycles. For the comparable non-stress tray
assertion segment (editor-close result through Overlay Drag restored), artifact
at_ms timestamps show plain 1696→1463 ms (-233 ms), garble 1651→1464 ms (-187 ms).
These are segment measurements from the stress runs, not a controlled full-job
wall-time benchmark. The readiness wait replaces fixed click sleeps and adds no
minute-scale work to normal successful CI.

Residual: the physical tray right-click → menu path is not natively stress-tested;
the helper posts WM_CONTEXTMENU before selecting via real SendInput. Baseline
artifacts did not record the item's pre-click highlight state. The classification
is the Lead's decision from the code and comparative stress evidence, rather
than a traced Windows cancellation cause.
