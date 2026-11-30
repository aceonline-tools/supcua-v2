# Open-speed audit of e1b010f

Product code is unchanged by this audit. All 216 available trials were extracted (six commits, plain and garble, three entry methods, one first trial plus five repeats). The added native test closes a missing 720x240 reachability proof; it is not a speed optimization. No latency or layout bound was loosened.

Observed repeats on e1b010f are slower than the nearest main run by 37 ms visible and 45.5 ms usable when pooled descriptively across both builds and entry methods. Only about 3 ms is directly tied to the additional measurement pass. The remaining difference is not causally separable into runner variance and bootstrap/render work from these unpaired traces. Do not treat a green bound check as proof of no regression, or attribute all 37 ms to the layout.

The baseline artifacts were downloaded into new directories for runs 46349117907 (ac0e496) and 46350639272 (9a38bf3). Comparison runs are 46351165749 (0472318), 46354266193 (bcaaeca), 46356397183 (4833b3e) and 46363063436 (e1b010f). The source data, every trial and original stage line are in analysis.json.

All jobs use the windows-latest pool, not the same physical runner. Main 9a38bf3 and e1b010f have the same Windows image, OS and runner version, but different VM IDs and Azure regions (westus3 versus eastus). The unusually fast 0472318 VM was in southcentralus. runner-environment.json records the exact metadata. These are same-image CI baselines, not a paired same-VM experiment.

**First / repeat median / repeat maximum, milliseconds.** There are five repeats per cell. Visible is first captured nonblank frame; usable additionally waits for a ready-page evaluation and another screen capture, so their difference includes test confirmation overhead.

| Run | Build | Entry | Visible first / med / max | Usable first / med / max | measures |
|---|---|---|---|---|---|
| main-ac0e496 | plain | new | 189/160/170 | 279/241/255 | [1] |
| main-ac0e496 | plain | dblclick | 166/165/177 | 266/263/278 | [1] |
| main-ac0e496 | plain | edit | 173/176/177 | 279/257/277 | [1] |
| main-ac0e496 | garble | new | 190/157/176 | 292/242/246 | [1] |
| main-ac0e496 | garble | dblclick | 180/164/182 | 283/260/278 | [1] |
| main-ac0e496 | garble | edit | 187/176/204 | 273/260/290 | [1] |
| main-9a38bf3 | plain | new | 189/173/175 | 276/257/260 | [1] |
| main-9a38bf3 | plain | dblclick | 180/178/181 | 267/263/267 | [1] |
| main-9a38bf3 | plain | edit | 190/174/189 | 278/260/275 | [1] |
| main-9a38bf3 | garble | new | 201/189/191 | 319/273/278 | [1] |
| main-9a38bf3 | garble | dblclick | 196/194/199 | 299/278/308 | [1] |
| main-9a38bf3 | garble | edit | 203/190/191 | 307/277/291 | [1] |
| 0472318 | plain | new | 160/139/143 | 243/223/237 | [1] |
| 0472318 | plain | dblclick | 152/147/149 | 236/230/247 | [1] |
| 0472318 | plain | edit | 141/145/157 | 246/231/246 | [1] |
| 0472318 | garble | new | 175/141/142 | 264/226/241 | [1] |
| 0472318 | garble | dblclick | 148/147/173 | 233/234/244 | [1] |
| 0472318 | garble | edit | 141/143/145 | 228/228/230 | [1] |
| bcaaeca | plain | new | 219/187/263 | 305/273/348 | [2] |
| bcaaeca | plain | dblclick | 194/194/195 | 294/280/294 | [2] |
| bcaaeca | plain | edit | 188/190/191 | 291/276/291 | [2] |
| bcaaeca | garble | new | 204/188/205 | 290/272/276 | [2] |
| bcaaeca | garble | dblclick | 195/194/211 | 297/281/312 | [2] |
| bcaaeca | garble | edit | 219/190/205 | 338/275/289 | [2] |
| 4833b3e | plain | new | 252/203/216 | 359/291/312 | [2] |
| 4833b3e | plain | dblclick | 214/221/256 | 300/309/343 | [2] |
| 4833b3e | plain | edit | 218/207/251 | 327/310/339 | [2] |
| 4833b3e | garble | new | 239/204/205 | 356/293/311 | [2] |
| 4833b3e | garble | dblclick | 211/210/212 | 331/299/311 | [2] |
| 4833b3e | garble | edit | 205/206/221 | 308/294/310 | [2] |
| e1b010f | plain | new | 235/213/216 | 356/304/316 | [2] |
| e1b010f | plain | dblclick | 449/238/255 | 599/323/343 | [2] |
| e1b010f | plain | edit | 238/222/301 | 358/309/374 | [2] |
| e1b010f | garble | new | 239/215/217 | 342/304/317 | [2] |
| e1b010f | garble | dblclick | 226/221/226 | 332/311/330 | [2] |
| e1b010f | garble | edit | 232/221/222 | 351/309/311 | [2] |

