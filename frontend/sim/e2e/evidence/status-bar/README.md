# Status bar and enable-column evidence

Base: `1ee3284a619efb1dcd6107ea1da876426aff1451` (fresh clone of main).
Environment: macOS arm64, Node v26.5.0, Chrome 158.0.8127.37, production Svelte/CSS with MockBackend.

The status card uses the existing Lucide `mouse` and `keyboard` icons, both 14×14 CSS px, vertically centred (0px centre offset), with a 4px icon/text gap. Visible text is `locked`/`unlocked` or `khóa`/`mở khóa`. Existing full device/state strings supply both the title tooltip and accessible name. New catalogue IDs: `main.locked`, `main.unlocked`, `main.colEnabled` (en+vi); generated types included. No icon paths added and no unrelated translations changed.

Each state reserves 54px (4.5em at 12px); unlocked text measures 51.30px en / 48.20px vi. Maximum x/y/width/height change across every immediate status-card child when toggling locks: **0px**, in all 12 locale/size/scaling combinations. Both locked and unlocked cases pass (24 cases). The RCtrl chip is absent only from this card; the sidebar hotkey reference and all hotkey handling remain intact.

| 624×381 CSS, 100%, unlocked | en before | vi before | after (both) |
|---|---:|---:|---:|
| Card content protrusion beyond card right edge | 136.61px | 159.28px | 0px |
| Keyboard text beyond viewport right edge | 53.20px | 75.88px | 0px |
| main scrollWidth / clientWidth | 556 / 437 | 578 / 437 | 437 / 437 |

Before numbers differ from the brief's earlier measurements because this is a fresh macOS/Chrome/font run. `before-measurements.json` records the actual baseline; `after-measurements.json` contains all 24 cases. Minimum logical size is 624×381 at all three DPRs. Default logical sizes are 984×921, 984×777, and 984×633 at 100%, 125%, and 150% respectively, from `sim/src/sizing.ts` host rules. No main horizontal scrolling, status-card overflow, or clipped status text remains in any case.

The enable header reads `On` / `Bật`. The grid column remains 32px. Its 22px text target mirrors the checkbox hit target's -3px inset; measured text widths are 16.27px / 18.88px. Header/checkbox centre offset is 0px; header y/height matches the other header cells (16px high). All scaling/size/language cases pass.

Screenshots include the status bar and list header: `after-{en,vi}-{default,minimum}-{locked,unlocked}.png` at 100%, plus the matching `before-*` screenshots. Full-window screenshots retain surrounding context; table name wrapping at minimum is outside this patch.

## Reproduce

From frontend, with Playwright installed:

```sh
PLAYWRIGHT_DIR=/path/to/playwright-package-root PW_CHROME='/Applications/Google Chrome.app/Contents/MacOS/Google Chrome' node sim/e2e/status-bar.mjs
PLAYWRIGHT_DIR=/path/to/playwright-package-root PW_CHROME='/Applications/Google Chrome.app/Contents/MacOS/Google Chrome' node sim/e2e/status-bar.mjs --before
```

The baseline mode loads Scripts.svelte and app.css from the immutable original base using a Vite load hook; it never rewrites the working tree. Selectors are structural and locale-independent. No existing self-test/e2e selector depended on the status RCtrl text (searched frontend and ui self-tests), so none required removal.

Validation logs are stored here: Go tests passed; frontend 415 tests passed; svelte-check 0 errors/0 warnings; i18n generated-type check passed; simulator 55 tests passed. `npm ci` completed with no vulnerabilities. Native Windows/WebView2 rendering and real keyboard-hook execution are not exercised on macOS; the diff changes no hotkey code.

Main-window i18n audit: `i18n-layout.mjs --main --no-visible --base http://127.0.0.1:5794 --out /tmp/status-bar-main-final` passed with **0 vi regressions**, 0 status-card findings across all surfaces/sizes/scalings, and a positive negative-control sensitivity proof. At minimum it still reports 55 findings per language across scripts surfaces (table/footer/other surrounding content); these are retained in `i18n-layout-overflow-report.json`, not counted as a status-bar pass. Default has 0 findings. The full Settings/editor/loader audit is outside this bounded change; an initial broad run was stopped and replaced by this main-window audit.

## Review repair round

Compared with candidate `b36696e471feff3405c8ade4e3db5cdb542d0d88` (`pre-repair-measurements.json`), state slots remain 54px wide and text remains 51.30px en / 48.20px vi. Computed styles now confirm `overflow-x: hidden` and `text-overflow: ellipsis` in every case; full title/accessible labels remain identical. The status left padding is restored to `var(--pad-x)` (12px); right padding is reduced from 8px to 4px to preserve available width. At minimum the first content edge moves from x=199 to x=203px, aligning with the table row content. In both languages main scroll/client width stays 437/437px, status overflow stays 0px, and lock-toggle movement stays 0px. All 24 headless cases pass again. Geometry assertions now use absolute tolerance <0.5px. Catalogue context added to both lock-state IDs.

All suites were rerun successfully: Go, 415 frontend tests, svelte-check, generated i18n check, 55 simulator tests, and headless status-bar matrix. The refreshed main i18n-layout audit passes with 0 Vietnamese regressions and no status findings; 55 unrelated minimum-size findings per language remain. Updated screenshots, JSON, and logs in this directory describe the repaired candidate. Browser scripts ran headless and terminated their own browser/server processes.

## Checkbox restoration after user correction

Reverted commits `46a739f` and `90ea0a7` in order. The script/group enable controls are checkboxes again; the enable column is 32px and the On/Bật header retains its original checkbox alignment. Immediately after the reverts, the entire tree matched `5b4ebf4` (empty `git diff --stat 5b4ebf4 HEAD`). Production source remains identical to that accepted status-bar candidate. The four Scripts checkbox tests and all 24 headless status-bar cases pass again. The current evidence update adds only this note and `checkbox-restored-test.log`; status screenshots/measurements were regenerated by the headless harness.
