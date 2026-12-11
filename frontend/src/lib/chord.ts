import type { Hotkey, HotkeyConflict, Script } from '../api/types';
import type { MsgId } from '../i18n';

// Mirrors hotkey/chord.go: a chord is two or more modifier families and no main key.
const FAMILIES = ['ctrl', 'alt', 'shift', 'win'] as const;
type Family = (typeof FAMILIES)[number];
interface Mod { fam: Family; side: '' | 'l' | 'r' }

export type ChordReason = 'modifier_only_win_disabled' | 'modifier_only_same_family' | 'modifier_only_too_few' | 'modifier_only_unknown_modifier';

export const REASON_MSG: Record<ChordReason, MsgId> = {
  modifier_only_win_disabled: 'hotkey.reasonWinDisabled',
  modifier_only_same_family: 'hotkey.reasonSameFamily',
  modifier_only_too_few: 'hotkey.reasonTooFew',
  modifier_only_unknown_modifier: 'hotkey.reasonUnknown',
};
export const reasonMsg = (reason: string | undefined): MsgId | null => (reason && reason in REASON_MSG ? REASON_MSG[reason as ChordReason] : null);

export function parseMod(name: string): Mod | null {
  const m = /^([lr]?)(ctrl|alt|shift|win)$/.exec(name.trim().toLowerCase());
  return m ? { fam: m[2] as Family, side: m[1] as Mod['side'] } : null;
}

/** An empty key with at least one modifier token; whether it is valid is chordReason's call. */
export const isChord = (h: Hotkey | null | undefined): h is Hotkey => !!h && h.key.trim() === '' && h.modifiers.length > 0;

/** Mirrors allowWinModifierOnly in bridge/format.go; keep the two equal. */
export const ALLOW_WIN_MODIFIER_ONLY = true;

/** Same order of checks as ParseChordMods; Win is rejected while allowWin is false. */
export function chordReason(mods: readonly string[], allowWin = ALLOW_WIN_MODIFIER_ONLY): ChordReason | null {
  const seen = new Set<Family>();
  for (const raw of mods) {
    const m = parseMod(raw);
    if (!m) return 'modifier_only_unknown_modifier';
    if (seen.has(m.fam)) return 'modifier_only_same_family';
    seen.add(m.fam);
  }
  if (seen.size < 2) return 'modifier_only_too_few';
  return seen.has('win') && !allowWin ? 'modifier_only_win_disabled' : null;
}

function chordMods(h: Hotkey | null | undefined): Mod[] | null {
  if (!isChord(h) || chordReason(h.modifiers, true)) return null;
  return h.modifiers.map((m) => parseMod(m)!).sort((a, b) => FAMILIES.indexOf(a.fam) - FAMILIES.indexOf(b.fam));
}

const sideCompat = (a: string, b: string) => !a || !b || a === b;

function containsBare(chord: Mod[], other: Hotkey): boolean {
  const bare = other.modifiers.length === 0 ? parseMod(other.key) : null;
  return !!bare && chord.some((m) => m.fam === bare.fam && sideCompat(m.side, bare.side));
}

/** One gesture could fire both, where plain equality would not say so (hotkey.Overlap). */
export function overlap(a: Hotkey, b: Hotkey): boolean {
  const ca = chordMods(a), cb = chordMods(b);
  if (ca && cb) return ca.length === cb.length && ca.every((m, i) => m.fam === cb[i].fam && sideCompat(m.side, cb[i].side));
  if (ca) return containsBare(ca, b);
  if (cb) return containsBare(cb, a);
  return false;
}

const sameHotkey = (a: Hotkey, b: Hotkey) => [...a.modifiers, a.key].join('+').toLowerCase() === [...b.modifiers, b.key].join('+').toLowerCase();
export const hotkeysConflict = (a: Hotkey, b: Hotkey) => sameHotkey(a, b) || overlap(a, b);
export const overlapsOnly = (a: Hotkey, b: Hotkey) => !sameHotkey(a, b) && overlap(a, b);

const GESTURE: Record<string, Family[]> = { 'ctrl+shift': ['ctrl', 'shift'], 'alt+shift': ['alt', 'shift'] };

/** The OS layout-switch gesture ("Ctrl+Shift") among the active ones whose families this chord equals; null otherwise. Sides do not matter. */
export function layoutSwitchGesture(h: Hotkey | null | undefined, os: readonly string[] | null | undefined): string | null {
  const mods = chordMods(h);
  if (!mods) return null;
  for (const g of os ?? []) {
    const want = GESTURE[g];
    if (want && mods.length === want.length && mods.every((m) => want.includes(m.fam))) return want.map((f) => f[0].toUpperCase() + f.slice(1)).join('+');
  }
  return null;
}

const activeFields = (s: Script) => (s.hotkey_mode === 'separate' ? (['start_hotkey', 'stop_hotkey'] as const) : (['toggle_hotkey'] as const));

/** For a conflict that is an overlap rather than equality: the two differing hotkeys and the field of the partner binding. */
export function overlapOf(script: Script | null | undefined, c: HotkeyConflict): { mine: Hotkey; theirs: Hotkey; field: string } | null {
  if (!script) return null;
  const fields = activeFields(script);
  if (c.kind === 'self') {
    for (const f of fields) {
      const h = script[f];
      if (f !== c.field && h && overlapsOnly(c.hotkey, h)) return { mine: c.hotkey, theirs: h, field: f };
    }
    return null;
  }
  for (const f of fields) {
    const h = script[f];
    if (h && overlapsOnly(h, c.hotkey)) return { mine: h, theirs: c.hotkey, field: c.field };
  }
  return null;
}