**Cumulative repeat-median marks, milliseconds from the final mouse-up.** Every requested entry/build is shown. Host `rpc-measured` keeps both events; the table uses the last. The page performance map retains only the last mark of a repeated name. `shown` is recorded after ShowEditorWindow returns; the capture thread can observe visible pixels before that later mark. Medians are calculated independently and are not additive.

| Run | Build | Entry | Ctrl | Nav | Mount | DCL | Ready | Session | Measured(last) | Placed | Painted | Shown |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| main-ac0e496 | plain | new | 23 | 28 | 92 | 93 | 89 | 132 | 134 | 136 | 158 | 164 |
| main-ac0e496 | plain | dblclick | 23 | 29 | 92 | 92 | 89 | 137 | 140 | 142 | 165 | 171 |
| main-ac0e496 | plain | edit | 23 | 29 | 94 | 95 | 91 | 139 | 141 | 144 | 174 | 181 |
| main-ac0e496 | garble | new | 23 | 29 | 91 | 91 | 88 | 130 | 133 | 135 | 156 | 163 |
| main-ac0e496 | garble | dblclick | 22 | 30 | 92 | 93 | 90 | 139 | 141 | 144 | 163 | 169 |
| main-ac0e496 | garble | edit | 25 | 32 | 100 | 100 | 97 | 149 | 152 | 154 | 175 | 182 |
| main-9a38bf3 | plain | new | 25 | 33 | 100 | 100 | 96 | 142 | 145 | 148 | 171 | 178 |
| main-9a38bf3 | plain | dblclick | 24 | 32 | 100 | 101 | 98 | 149 | 152 | 155 | 177 | 184 |
| main-9a38bf3 | plain | edit | 24 | 32 | 99 | 99 | 96 | 148 | 151 | 153 | 174 | 181 |
| main-9a38bf3 | garble | new | 28 | 36 | 108 | 109 | 105 | 157 | 160 | 163 | 188 | 196 |
| main-9a38bf3 | garble | dblclick | 28 | 38 | 104 | 105 | 101 | 160 | 162 | 165 | 192 | 200 |
| main-9a38bf3 | garble | edit | 27 | 35 | 108 | 108 | 105 | 162 | 166 | 168 | 189 | 197 |
| 0472318 | plain | new | 19 | 25 | 77 | 78 | 75 | 108 | 110 | 112 | 138 | 144 |
| 0472318 | plain | dblclick | 20 | 25 | 77 | 77 | 75 | 113 | 115 | 117 | 146 | 151 |
| 0472318 | plain | edit | 21 | 27 | 81 | 81 | 79 | 116 | 119 | 121 | 143 | 149 |
| 0472318 | garble | new | 19 | 25 | 76 | 76 | 74 | 107 | 108 | 111 | 140 | 146 |
| 0472318 | garble | dblclick | 19 | 25 | 81 | 81 | 79 | 115 | 117 | 120 | 147 | 153 |
| 0472318 | garble | edit | 19 | 26 | 77 | 77 | 75 | 112 | 114 | 117 | 143 | 149 |
| bcaaeca | plain | new | 28 | 36 | 108 | 108 | 104 | 149 | 156 | 158 | 186 | 195 |
| bcaaeca | plain | dblclick | 28 | 36 | 107 | 108 | 104 | 156 | 162 | 164 | 193 | 201 |
| bcaaeca | plain | edit | 28 | 35 | 107 | 107 | 104 | 155 | 161 | 164 | 189 | 199 |
| bcaaeca | garble | new | 29 | 37 | 107 | 108 | 105 | 151 | 156 | 158 | 188 | 195 |
| bcaaeca | garble | dblclick | 28 | 36 | 109 | 110 | 106 | 161 | 166 | 169 | 193 | 203 |
| bcaaeca | garble | edit | 28 | 36 | 108 | 109 | 105 | 157 | 162 | 164 | 189 | 197 |
| 4833b3e | plain | new | 29 | 37 | 118 | 119 | 115 | 169 | 176 | 178 | 202 | 212 |
| 4833b3e | plain | dblclick | 31 | 39 | 123 | 123 | 119 | 186 | 192 | 195 | 220 | 230 |
| 4833b3e | plain | edit | 29 | 39 | 118 | 119 | 114 | 178 | 184 | 186 | 206 | 217 |
| 4833b3e | garble | new | 29 | 39 | 117 | 117 | 113 | 167 | 174 | 176 | 203 | 213 |
| 4833b3e | garble | dblclick | 28 | 37 | 116 | 116 | 112 | 174 | 182 | 185 | 208 | 220 |
| 4833b3e | garble | edit | 28 | 36 | 115 | 116 | 112 | 172 | 180 | 182 | 205 | 216 |
| e1b010f | plain | new | 30 | 40 | 118 | 118 | 114 | 172 | 177 | 179 | 213 | 222 |
| e1b010f | plain | dblclick | 32 | 43 | 124 | 124 | 120 | 198 | 206 | 209 | 236 | 247 |
| e1b010f | plain | edit | 33 | 45 | 120 | 121 | 117 | 188 | 194 | 197 | 221 | 233 |
| e1b010f | garble | new | 31 | 42 | 123 | 124 | 118 | 177 | 184 | 186 | 213 | 224 |
| e1b010f | garble | dblclick | 30 | 39 | 114 | 115 | 110 | 185 | 193 | 195 | 219 | 230 |
| e1b010f | garble | edit | 30 | 39 | 111 | 112 | 107 | 181 | 186 | 189 | 220 | 231 |

