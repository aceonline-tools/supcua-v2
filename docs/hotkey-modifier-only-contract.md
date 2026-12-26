# Modifier-only hotkeys — M1 contract

A modifier-only ("chord") hotkey is two or more modifier families and no main key, for app and
script hotkeys. It fires on **release**. Existing hotkeys behave exactly as before. Code:
`hotkey/chord.go` (contract, overlap, state machine), `bridge/format.go` (parse/validate),
`router.go` (routing), `ui/capture_mods.go` (recording).

## Representation and storage

`{"modifiers":["lctrl","lshift"],"key":""}`. Same JSON shape as every hotkey; no schema change.
Only a record with an **empty Key** is a chord. A record with a Key keeps its legacy rules, including
a modifier name as Key (`{"modifiers":["ctrl"],"key":"lshift"}`, which the old parser accepted and
still round-trips unchanged). A single bare modifier is the legacy `{"modifiers":[],"key":"rctrl"}`.

- Tokens: `ctrl|alt|shift|win` (generic, either side) or `l|r` + family (sided).
- Valid: >= 2 distinct families. Rejected: < 2 families, a family twice (`lctrl+rctrl`,
  `ctrl+lctrl`), unknown token, and Win only while `allowWinModifierOnly` is false (`bridge/format.go`; default `true`, mirrored by `ALLOW_WIN_MODIFIER_ONLY` in `frontend/src/lib/chord.ts`).
- Normalised: lower case, canonical family order ctrl, alt, shift, win; sided/generic spelling kept.
- Capture stores sided names. Parse/import accept generic ones.

### Text form (Settings `settings.update`, display)

Display is `lctrl + lshift`. `ParseHotkey` reads text made only of modifier names as a chord, except
the legacy shape `<generic mods> + <sided modifier>` (`ctrl + lshift`), which stays the legacy record.
Known limit: a chord mixing generic and sided names whose canonical last token is sided
(`ctrl + lshift`) cannot be typed as text; use all-sided, all-generic, or sided-first (`lctrl + shift`).
Capture always produces all-sided names.

### Validation errors

`HOTKEY_INVALID` (script save, `field` = the hotkey field) or `INVALID_SETTING` (settings) with a
machine-readable `reason`:
`modifier_only_win_disabled`, `modifier_only_same_family`, `modifier_only_too_few`,
`modifier_only_unknown_modifier`. Empty for every other invalid hotkey.

## Conflicts and overlap

Router identity stays `comboKey` (equality). `hotkey.Overlap(a,b)` is separate: one gesture could
fire both. `ConflictChecker.Conflicts = HotkeysEqual || Overlap`, used by editor.save (other-script,
`self`, `app` kinds) and settings.update (`HOTKEY_CONFLICT` vs scripts; fixed vs fixed is
`INVALID_SETTING`).

| pair | conflict |
|---|---|
| chord vs chord, same families, sides compatible (generic ~ either, l!~r) | yes |
| chord vs legacy bare modifier the chord contains (side-compatible) | yes |
| chord vs modifier+key | no |
| disjoint sided (`lctrl+lshift` vs `rctrl+rshift`); different family sets | no |

### Overlap already on disk (load time)

Both bindings are registered. The router adds an advisory `HotkeyFailure` per binding in
`hotkey_failures`: `code: "HOTKEY_CONFLICT"`, `reason: "overlap"`, `also: {kind, scriptId, name,
field, display}` naming the other binding. An OS refusal keeps `code: "HOTKEY_REGISTER_FAILED"` and no
reason.

## Firing rule (`hotkey.ChordDetector`, pure)

A gesture runs from the first modifier down (none held) to the last modifier up. A binding fires once,
at that final release, iff all hold:

1. at some instant the held modifiers equalled its set exactly (sides match, generic matches either);
2. no modifier outside its set went down;
3. no **fresh** non-modifier key-down or mouse-button-down happened during it. A key or button already
   down when the gesture began (a player holding W, or a mouse button) does not taint it; its
   auto-repeat key-downs and its release are ignored. A key that was up at the start, or one released
   and pressed again during the gesture, is fresh and cancels. The detector tracks held non-modifier
   keys continuously, also while neutral; `Reset(held)` seeds them;
