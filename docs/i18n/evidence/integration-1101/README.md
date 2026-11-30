# Integration v1.10.1 verification

Production tree: 964408be0f8abefd7715fc37679f3630b8793d8e; base main 1ee3284a619efb1dcd6107ea1da876426aff1451. Evidence-only commit follows.

All seven branch heads match the pinned accepted SHAs. Merge #64 resolves i18n-layout editor filtering with mainOnly OR settingsOnly; #65 unions main-only blur and editor CSS. Other merges clean. Generator produces no changes; terminology passes. CI fresh-profile language step and tray_stress input retained.

Local suites pass: Go ./..., npm ci (0 vulnerabilities), 427 frontend tests, Svelte (0 errors/warnings), i18n check, 55 simulator tests. Focused headless editor-layout en/vi, save-notice en/vi, editor-interactions, main-blur, status-bar and settings spacing comparator pass. See local-results and logs.

Full en/vi matrix: 100/125/150 × default/minimum, all main/Settings/editor surfaces at harness real sizes; six cells in each report. macOS arm64 Node 26.5.0, installed Chrome headless via PW_CHROME; no native input. Baseline extracted with git archive from main in isolated .baseline, dependencies linked from fresh integration clone. Baseline harness runs with launch forced headless. Candidate command: PLAYWRIGHT_DIR=<skill> PW_CHROME=<Chrome> node frontend/sim/e2e/i18n-layout.mjs --out <matrix>. Focused simulator uses SIM_TAGS=none SIM_PORT=5930; never port 5710.

## Results and limits

Raw scanners exit 1, not absolute layout passes: baseline 513 vs candidate 861 language-relative findings. Geometry totals: baseline en 9785 / vi 9461; candidate en 9044 / vi 8732. Settings-only retains 24 known findings; settings-spacing-compare passes.

The exact-index magnitude comparator reports 17776 new/worse entries; DOM indices and generated Svelte hashes change across these UI patches. A supplementary normalized-selector comparator preserves >1px per-axis magnitude sensitivity and reports 4218 entries (en 2073, vi 2145): 4212 text-outside-clip and six clipped-text. Offscreen initial Settings findings reflect the documented +48px scroll extent; minimum editor findings reflect the documented unsupported 720×240 safety fixture. Raw findings are retained, not suppressed.

The after-scroll visibility comparison uses surface/language/scaling/window/selector/kind and >1px cut growth. Exactly six new/worse visible findings: save-toast long-reason ellipsis in en and vi at default 100/125/150; these are documented in editor-tall/README.md and have full tooltip coverage in focused passing toast tests. No unexpected new visible clipping. Six screenshots and full raw audits retained.

Windows WebView2/native focus, tray and fresh-profile behavior remain for CI on the final pushed head. No merge, release or tag performed.
