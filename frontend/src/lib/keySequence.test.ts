import { describe, expect, it } from 'vitest';
import {
  MAX_KEYS, describeKeyPress, formatStroke, formatSequence, isKnownKey, moveStroke, parseStroke, recordEvent, sequenceOf, toKeyPressPayload, validateSequence,
  type RecordState,
} from './keySequence';

const fold = (names: string[]) => {
  let s: RecordState = { keys: [], mods: [] };
  let stopped = false;
  for (const n of names) {
    if (stopped) break;
    const r = recordEvent(s, n);
    s = { keys: r.keys, mods: r.mods };
    stopped = r.stop;
  }
  return { ...s, stopped };
};

describe('recording', () => {
  it('keeps order and attaches held modifiers to the next key only', () => {
    const r = fold(['ctrl', 'shift', 'a', 'b', 'alt', 'c']);
    expect(r.keys).toEqual([{ key: 'a', mods: ['ctrl', 'shift'] }, { key: 'b', mods: [] }, { key: 'c', mods: ['alt'] }]);
    expect(formatSequence(r.keys)).toBe('ctrl+shift+a → b → alt+c');
  });
  it('Esc stops and is not recorded', () => {
    const r = fold(['a', 'escape', 'b']);
    expect(r.keys.map((k) => k.key)).toEqual(['a']);
    expect(r.stopped).toBe(true);
  });
  it('ignores unsupported host key names', () => {
    expect(recordEvent({ keys: [], mods: [] }, '0xBA')).toMatchObject({ ignored: true, stop: false, keys: [] });
  });
  it('stops at the maximum', () => {
    const r = fold(Array.from({ length: MAX_KEYS + 5 }, () => 'a'));
    expect(r.keys).toHaveLength(MAX_KEYS);
    expect(r.stopped).toBe(true);
  });
});

describe('recording with host-reported modifier flags', () => {
  const run = (events: [string, string[] | null][]) => {
    let s: RecordState = { keys: [], mods: [] };
    for (const [k, f] of events) { const r = recordEvent(s, k, f); s = { keys: r.keys, mods: r.mods }; }
    return s.keys.map((k) => formatStroke(k));
  };
  it('a modifier held across keys applies to each; released between keys applies to none', () => {
    expect(run([['ctrl', ['ctrl']], ['a', ['ctrl']], ['b', ['ctrl']], ['c', []]])).toEqual(['ctrl+a', 'ctrl+b', 'c']);
    expect(run([['shift', ['shift']], ['a', ['shift']], ['shift', ['shift']], ['b', ['shift', 'ctrl']]])).toEqual(['shift+a', 'ctrl+shift+b']);
  });
  it('reported flags beat the fallback state; no flags keeps the pressed-since-last-key fallback', () => {
    expect(run([['a', []], ['ctrl', null], ['b', null], ['c', null]])).toEqual(['a', 'ctrl+b', 'c']);
    expect(run([['ctrl', null], ['x', []]])).toEqual(['x']);
  });
});

describe('typing, reordering', () => {
  it('parses typed strokes', () => {
    expect(parseStroke('Ctrl+Shift+A')).toEqual({ key: 'A', mods: ['ctrl', 'shift'] });
    expect(parseStroke('shift+ctrl+Enter')).toEqual({ key: 'enter', mods: ['ctrl', 'shift'] });
    expect(parseStroke('ctrl++')).toEqual({ key: '+', mods: ['ctrl'] });
    expect(parseStroke('nosuchkey')).toBeNull();
    expect(parseStroke('meta+a')).toBeNull();
    expect(parseStroke('ctrl+ctrl+a')).toBeNull();
    expect(parseStroke('é')).toBeNull();
    expect(isKnownKey(';')).toBe(true);
  });
  it('reorders and ignores out-of-range moves', () => {
    expect(moveStroke(['a', 'b', 'c'], 0, 1)).toEqual(['b', 'a', 'c']);
    expect(moveStroke(['a', 'b', 'c'], 0, -1)).toEqual(['a', 'b', 'c']);
    expect(moveStroke(['a', 'b', 'c'], 2, 1)).toEqual(['a', 'b', 'c']);
  });
});