4. no invalidation (`Invalidate`: event loss, lock/capture transition, mute/suspend, hook restart).
   After one, or after `Reset(held)` with modifiers down, nothing fires until the **modifiers** are
   back to neutral; held non-modifier keys do not delay recovery.

Exact match: a generic binding member matches any non-empty set of held sides of its family, so
LCtrl+RCtrl+LShift equals generic `ctrl+shift` the moment LShift goes down; a sided member matches
only that side held alone (the other side is an outside modifier and kills it). The match is also
re-evaluated after each modifier release while the gesture is still running; `hit` is sticky and the
binding fires only on the final release, and only if it was never killed.

Recovery: `Invalidate` keeps the last known held non-modifier set. **M2 must call `Reset(snapshot)`
right after every `Invalidate`**, with a one-time key-state scan; Reset replaces the held set. Keys
in the snapshot are pre-held (not fresh): their repeats and release are ignored. Dirty ends when the
modifiers are neutral; a lost key-up is corrected by the snapshot.

Partial release + re-press stays one gesture. Auto-repeats are ignored. Both sides of one family held
(LCtrl+RCtrl+LShift): a generic `ctrl+shift` stays alive (and fired if it matched earlier); a sided
`lctrl+lshift` is killed by RCtrl. Injected events: modifiers never arm and are ignored; an injected
key/button while a physical gesture is armed cancels it; outside a gesture they are invisible.
`ChordDetector.InjectedAsPhysical` is test-only. Generic modifier VKs (0x10-0x12) are not modifiers
here; the hook reports sided VKs. Bindings added mid-gesture do not fire for it.

States: Neutral, Armed (gesture running), Dirty (until modifiers are neutral, never fires).
Transport requirement (M2): the hook must deliver non-modifier key-**ups** and auto-**repeat**
key-downs as well as first downs, and mouse-button downs and ups; the held set and the fresh/repeat
distinction depend on them. A lost key-up is an event loss: call `Invalidate`.
Events: `Feed(ChordEvent{VK, Down, Mouse, Injected}) []int` returns fired ids.

## Manager seam

```go
type ChordRegistry interface {
    RegisterChord(hk model.Hotkey, cb HotkeyCallback) (id int, err error)
}
// Unregister(id) is the existing Manager method.
```

The router calls `RegisterChord` iff `hotkey.IsChord(hk)` and the registry implements the interface;
otherwise it reports a failure (`ErrChordUnsupported`). Never `Register`/RegisterHotKey/VK 0. Reserve,
Commit, Abort, moves and swaps work as for any binding (live entry `{id, hotkey}`). `*hotkey.Manager`
returns `ErrChordUnsupported` on non-Windows. On Windows it is implemented as described below. Chord ids
come from their own range (`hotkey.IsChordID`, >= 2^30) so `Unregister` routes them.

## Capture

Settings and script recorders: a chord is recorded when >= 2 families are held together, all released,
and no non-modifier key went down between. Reports sided names, `key: ""`. A single modifier tap still
records the bare legacy key (Settings); modifier+key records the combo as before. Nothing is recorded
when the pressed set wandered, a family doubled, a modifier was already held at recording start (side
unknown), or a key was held first. Win taps stay unrecorded; a Win chord is recorded and rejected at
validation (not dropped). The script recorder now receives Alt events (`StartKeyCaptureWithAlt`; still
swallowed as before). Behaviour change: Ctrl+Win released with no key no longer also records a bare
`lctrl`.

## Guard

`executor.TriggerMask` unchanged: a chord's mask is the union of its families. A chord's run still waits for
these modifiers to be released (`modifiers_held` after 3 s); only modifier+key combos skip the wait (see
`hotkey-combos-contract.md`, "Start and injection").

## Windows transport (M2)

