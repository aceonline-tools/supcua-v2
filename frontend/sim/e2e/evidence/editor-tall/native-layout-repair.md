# Native layout / review repair

Rejected candidate: `76de63adab504f8a2ecad6640d449d110ced4c73`.
Windows CI run `46402996766` reported the same two failures in plain and garble.
The headless simulator reproduced both exact numbers in English and Vietnamese.

| Probe | Before | After (headless sim, en and vi) |
| --- | --- | --- |
| Old selector's bottoms | 232, 534 (nested Script versus Actions) | selector replaced |
| Actual left content / Actions bottoms, natural FHD | 534, 534 | 534, 534 |
| Toolbar tops, natural FHD | 501, 501, 501, 501 | 501, 501, 501, 501 |
| Mouse / Keyboard-Wait-Lock sub-column bottom gaps | 55, 9 | **9, 9** |
| Script / Add / Actions actual content slack | old native reader returned an empty array | **9, 9, 9**, exactly three cards required |
| Natural client / outer dimensions | 896×574 / 912×613 | unchanged |

The alignment failure was a stale selector: `.firstElementChild` of the left
column selected Script, whose bottom is 232. The right card really ends at
534 and already aligned with the full left content. The Mouse sub-column's
55px band was a real layout defect: `align-self:start` left a shorter sub-column.
It now stretches and distributes extra height between five fixed-height button rows,
keeping its final hint level with the last Lock controls. Text and capture
field sizes are unchanged; all supported window sizes and visible row counts
remain unchanged.

The native checks now compare the left content bottom when unclamped, or its
scrollport bottom when height-clamped, with Actions within 1px. They also check
the left scrollport edge, require exactly four positive-width toolbar buttons
on one row within Actions, require exactly three cards with 9–12px actual leaf
content slack, and require two Add sub-columns with 9–12px content slack.
No tolerance was loosened. Empty/missing results fail instead of passing a
maximum-of-empty-array check.

Audit of `ui/*selftest*windows.go` and `ui/webview/*selftest*windows.go` found
old `.editor-col` reads in E1c's metrics, intrinsic and reachability helpers.
They now use the three cards / two actual scrollports. Open-latency uses the
same strict layout/slack proof; its timing and staging rules are unchanged.
Separate-hotkey uses stable test IDs for Raw JSON and Start/Stop captures and
needs no selector change. No other main-blur/reload or editor self-test in this
base references the removed editor classes or old three-column topology.

`editor-layout.mjs` extracts and executes the **same native JS constants**
(layout, slack, metrics, intrinsic measurement and four-edge reachability) in
headless Chrome, in every supported screen/scale/language cell. This complements
rather than replaces WebView2 CI. Updated screenshots and the raw native probe
results are in the existing `layout-results-en.json` / `layout-results-vi.json`.
`native-layout-repair.json` preserves the before/after reproduction.

Review follow-ups also completed:

- The negative measurement-overflow check targets `.editor-left`, including
  overflow-y and additional declarations, rather than the removed `.editor-col`.
- Script fields use `.enabled-field`, `.run-mode-field`, `.hotkey-mode-field`;
  no field position selectors remain.
- Enabled has a linked clickable label. The existing Toggle accepts optional
  id/labelledby props; existing consumers retain their defaults. The visible
  colon is aria-hidden, so the switch name is “Enabled” / “Bật”. Headless checks
  assert label-click and Space toggling, focus ring and unchanged card height.
- save-notice, i18n-layout and editor-interactions default to bundled Chromium
  when PW_CHROME is unset; headless remains true. Local runs set PW_CHROME
  explicitly because the bundled shell is not installed here.
- The historical `evidence/editor-layout/README.md` links to the current evidence.
- Drag-handle click events are ignored by the row click handler, preventing
  drag-end reselection/caret reset; selection at drag start remains unchanged.

Validation: Go tests pass on macOS; `GOOS=windows GOARCH=amd64 go test ./ui -c`
compiles the native test binary without running it. Frontend tests (415), Svelte
check, catalog check, simulator tests (55), updated bilingual layout/native-probe
matrix and bilingual natural/clamped interactions pass. The updated negative
layout-stability check also passes independently (7 tests). Toast checks are
recorded in the current save-notice JSON files.

The earlier broad i18n scan/archive is historical evidence for 76de63a, not a
newly green check for this repair. Its acknowledged limitations remain. Native
post-repair plain/garble execution and latency proof are left to Windows CI;
no CI watch was started. All local browser checks were explicitly headless.


## Compact-height follow-up after 9d80146

Mouse rows use the shared 24px control height and `align-content:space-between`;
only the row gaps absorb the surplus. The Mouse section flex rules remain, so
its hint still ends at 9px. A DOM assertion requires the heights of **all**
`.add-col button` nodes to differ by at most 1px; the actual heights are uniformly
24px for Mouse and Keyboard/Wait/Lock across all 12 en/vi cells. Card slack stays
9/9/9 and sub-column gaps 9/9. Window sizes and visible row counts compare equal
to 9d80146; see `compact-buttons.json`. All screenshot cells were refreshed,
including FHD 100 en/vi and HD 150 en/vi (5/36 actions and lower controls).

Editor-layout and editor-coverage now also use bundled Chromium unless PW_CHROME
is explicitly set, with headless always true. This completes the fallback audit
of all five editor check scripts. Local runs used an explicit PW_CHROME override.
The Enabled accessible name also strips a trailing ASCII/full-width colon and
surrounding spaces. The native Go checks are unchanged in this follow-up.
