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
These facts alone do not identify the cause of the intermittent cancellation.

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
Normal CI leaves this mode disabled. Counts alone cannot establish the cause of
an earlier failure; compare the baseline diagnostic revision with the readiness
revision and retain unsuccessful readiness checks as failures.

The first readiness experiment (02dd5ca, run 46403536613) used an invalid
WindowFromPoint equality requirement: every menu highlighted the intended item,
but WindowFromPoint returned another HWND. No stress clicks were sent in that
revision (0/50 for both languages/builds). The revised check uses MF_HILITE on
the exact measured item, which establishes that the menu processed the hover.