Code: `hotkey/chordengine.go` (ordered stream and dispatcher, platform neutral), `hotkey/chordsuper.go` (health
supervisor, platform neutral), `hotkey/chordhook_windows.go` (the hooks), `hotkey/chordvk.go`, `hotkey/chordprune.go`.

### One ordered stream, one owner

- The hook callbacks (`WH_KEYBOARD_LL`, `WH_MOUSE_LL`, one locked thread with its own pump) copy the event
  (`VK, Down, Mouse, Injected`, LL `time`) and do a non-blocking `select/default` send of that fixed-size value into a
  preallocated channel (4096), then `CallNextHookEx`. No lock, no allocation, never swallow. A full channel sets an
  atomic overflow flag. Mouse moves and wheel are dropped in the callback; key downs, ups, repeats and mouse button
  downs/ups are sent. `LLKHF_INJECTED` / `LLMHF_INJECTED` set `Injected`.
- Every control change is a message in the same channel: mute/suspend, block begin/end, register, unregister, fence,
  resync. The overflow flag is checked by the dispatcher before each message.
- One dispatcher goroutine owns the detector, the callbacks, the gate counters and the fence. The fire decision and the
  gate check happen there, at processing time; callbacks are then launched (`go cb`) off the hook thread. There is no
  cached gate and no cross-goroutine gate read. **A transition takes effect at the point the dispatcher processes it**:
  events queued before it are judged under the old gate, events after it under the new one, and every transition does
  `Invalidate` + `Reset(snapshot)`, so no gesture fires across one.
- Overflow: the dispatcher discards what is queued (still applying control messages), then `Invalidate` +
  `Reset(snapshot)`. Nothing fires until the modifiers are neutral.
- Snapshot: a one-time `GetAsyncKeyState` scan of VK 0x08-0xFE (no mouse buttons, no generic modifiers), after every
  `Invalidate`: install, re-install, overflow, mute/suspend change, lock/capture begin and end, resync.
- Hooks exist only while at least one chord is registered (0 -> 1 installs, 1 -> 0 removes and discards queued events).
  Without chord bindings there is no hook and no behaviour change. Generic modifier VKs (0x10-0x12) map to sided ones
  with `SidedModifierVK` (Shift by scan code 0x36, Ctrl/Alt by the extended flag, left when ambiguous).
- Chord ids come from their own range (`IsChordID`, >= 2^30). `Manager.SetSuspended` mutes chords like the polled
  bare-modifier hotkeys (fires are dropped; each change resyncs).

### Stale held keys

A lost key-up must not make a later fresh press look like an auto-repeat. The engine records the LL time of the last
down/repeat of each held non-modifier key. At every neutral -> first-modifier-down event it forgets every key whose last
down/repeat is older than the keyboard repeat window: `SPI_GETKEYBOARDDELAY` (250-1000 ms) + one repeat period
(`SPI_GETKEYBOARDSPEED`) + 150 ms, capped at 1.2 s. A key that is held and still repeating survives. Mouse buttons
have no repeats: any button down during a gesture is fresh and cancels, and a pre-held button sends no new down, so no
held-button tracking exists. The rule errs toward not firing: a key that is held but has stopped repeating (Windows
repeats only the last key pressed) is forgotten, and its next repeat then cancels the gesture. **Residual:** a key-up
lost within the repeat window just before a gesture is not corrected; a fresh press of that key is then treated as a
repeat.

### Health: fence first

A 500 ms supervisor compares the state the hook saw (modifiers and the five mouse buttons, injected events included)
with `GetAsyncKeyState` (left/right mouse bits swapped when `SM_SWAPBUTTON` is set). A mismatch with no event in
between that persists for two ticks (about 1 s), or hooks that are not live, starts a recovery in this order:

1. FENCE + `Invalidate` is sent into the stream, and the supervisor waits until the dispatcher has APPLIED it
   (acknowledged after `fenced` is set; the wait is cancelled by shutdown) before the hooks are touched; while fenced
   the dispatcher fires nothing.
