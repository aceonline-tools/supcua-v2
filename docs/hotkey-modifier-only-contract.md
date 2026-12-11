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
  `ctrl+lctrl`), unknown token, and Win while `allowWinModifierOnly` is false (default; `bridge/format.go`).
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

`executor.TriggerMask` unchanged: a chord's mask is the union of its families.

## Windows transport (M2)

Code: `hotkey/chordengine.go` (platform-neutral engine), `hotkey/chordhook_windows.go` (hooks),
`hotkey/chordvk.go`, `hotkey/chordprune.go`.

- **Hooks.** One locked OS thread with a message pump installs `WH_KEYBOARD_LL` and `WH_MOUSE_LL` only while
  at least one chord is registered (0 -> 1 installs, 1 -> 0 removes). With no chord binding there is no hook and
  no behaviour change. The callbacks copy the event, push it to a bounded queue, call `CallNextHookEx` and never
  swallow or block. Mouse moves and wheel are dropped in the callback. Key downs, ups, auto-repeats and mouse
  button downs/ups are delivered. `LLKHF_INJECTED` / `LLMHF_INJECTED` set `Injected`.
- **Sided VKs.** The hook reports sided modifier VKs. A generic VK (0x10-0x12) is mapped by `SidedModifierVK`:
  Shift by scan code 0x36 (right) else left; Ctrl/Alt by the extended flag (right) else left.
- **Queue and overflow.** Capacity 4096. A full queue drops the event and raises a flag; the dispatcher then
  discards the queue, calls `Invalidate`, then `Reset(snapshot)`. Nothing fires until the modifiers are neutral.
- **Snapshot.** `Reset(snapshot)` follows every `Invalidate`: a one-time `GetAsyncKeyState` scan of VK 0x08-0xFE
  (no mouse buttons, no generic modifiers). Taken on install, re-install, overflow, mute/suspend change and
  lock/capture begin and end.
- **Stale held keys.** On every neutral -> first-modifier-down transition the engine scans the keys and drops from
  the detector's held set any key not physically down (`ChordDetector.PruneHeldKeys`; removes only, never adds).
  A key-up lost while an elevated window had focus therefore cannot make a later fresh press look like a repeat.
- **Dispatch.** Fired ids run their callbacks on a new goroutine, off the hook thread and the dispatcher; the
  epoch is read at detection.
- **Mute/suspend.** `Manager.SetSuspended` also mutes chords: fires are dropped while muted, and every change does
  `Invalidate` + `Reset(snapshot)`, so a gesture begun during a mute never fires after it.
- **Health.** Windows silently removes an LL hook that exceeds `LowLevelHooksTimeout`. A 500 ms watchdog compares
  the modifier state the hook saw (all events, injected included) with `GetAsyncKeyState` of the eight modifier
  VKs. A mismatch with no event in between that persists for two ticks (about 1 s), or a hook that failed to
  re-install, makes the hook thread unhook and re-hook, followed by `Invalidate` + `Reset(snapshot)`. The watchdog
  is skipped while muted or blocked. Limit: a hook removed while no modifier is held and no gesture runs is
  noticed at the next modifier press; that first gesture is dropped, never mis-fired.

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
gone: events are still tracked, fires are dropped, and each transition does `Invalidate` + `Reset(snapshot)`. Seam:
`executor.SetInputBlockObserver` and `webview.SetCaptureObserver`, wired in `main.go`. Capture blocks for the whole
recording session, which can be stricter than legacy while another window is foreground; it never fires wrongly.

### Injected input

Production: injected modifiers never arm a gesture and an injected fresh key/button cancels one. The integration
tests set `InjectedAsPhysical` through `Manager.SetChordInjectedAsPhysical`, which exists only in builds with
`-tags supcua_integration` (`hotkey/chordtestseam_windows.go`); production binaries, config and flags cannot reach it.

### Win

`allowWinModifierOnly` stays `false` (`bridge/format.go`). `TestModOnlyWinExperiment` injects LWin+LShift and
LCtrl+LWin in every press and release order with the hook live (not swallowing), compares the foreground
window class and executable before and after, and runs a bare LWin tap as a positive control. It logs `WINEXP`
lines (combination, press order, release order, shellUI yes/no, control yes/no) and a `WINEXP VERDICT` line. It never
fails on the outcome. Enabling Win chords is a one-line change made from that CI log.

### Elevation

Both manifests (`main.manifest`, `supcua-v2.exe.manifest`) have no `requestedExecutionLevel` and no `uiAccess`, so
the app runs as invoker at the user's integrity level. User Interface Privilege Isolation means a low-level hook of a
non-elevated process does not see input while a window of a higher integrity level (an elevated game) is in the
foreground. **Affected setup: game elevated, supcua not elevated.** There, modifier-only hotkeys do not fire, while
legacy `RegisterHotKey` combos still do. `SendInput` from supcua into that game fails by the same rule, so scripts
cannot act on it anyway. **Remedy: run supcua as administrator too**; the hook then sees the input and injection
works. Not worked around: no polling fallback (it could not see fresh keys, so it risks wrong fires).

## Layout-switch advisory (M2)

`SettingsDTO.os_layout_switch` (`settings.get`; omitted when empty): `"ctrl+shift" | "alt+shift" | "grave" | ""`.
It names the Windows gesture that switches the input language/layout, which can disturb a Ctrl+Shift or Alt+Shift
chord. Read from `HKCU\Keyboard Layout\Toggle`, values `Language Hotkey`, `Layout Hotkey`, then legacy `Hotkey`;
the first one present decides (1 = Alt+Shift, 2 = Ctrl+Shift, 4 = grave accent, 3 or anything else = none). If none is
present Windows defaults to Alt+Shift. With fewer than two installed layouts (`GetKeyboardLayoutList`) the value is
`""`, since nothing can be switched. Non-Windows: `""`. Mapping: `bridge/layoutswitch.go`.