describe('single-character case (matches Go)', () => {
  it('uppercase keys survive load -> save unchanged, names are lowercased', () => {
    const loaded = { type: 'key_press', keys: [{ key: 'A' }, { key: 'b' }, { key: 'ENTER' }], key_delay_ms: 50 };
    expect(toKeyPressPayload(loaded, sequenceOf(loaded), 50).keys).toEqual([{ key: 'A' }, { key: 'b' }, { key: 'enter' }]);
    expect(toKeyPressPayload({ type: 'key_press', key: 'Q' }, [{ key: 'Q', mods: [] }], 50)).toEqual({ type: 'key_press', key: 'Q' });
  });
  it('a recorded letter keeps whatever case the host reports', () => {
    expect(recordEvent({ keys: [], mods: [] }, 'A', []).keys).toEqual([{ key: 'A', mods: [] }]);
    expect(recordEvent({ keys: [], mods: [] }, 'a', ['shift']).keys).toEqual([{ key: 'a', mods: ['shift'] }]);
  });
});

describe('validation', () => {
  const one = [{ key: 'a' }];
  it('rejects empty, too long, bad delay', () => {
    expect(validateSequence([], 50).keys).toBeTruthy();
    expect(validateSequence(Array.from({ length: MAX_KEYS + 1 }, () => ({ key: 'a' })), 50).keys).toBeTruthy();
    expect(validateSequence(Array.from({ length: MAX_KEYS }, () => ({ key: 'a' })), 50)).toEqual({});
    for (const d of [-1, 5001, 1.5, NaN]) expect(validateSequence(one, d).delay, String(d)).toBeTruthy();
    for (const d of [0, 50, 5000]) expect(validateSequence(one, d)).toEqual({});
  });
});

describe('wire payload (frozen contract, PR #24)', () => {
  it('single plain key stays legacy', () => {
    expect(toKeyPressPayload({ type: 'key_press', keys: [{ key: 'a' }], key_delay_ms: 80 }, [{ key: 'a', mods: [] }], 80)).toEqual({ type: 'key_press', key: 'a' });
  });
  it('multi or modified sequences use keys + key_delay_ms and never an empty key', () => {
    const multi = toKeyPressPayload({ type: 'key_press', key: 'x' }, [{ key: 'a', mods: ['shift', 'ctrl'] }, { key: 'b' }], 80);
    expect(multi).toEqual({ type: 'key_press', keys: [{ key: 'a', mods: ['ctrl', 'shift'] }, { key: 'b' }], key_delay_ms: 80 });
    expect('key' in multi).toBe(false);
    expect(toKeyPressPayload({ type: 'key_press' }, [{ key: 'a', mods: ['ctrl'] }], 50))
      .toEqual({ type: 'key_press', keys: [{ key: 'a', mods: ['ctrl'] }], key_delay_ms: 50 });
  });
  it('loads legacy and multi-key actions; describes like Go', () => {
    expect(sequenceOf({ type: 'key_press', key: '7' })).toEqual([{ key: '7', mods: [] }]);
    const a = { type: 'key_press', keys: [{ key: 'a', mods: ['shift', 'ctrl'] }, { key: 'b' }], key: 'ignored' };
    expect(sequenceOf(a).map((k) => k.key)).toEqual(['a', 'b']);
    expect(describeKeyPress(a)).toBe('Key Press: ctrl+shift+a → b');
    expect(describeKeyPress({ type: 'key_press', key: '7' })).toBe('Key Press: 7');
  });
});

describe('lowercase key display', () => {
  it('formats display in lowercase without touching the stored stroke, and typed input parses in any case', async () => {
    const { formatSequence, parseStroke, toKeyPressPayload } = await import('./keySequence');
    const keys = [{ key: 'Y', mods: [] }, { key: 'Backspace', mods: ['ctrl'] }, { key: 'F5', mods: [] }];
    const before = JSON.stringify(keys);
    expect(formatSequence(keys)).toBe('y → ctrl+backspace → f5');
    expect(JSON.stringify(keys)).toBe(before);
    expect(parseStroke('CTRL+Backspace')).toEqual(parseStroke('ctrl+backspace'));
    expect(toKeyPressPayload({ type: 'key_press' }, keys, 50).keys).toEqual([{ key: 'Y' }, { key: 'backspace', mods: ['ctrl'] }, { key: 'f5' }]);
  });
  it('formatHotkey is lowercase', async () => {
    const { formatHotkey } = await import('./format');
    expect(formatHotkey({ modifiers: ['ctrl', 'alt'], key: 'f5' })).toBe('ctrl + alt + f5');
    expect(formatHotkey({ modifiers: [], key: 'rctrl' })).toBe('rctrl');
  });
});