2. The hook thread unhooks and re-hooks.
3. On success: `Reset(snapshot)`, then UNFENCE.
4. On failure: stay fenced, report `chord_hook_unavailable` (below) and retry with exponential backoff (1 s up to 30 s).
   The failure is tracked on its own: every retry waits for the backoff, whether or not the hooks still look live
   (a failed post or an unanswered re-install can leave them so), and a retry runs even with no new mismatch.

Queue overflow discards every queued input event but never reorders controls: the dequeued message and then each
queued control are applied in FIFO order, followed by one resync from a snapshot.

The check is skipped while a lock or capture is active (those hooks may legitimately hide events). Limit: a hook
removed while no key is held and no gesture runs is noticed at the next press; that first gesture is dropped, never
mis-fired. Failure reporting: `Manager.SetChordHealthObserver` -> `main.go` -> `hotkey_failures` with source
`chord-hook`: `{kind: "app", field: "chord_hook", code: "HOTKEY_REGISTER_FAILED", reason: "chord_hook_unavailable"}`,
cleared when the hooks are back.

Shutdown: the transport takes its state under its mutex, releases it, then joins: the supervisor first (so no
re-install is posted afterwards; its waits are all cancelable), then the hook thread (quit post checked, bounded join).
Each hook thread is one owned lifetime, and its supervisor can only reach that thread; each re-install request carries
a sequence number and a late answer to an abandoned request is discarded. If the join times out (or the quit could
not be posted), the lifetime stays owned with its quit request: the sink is cleared, the teardown is reported as
`chord_hook_unavailable` (never as clean), and every later uninstall or install attempt re-sends the quit and waits
again, bounded. A new registration fails until that thread has exited, so two hook threads never share the hook
globals. The report is cleared by the next successful install. A supervisor whose shutdown has begun reports
nothing. Health reports are delivered on their own goroutine (latest value wins, order kept), never on the
dispatcher or the supervisor, so an observer that blocks or calls back into the engine cannot stall them.

### Locks and capture

Evidence that legacy hotkeys do not fire under a lock: the `lock_keyboard` hooks (`executor/input.go`,
`WH_KEYBOARD_LL`/`WH_MOUSE_LL`) return 1 for every physical event. A low-level hook that returns 1 ends the chain
and the key never reaches `RegisterHotKey` processing; polled bare-modifier hotkeys read `GetAsyncKeyState`, which a
swallowed key never updates. The one exception is the RCtrl emergency toggle, which the lock hook calls itself
(unchanged). Key capture (`ui/webview/capture_windows.go`) swallows the same way. CI cannot prove this: the lock lets
injected input through, so only physical input is blocked.

Rule: modifier-only availability equals legacy availability, so chords do **not** fire during a lock or capture.
Hook order depends on install time, so the chord hook cannot rely on the lock hook being ahead of it. The engine is
therefore "blocked" (`Manager.SetInputBlocked`, nested) from before the lock/capture hook goes in until after it is
gone: events are still tracked, fires are dropped, and each transition resyncs. Seam:
`executor.SetInputBlockObserver` and `webview.SetCaptureObserver`, wired in `main.go`. Capture blocks for the whole
recording session, which can be stricter than legacy while another window is foreground; it never fires wrongly.

### Injected input

Production: injected modifiers never arm a gesture and an injected fresh key/button cancels one. The integration
tests set the detector's unexported `injectedAsPhysical` through `Manager.SetChordInjectedAsPhysical`, which exists
only in builds with `-tags supcua_integration` (`hotkey/chordtestseam_windows.go`); production binaries, config and
flags cannot reach it, and the field is set from nowhere else except `_test.go` files.

### Win

