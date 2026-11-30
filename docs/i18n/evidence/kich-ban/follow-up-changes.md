# Review follow-up

Baseline candidate: `5c017483d4b31541946922c3e2d0c9961919d026`.

| id | Old vi | New vi |
|---|---|---|
| error.save_failed | Không ghi được file kịch bản | Không ghi được tệp kịch bản |
| error.internal.editorOpen | Không mở được trình sửa kịch bản | Không mở được trình soạn thảo kịch bản |
| error.internal.editorClose | Không đóng được trình sửa kịch bản. | Không đóng được trình soạn thảo kịch bản. |
| error.internal.editorReset | Phiên sửa kịch bản đã đặt lại; các thay đổi chưa lưu đã mất. | Phiên soạn thảo kịch bản đã được đặt lại; các thay đổi chưa lưu đã mất. |

All four changes retained. Targeted headless checks cover 4 messages × 3 scales × 2 window sizes: 0 new/worsened findings and 0 notice-height growth. `follow-up-errors.json.gz` contains complete paired measurements against 5c01748. The C5 evidence updates only Vietnamese values for terminology-related entries; English values remain unchanged.

The comparator now detects growth in matched block-count mismatches and quantified scroll findings, and conservatively flags changed unquantified scroll details. Growth/unchanged/improvement negative proofs run with every comparison.

Reproduce the targeted check from the repo root with `node /Users/yanmad27/.agents/skills/playwright-skill/run.js docs/i18n/evidence/kich-ban/check-follow-up-errors.js`. It starts a temporary server on port 5899, launches Chrome with `headless: true`, restores scroll position before each paired scan, and closes both browser and server. Set `KICH_BAN_ROOT` when running from another working directory.

Full headless matrix rerun: 100/125/150%, default and minimum, **0 new or worsened findings in all six cells**; raw inherited findings remain 465, versus 513 on exact main. No wording changes were skipped. Go, Svelte, and i18n checks pass.

The final default-timeout frontend run passes all 415 tests (40 files). An earlier concurrent run hit the existing catalogue negative-proof test’s 5000 ms timeout while browser scans were active; its log is retained separately. No timeout settings were changed. Catalogue and C5 JSON English values are byte-identical to the reviewed candidate (`follow-up-english-parity.json`).