**Phase costs, pooled repeat medians.** Pooling is descriptive; the 30 repeats share one VM per run and are not independent runner samples. Full per-entry/build values remain in analysis.json.

| Run | Visible | Usable | Controller | Nav to mount | Mount to session | Session to measure | Extra measure pass | Place | Paint | Show |
|---|---|---|---|---|---|---|---|---|---|---|
| main-ac0e496 | 165.5 | 253.5 | 23.0 | 63.0 | 45.0 | 3.0 | 0.0 | 2.0 | 22.0 | 7.0 |
| main-9a38bf3 | 183.5 | 263.5 | 25.0 | 68.5 | 49.5 | 3.0 | 0.0 | 3.0 | 23.0 | 7.5 |
| 0472318 | 143.0 | 228.0 | 19.5 | 53.0 | 34.0 | 2.0 | 0.0 | 2.0 | 25.5 | 6.0 |
| bcaaeca | 190.0 | 276.0 | 28.0 | 72.0 | 48.0 | 2.0 | 3.0 | 2.0 | 25.0 | 9.0 |
| 4833b3e | 206.5 | 298.0 | 29.0 | 80.0 | 57.5 | 4.0 | 3.0 | 2.0 | 23.5 | 11.0 |
| e1b010f | 220.5 | 309.0 | 31.0 | 75.0 | 69.5 | 4.0 | 3.0 | 2.0 | 28.0 | 11.0 |

Main's two same-day runs already vary despite having no production app-source changes between ac0e496 and 9a38bf3 (the diff is simulator/deployment/docs and a simulator test). Plain visible medians move by +13/+13/-2 ms for New/double-click/Edit; garble moves +32/+30/+14 ms. The 0472318 run is faster than both main runs even in pre-navigation controller creation and unchanged initialization work. This demonstrates substantial run-to-run variance; it does not prove all later slowdown is noise. There is no main run on the e1b010f VM or at its late 05:58 job start.