`allowWinModifierOnly` is `true` (`bridge/format.go`, frontend `ALLOW_WIN_MODIFIER_ONLY`), so chords containing Win are recorded, saved, conflict-checked and fired. Setting both to `false` restores the `modifier_only_win_disabled` rejection. `TestModOnlyWinExperiment` injects, with the hook live (not swallowing), LWin and RWin each with LShift, LCtrl and LAlt (6 chords) plus `lctrl+lshift+lwin`, each in all 4 press/release orders (Win pressed first/last x released first/last): 28 probes, about 40 s, plus a bare LWin tap as a positive control. A foreground sampler (class, exe, hwnd every 20 ms) runs concurrently from before the first injected event until 800 ms after the last, and the modifier state is checked right after each probe, before any recovery. Each `WINEXP` line gives the combination, press order, release order, delivery count, `shellUI`/`fgChanged` (the foreground was not the receiver at any sample), the foreground windows seen (class/exe, offset, count) and `modsDown`. The final `WINEXP VERDICT` is `safe` only if the control was detected AND every probe delivered its chord AND no shell UI was seen AND no modifier was left down; `unsafe` if shell UI was seen or a modifier stuck anywhere; otherwise `inconclusive`. It never fails on the outcome; the scenario-end stuck-modifier assertion (before corrective cleanup) applies to every `TestModOnly*` test.

**Result (CI run 48722923733, commit 5bb4ca8, old probe set):** the control opened shell UI (SearchHost); only `lwin+lshift` and `lctrl+lwin` were probed (4 orders each), all delivered with `shellUI=no`, `WINEXP VERDICT safe`. That run did not cover RWin, Alt+Win or 3-modifier Win chords.

**Result (extended probe set, CI run 48724967257, commit a96340b):** the control (a bare LWin tap) opened shell UI (SearchHost, `shellUI=yes`), so the runner can see the Start menu. All 28 probes (LWin and RWin x Shift, Ctrl and Alt, plus `lctrl+lshift+lwin`, each in 4 press/release orders) reported `delivered=1`, `shellUI=no`, `fgChanged=no`, `modsDown=none`. `WINEXP VERDICT safe (control=yes allProbesDelivered=yes anyShellUI=no anyStuckModifier=no focusAlwaysRegained=yes)`; all 9 `TestModOnly*` tests passed. Win stays enabled.

**Residual risk:** proven on the CI Windows image with injected input only, not physical input or a user's Win 10/11 desktop (shell version, Start replacements, third-party Win-key handlers may differ). Right-sided non-Win modifiers (RShift, RCtrl, RAlt) were not probed. The foreground is sampled periodically (every 20 ms), so a shorter-lived window could be missed. If Start opens in the field, set both switches to `false`.

### Elevation

Both manifests (`main.manifest`, `supcua-v2.exe.manifest`) have no `requestedExecutionLevel` and no `uiAccess`, so
the app runs as invoker at the user's integrity level. User Interface Privilege Isolation means a low-level hook of a
non-elevated process does not see input while a window of a higher integrity level (an elevated game) is in the
foreground. **Affected setup: game elevated, supcua not elevated.** There, modifier-only hotkeys do not fire, while
legacy `RegisterHotKey` combos still do. `SendInput` from supcua into that game fails by the same rule, so scripts
cannot act on it anyway. **Remedy: run supcua as administrator too**; the hook then sees the input and injection
works. Not worked around: no polling fallback (it could not see fresh keys, so it risks wrong fires).

## Layout-switch advisory (M2)

`SettingsDTO.os_layout_switch` (`settings.get`): a list of the active Windows input-switching gestures, each one of
`"alt+shift" | "ctrl+shift" | "grave"`, in the order language then layout, without duplicates. **Absent (omitted) means
none**, which is also what a non-Windows build returns; the field is `omitempty`. It names gestures that can disturb a
Ctrl+Shift or Alt+Shift chord. Read from `HKCU\Keyboard Layout\Toggle`: `Language Hotkey` (input language) and
`Layout Hotkey` (layout within a language) are read independently and both can be active; the legacy `Hotkey` is read
only when both are absent. Values: 1 = Alt+Shift, 2 = Ctrl+Shift, 4 = grave accent, 3 or anything else = none (one
value being 3 never masks the other). If no value is present Windows defaults to Alt+Shift. With fewer than two
installed layouts (`GetKeyboardLayoutList`) the list is empty. Residual: the mapping is not validated on real Windows
10/11 installs. Mapping: `bridge/layoutswitch.go`.
