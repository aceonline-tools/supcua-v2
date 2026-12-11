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

States: Neutral, Armed (gesture running), Dirty (until everything is up, never fires).
Transport requirement (M2): the hook must deliver non-modifier key-**ups** and auto-**repeat**
key-downs as well as first downs, and mouse-button downs and ups; the held set and the fresh/repeat
distinction depend on them. A lost key-up is an event loss: call `Invalidate`.
Events: `Feed(ChordEvent{VK, Down, Mouse, Injected}) []int` returns fired ids.

## Manager seam (M2 implements)

```go
type ChordRegistry interface {
    RegisterChord(hk model.Hotkey, cb HotkeyCallback) (id int, err error)
}
// Unregister(id) is the existing Manager method.
```

The router calls `RegisterChord` iff `hotkey.IsChord(hk)` and the registry implements the interface;
otherwise it reports a failure (`ErrChordUnsupported`). Never `Register`/RegisterHotKey/VK 0. Reserve,
Commit, Abort, moves and swaps work as for any binding (live entry `{id, hotkey}`). `*hotkey.Manager`
on both platforms returns `ErrChordUnsupported` until M2. M2 owns: `ChordDetector.Add/Remove` from
RegisterChord/Unregister, `Feed` from the LL hook, the `Invalidate`/`Reset` triggers, and Win policy.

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
