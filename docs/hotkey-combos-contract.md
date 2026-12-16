# Hotkey combo contract (backend ↔ frontend)

Storage is unchanged: `{"modifiers": [...], "key": "..."}`. Legacy records (missing/null/empty
`modifiers`, single key) load and register as before.

- Canonical modifiers, in order: `ctrl`, `alt`, `shift`, `win` (input is case-insensitive; duplicates collapse; unknown modifiers → `HOTKEY_INVALID` / `INVALID_SETTING`).
- Display string (settings API, `capture.hotkey`/`settings.capture.hotkey` `display`): `"ctrl + shift + f9"`; parsed back by `ParseHotkey`.
- Capture events now include `win` in `hotkey.modifiers` (Settings and script capture). A bare Win tap is not recordable.
- `MOD_NOREPEAT` is applied to **every** `RegisterHotKey` binding (script and fixed, single key or combo): one physical press is exactly one trigger, on key-**down**. Holding the key does not re-fire, queue a run or flip a start/stop toggle, and the release triggers nothing. Bare-modifier hotkeys (polled, fire on release) and modifier-only chords are unchanged.
- A hotkey-started script starts immediately; it never waits for the trigger's modifiers to be released. Instead the **held-modifier guard** (`executor/modguard*.go`) runs before the first injected event:
  - A dedicated always-on `WH_KEYBOARD_LL` hook keeps a ledger of which sided modifiers are physically down. Every event this app injects carries `dwExtraInfo = 0x53555043` and is ignored by the ledger; any other event (other apps' injected input included) counts as physical.
  - The trigger's modifiers that are physically down at start get one tagged key-up each (a single `SendInput` batch). The hook then swallows that key's physical auto-repeat downs and its eventual release (even after the run ended), so the OS sees it released for the whole run and a script that holds Ctrl itself is not broken when the user lets go. Non-trigger keys, tagged events and the polled bare-modifier keys are never swallowed.
  - Alt/Win: the batch starts with a tagged tap of the unassigned VK `0xE8`, so releasing Alt/Win alone does not open the window menu / Start.
  - The bare-modifier poll reads the physical ledger, not `GetAsyncKeyState`, so the injected key-up is never mistaken for the user releasing a bare-modifier hotkey.
  - If the hook cannot be installed or `SendInput` accepts fewer events than sent, the run ends with `modifier_guard_unavailable` / `modifier_release_failed` and injects nothing.
  - Limit: while the trigger modifier is held (swallowed), another hotkey that needs that same modifier is not delivered until the modifier is released and pressed again.

## Errors (structured `Error{code,message,field,conflicts[]}`)
| When | code | field | conflicts |
|---|---|---|---|
| `editor.save`: combo equals another script's active field | `HOTKEY_CONFLICT` | own field | `[{scriptId,name,field,hotkey}]` (kind absent); `overrideConflicts` may clear them |
| two fields of the same script equal | `HOTKEY_CONFLICT` | the later own field | `[{kind:"self",scriptId,...}]`; override does not resolve it |
| script field equals a fixed hotkey | `HOTKEY_CONFLICT` | own field | `[{kind:"app",field:"global_hotkey"\|"overlay_hotkey"\|"capture_hotkey",hotkey}]`; override does not resolve it |
| `editor.save`: OS refuses a new or changed combo (another app / reserved by Windows) of an enabled script, incl. re-enabling a disabled one | `HOTKEY_REGISTER_FAILED` | own field | none; the new combos are really registered first, nothing is persisted, every previous binding stays live |
| `settings.update`: fixed hotkey equals an active script hotkey | `HOTKEY_CONFLICT` | `global_hotkey`… | `[{scriptId,name,field,hotkey}]` |
| `settings.update`: OS refuses / restore failed | `HOTKEY_REGISTER_FAILED` / `HOTKEY_RESTORE_FAILED` | – | previous binding and persisted value kept |

## Notes
- Disabled scripts still reserve their hotkeys for conflict checks (existing policy); they are never registered with the OS.
- A binding that was already configured and merely failed at startup does not block later saves; it is retried and stays in `hotkey_failures`.
- With global hotkeys inactive nothing is registered, so save-time OS refusals cannot be detected; they surface in `hotkey_failures` on reactivation.
- All hotkey changes (script saves and `settings.update`) go through one transaction: new combos are registered first, the change is persisted while the old registrations are still held, then the old combos are released. Moving or swapping combos between owners never touches the OS. A failure at any step leaves the full previous state live and persisted.
- Only one hotkey transaction can be open: a second `editor.save`/`settings.update` meanwhile fails with `BUSY` (retry).
- Best-effort: another application grabbing a combo within the milliseconds of a save window is reported in `hotkey_failures`, not prevented.
- Win key events: capture swallows a Win key-up only if it swallowed the matching key-down; a Win already held when capture began is left to the OS.

## Startup / reactivation failures
`StateDTO.hotkey_failures?: [{kind:"script"|"app", scriptId?, name?, field, hotkey, display, code:"HOTKEY_REGISTER_FAILED"}]`
arrives in `app state` (`state` event and `state.get`); absent/empty when everything is registered.

## T2 (frontend) must
Render `kind` ("self"/"app") conflicts, `hotkey_failures`, and add catalogue text (`error.*` entries are owned by locale/, not touched here). The recorder itself needs no key handling: capture is host-side.