Between main 9a38bf3 and e1b010f, pooled cumulative controller readiness grows 25->31 ms, mounted 102->117 ms, session 151.5->181 ms, last measured 154->187.5 ms, placed 156.5->190 ms and painted 182.5->219.5 ms. Much of the increase has already occurred before measurement. The page:init to page:session median is 0 ms in every run; the growing mount-to-session interval is the concurrent app initialization/transport/render phase. app.getBootState/state/settings/app.ready initialization and editor.open code are unchanged. Rendering can occur while those RPCs are outstanding, so the trace cannot exclude layout cost within that earlier phase.

Every main/047 trial uses one measurement; every bcaaeca/4833/e1 trial uses two because the natural editor is wider than the runner's 1008px client allowance. The extra first-to-last rpc-measured interval is only 3 ms median. Font readiness, synchronous settling and first measurement after session take 4 ms on e1 versus 3 ms on main; there is no evidence of a new long font wait or a 250ms font timeout. The fixed retry accounts for only a small fraction of the total observed difference. Avoiding it alone would leave approximately 34 ms of the visible gap unexplained. Startup/controller and confirmation intervals also slow, while the paint wait varies with compositor scheduling. A paired same-VM ABBA baseline/candidate run or CPU/RPC profiling is needed before assigning the remaining cost or choosing a product optimization.

**449ms outlier: plain, double-click trial #0 in run 46363063436.** This is after six New trials, not initial application startup. It was 449 ms visible and 599 ms usable, with zero blank frames. The original line is preserved in analysis.json.

| Mark | Outlier | Same-run plain double-click repeat median |
|---|---:|---:|
| rpc-openWindow | 8 | 1 |
| createwindow-begin | 10 | 2 |
| createwindow-done | 64 | 2 |
| create-editor-returned | 163 | 26 |
| controller-ready | 192 | 32 |
| mounted / DCL | 256 / 257 | 124 / 124 |
| session | 367 | 198 |
| rpc-measured | 384, 405 | last 206 |
| placed | 413 | 209 |
| painted | 444 | 236 |
| shown | 472 | 247 |
| visible / usable | 449 / 599 | 238 / 323 |

Native host creation took 54 ms instead of about 1 ms; the interval through controller embedding/return took 99 ms instead of about 24 ms. Controller readiness alone was 160 ms late, accounting for most of the 211 ms visible excess over that entry's repeat median. Session/transport and retry were slower too (the outlier retry was 21 ms). This localizes the dominant stall to native creation/embedding before page navigation, not a long font wait or the normal 3ms retry. The marks cannot identify the lower-level OS/COM/scheduler cause. First frame was 1008x459, blankFrames=0; painted reveal, focus and size checks passed.

**720x240 clamped case.** Both native builds in run 46363063436 report the old, mislabeled step `smaller: clamped at the 720x480 CLIENT floor and the root does not scroll` as ok=true, with the actual detail:

```
client css=720x240 dpi=96; viewport=720x240 content=720x240
blankPerColumn=[9 -210]
root[sw,cw,sh,ch]=[720 720 240 240]
doc=[720 720 240 240] actionsListH=53 segoeAvailable=true
```

The negative middle gap is the intended content below its vertically clamped scrollport, not document overflow. The original step proves the document/root dimensions, but did not prove every control's four edges. This audit adds a native `720x240 clamp: every control reachable on all four edges; no root/document overflow or scrolling` step, corrects the stale 480px label to 240px, and restores all scroll positions after probing. It checks clipping ancestors, viewport edges, root/document extents and scroll offsets, including disabled buttons and available role controls. Native execution of the new assertion awaits the candidate CI run.

The exact same probe was executed against a 720x240 browser-simulated viewport in both modes: Toggle checked 38 controls, Separate 39; unreachable=[] in both. Form scroll extents were 344px with client heights 142/140; the grid had scroll/client widths 1046/692; root and document were both [720,720,240,240] and their scroll offsets remained [0,0]. See clamp-browser.json and the two screenshots. This is browser evidence, not a substitute for the pending native assertion.

The acceptance cost currently measured versus the nearest main baseline is +37 ms visible / +45.5 ms usable in these separate-run samples, with a known added retry cost of about 3 ms. No product speed fix is claimed or pushed without causal evidence. If no-regression is required, the remaining attribution question stays open for a paired measurement; otherwise these are the measured numbers for the user decision.
