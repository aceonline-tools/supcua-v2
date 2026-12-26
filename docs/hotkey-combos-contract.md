# Hotkey combo contract (backend ↔ frontend)

Storage is unchanged: `{"modifiers": [...], "key": "..."}`. Legacy records (missing/null/empty
`modifiers`, single key) load and register as before.

- Canonical modifiers, in order: `ctrl`, `alt`, `shift`, `win` (input is case-insensitive; duplicates collapse; unknown modifiers → `HOTKEY_INVALID` / `INVALID_SETTING`).
- Display string (settings API, `capture.hotkey`/`settings.capture.hotkey` `display`): `"ctrl + shift + f9"`; parsed back by `ParseHotkey`.
- Capture events now include `win` in `hotkey.modifiers` (Settings and script capture). A bare Win tap is not recordable.
- `MOD_NOREPEAT` is always applied (combos and single keys). Both also go through the listener's press gate (`hotkey/pressgate.go`, keyed on the main key): one physical press is one trigger, repeats are dropped, a release plus re-press under the same modifier hold fires again.

## Start and injection
A combo starts its script on the **key-down** of its main key, with the modifiers still held; nothing waits for their release. The run's input is neutralised at injection time (`executor/modneutral.go`): each key-down, modifier key-up and mouse-button-down is sent as ONE `SendInput` batch `[lift held trigger modifiers, input, put the same sides back]`, so the script's `a` arrives as `a` (not Ctrl+A) while the user's next Ctrl+key still finds Ctrl down. The lift lasts one event, never a whole stroke. A `SendInput` that inserts fewer events than sent is logged and the script continues, as on the plain path; only an unknown key name fails the action.
- Script modifiers: the script's own modifier presses and releases are batched too, with every held trigger family the script does not hold itself lifted, so a script Shift+A under a held Ctrl never has Shift change while Ctrl is down (no Ctrl+Shift layout switch), and a script Ctrl+A under a held Ctrl+Shift never has Ctrl go down with Shift down. A dummy key tap (VK 0xE8) wraps the batch whenever Alt/Win is lifted or the script holds or changes a modifier, so no modifier-only gesture (menu bar, Start menu, layout switch) completes.
- A trigger modifier the script itself presses is delivered; the script's release of it is skipped while the user still holds that key.
- `lock_keyboard` in a combo run: the keys down when the lock starts (the trigger keys, sided VKs) are armed, and the lock hook lets the FIRST physical key-up of each through; every other physical event stays swallowed (the right-Ctrl emergency toggle runs first). The set is cleared at unlock. So neither the trigger modifier nor the main key stays logically down, and the next real press of the combo is accepted. Locks in other runs swallow exactly as before. The injected test keys cannot prove this path (injected events bypass the hook's physical branch); it is covered by unit tests only.
- Modifier-only hotkeys fire on release and keep the old wait (`modifiers_held` after 3 s); a run with no trigger modifiers (single key, UI/tray) injects exactly as before.
- Accepted limit: a script that types its own trigger key (Ctrl+R types `r`) may start again if the user keeps holding that key past the keyboard repeat delay; a quick tap does not.
- Accepted limit: a script that itself holds a trigger modifier may lose it for later keys if the user releases their own modifier mid-run.
- Residual: if the user physically releases a trigger modifier in the microseconds between the held probe and the batch, the batch puts it back down; it clears on the user's next press and release of that key.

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
