> Historical three-column evidence. Current two-column screenshots, measurements and checks: [editor-tall](../editor-tall/README.md).

# Editor layout evidence

Browser evidence uses macOS arm64, Node 26.5.0 and installed Chrome via Playwright. FHD Windows is simulated at 100/125/150%; native WebView2/font/scrollbar behavior is verified separately by Windows CI.

Script / Add action / Actions remain the three cards. Add action places Mouse and Lock in the left sub-column, Keyboard and Wait & Loop in the right. DOM/focus order follows that visual order. Start and Stop captures share one row; switching mode never resizes or refits the window. Clear remains visible for both filled captures, whose values can ellipsize with a full-value tooltip.

## Measurements

`layout-results.json` asserts identical window dimensions with 3 and 30 actions, aligned bottoms within 1 CSS px, content gaps, both action sub-columns' actual final controls, no truncated button labels, and toolbar containment on both axes. Content offsets below include top inset; the conservative gap includes the bottom border.

| Scaling | Mode | Script card/content/gap | Add action card/content/gap | Mouse+Lock content/gap | Keyboard+Wait content/gap | Outer size |
| --- | --- | --- | --- | --- | --- | --- |
| 100% | Toggle / Separate | 346/335/11 | 346/337/9 | 337/9 | 337/9 | 1090 x 483 |
| 125% | Toggle / Separate | 346/335/11 | 346/337/9 | 337/9 | 337/9 | 1363 x 604 |
| 150% | Toggle / Separate | 346/335/11 | 346/337/9 | 337/9 | 337/9 | 1635 x 725 |

Card/content/gap units are CSS px; outer dimensions are simulated physical px. Width is 90 px narrower than the preceding candidate at 100%. The 125% simulator fits the 1366-wide work-area case without width clamping. Native scrollbar/font metrics may differ; its width clamp uses the same fallback when needed.

The grid retains natural column widths. Height clamping enables form scrolling, and width clamping enables internal horizontal grid scrolling instead of text reflow. Tests cover 1366x400 and 1366x728 at 125%, 1280x728 at 125%, and 1024x720 at 100%. Every form control is scrolled into view and checked against top/bottom and left/right edges. Width-only cases still require <=12px content gaps. Document/root never scroll. There is a 240 CSS px safety height floor.

`editor-<scale>-3.png`, `editor-<scale>-30.png` and `editor-<scale>-separate.png` show both modes. The latter has both Start/Stop values filled and both Clear labels visible. `editor-clamped-<scale>-<width>-<height>.png` covers fallback cases. `after-*`, `sequence-*` and `settings-*` assert 24 CSS px capture heights, including 32-key sequences. Long key values are allowed to ellipsize; action button labels are not. Settings capture uses real browser events; editor values use Raw JSON because the simulator lacks host capture.

`before-*` isolates base ac0e496 global field styles on the unchanged HotkeyInput markup; `before-heights.json` records that baseline.

## CI follow-up

`ci-bcaaeca-failures.json` records the previous run's failures and fixes. The callback whitelist now includes the explicitly once-guarded helper callback. The aggregate latency failure was the 39px Script gap after width reflow, not timing, first-frame sizing, paint or blank frames. Horizontal fallback fixes that layout failure without relaxing any bounds. The previous Win32 helper window_creation_ms values were 213/237; the latest values await Windows CI.

The helper has no package init hook. Main dispatches it only through explicit `-selftest-production -selftest-picker-helper <title>` handling, with a renamed executable check before any normal startup. Diagnostics, unique title, distinct process/basename, all picker assertions and the 20-second deadline remain.

Local checks: 331 frontend tests, 55 simulator tests, 48 lifecycle assertions including a real border drag, Svelte check/build, full Go tests, Windows cross-build and Windows-targeted vet. Native gesture/content/latency proof runs in Windows CI. Existing action handlers and strings remain unchanged; the only UI heading changes remain Script, Add action, and Wait & Loop.

## Reproduction

From `frontend/`: `npm ci`, then `SIM_TAGS=none SIM_PORT=6240 npm run sim`.

From the repository root in another terminal (PLAYWRIGHT_DIR contains node_modules/playwright):

```sh
PLAYWRIGHT_DIR=/path/to/playwright node frontend/sim/e2e/editor-layout.mjs http://127.0.0.1:6240 /tmp/editor-layout-evidence
PLAYWRIGHT_DIR=/path/to/playwright node frontend/sim/e2e/check.mjs http://127.0.0.1:6240 /tmp/editor-layout-lifecycle
```

## Final native scrollbar and clipping guard

The editor uses fixed 320/460/250 CSS px tracks without reserved form/list gutters or any scrollbar-width compensation/probe. Scrollbars appear only for actual overflow. The fixed-track assertion in editorWindow.test.ts replaces the old dynamic weight checks.

Native CI run 46356397183 on 4833b3e reported `natural=1104x444`, shown at `viewport=1008x459 content=1008x459` because its work area was only 1024 physical px wide. That old natural width included two 15px compensated gutters. Removing them gives fixed natural width 1074 CSS px. At 125%, `ceil(1074*1.25)+20 = 1363` outer physical px, fitting 1366 by 3px. This is the new fixed-width calculation; the latest native natural-width observation will come from CI.

The native E1c selftest now requires Segoe UI availability, checks scrollWidth/clientWidth for every editor button, label and placeholder (captured hotkey values excluded from descendant checks), and asserts both action sub-column gaps are at most 12 CSS px. It logs the computed native tracks, viewport/content width, clipped-node details and sub-column gaps. New native execution is pending CI; simulator evidence is regenerated for this revision.
