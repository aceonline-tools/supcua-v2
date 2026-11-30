# i18n overflow report (contract 7.3)

Generated 2026-11-30T10:22:15.071Z. Viewports: main RULES.current/cssViewport; editor editor.measured -> editorBounds/editorFrame and EDITOR_MIN_CSS. Main minimum 624x381 and editor minimum 720x240 repeat at DPR 1/1.25/1.5; they are not independent layout widths. Baseline = the same surface in en; a vi finding counts if new or its per-axis overflow grows by more than 1px.

en violations: 9785, vi violations: 9461, **vi regressions: 465**. Negative proof: an over-long vi string is detected as 2 new violation(s).

| scaling | window | main outer | main CSS | editor CSS | surfaces | en viol. | vi viol. | vi regressions | live switch keeps node |
|---|---|---|---|---|---|---|---|---|---|
| 100% | default | 1000x960 | 984x921 | 1074x444 | 46 | 870 | 816 | 12 | true |
| 100% | minimum | 640x420 | 624x381 | 720x240 | 46 | 2265 | 2211 | 143 | true |
| 125% | default | 1250x1020 | 984x777 | 1074x444 | 46 | 1006 | 952 | 12 | true |
| 125% | minimum | 800x525 | 624x381 | 720x240 | 46 | 2265 | 2211 | 143 | true |
| 150% | default | 1500x1008 | 984x633 | 1074x444 | 46 | 1114 | 1060 | 12 | true |
| 150% | minimum | 960x630 | 624x381 | 720x240 | 46 | 2265 | 2211 | 143 | true |

Surfaces: scripts, scripts-selected, scripts-group-collapsed, scripts-sidebar-collapsed, scripts-banners, scripts-error-long, scripts-empty, delete-dialog, update-dialog, update-dialog-failed, update-dialog-applying, licence, licence-copied, settings, settings-sidebar-collapsed, settings-update-checking, settings-update-up-to-date, settings-update-available, settings-update-applying, settings-update-offline, settings-update-rate_limited, settings-update-other, settings-update-stale, settings-picker-open, settings-picker-empty, settings-picker-error, settings-picker-incomplete, settings-picker-partial, settings-picker-no-matches, settings-picker-loading, settings-picker-save-error, editor-toggle, editor-separate, editor-counts-2-3digits, action-dialog-mouse_move, action-dialog-key_press, action-dialog-key_down, action-dialog-key_up, action-dialog-delay, action-dialog-loop, action-dialog-wait_for_image, action-dialog-if_image, raw-editor, conflict-dialog, discard-dialog, save-toast, plus loader (starting, failed) with window.__lang=vi.

Regression = a new layoutScan violation or same-key per-axis overflow growth >1px, or (compared with en on the same surface) a changed size of sidebar/page-head/status/toolbar/table-foot/notices/dialog, any text block with more lines, or a page/main that scrolls only in vi.

## Full findings

The complete findings, text boxes, clip boxes, and per-axis overflow measurements are retained in `overflow-report.json.gz`. This Markdown file retains the matrix summary.
