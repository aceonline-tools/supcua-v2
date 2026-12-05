import { describe, expect, it } from 'vitest';
import { OVERLAY_DEFAULTS, cleanOverlayText, validateOverlayStyle, clampOverlayStyle } from './overlayStyle';
import { previewLayout, previewLook } from './overlayPreview';

const st = (p: Partial<typeof OVERLAY_DEFAULTS> = {}) => ({ ...OVERLAY_DEFAULTS, ...p });

describe('previewLook mirrors the native overlay', () => {
  it('defaults reproduce today: IDLE gray, RUN: name green, background #404040', () => {
    expect(previewLook(st(), 'idle', 'x')).toEqual({ text: 'IDLE', colour: '#808080', background: '#404040', progress: '', glyph: 'idle' });
    expect(previewLook(st(), 'running', 'my_script')).toEqual({ text: 'RUN: my_script', colour: '#00FF00', background: '#404040', progress: '', glyph: '' });
    expect(previewLook(st(), 'disabled', 'x').text).toBe('DISABLE');
  });
  it('per-state colours beat the global ones, which beat the status colours', () => {
    const s = st({ text_color: '#112233', background: '#101010', run_text_color: '#AA0000', run_background: '#00AA00', idle_background: '#0000AA' });
    expect(previewLook(s, 'running', 'n')).toMatchObject({ colour: '#AA0000', background: '#00AA00' });
    expect(previewLook(s, 'idle', 'n')).toMatchObject({ colour: '#112233', background: '#0000AA' });
    expect(previewLook(s, 'disabled', 'n')).toMatchObject({ colour: '#112233', background: '#101010' });
  });
  it('the name toggle drops the name', () => {
    expect(previewLook(st({ run_show_name: false, run_text: 'GO' }), 'running', 'my_script').text).toBe('GO');
  });
  it('disabled has its own text and colours and falls back to global then status', () => {
    expect(previewLook(st({ disabled_text: 'OFF', disabled_text_color: '#AA0000', disabled_background: '#010101' }), 'disabled', 'n'))
      .toMatchObject({ text: 'OFF', colour: '#AA0000', background: '#010101', glyph: 'disabled' });
    expect(previewLook(st({ disabled_text: '' }), 'disabled', 'n')).toMatchObject({ text: '', colour: '#FF0000' });
  });
  it('idle and disabled reserve the icon zone like the ring', () => {
    expect(previewLayout(136, 32, '', 0, 'idle')).toMatchObject({ d: 24, textLeft: 34, textRight: 130, pctWidth: 0 });
    expect(previewLayout(136, 32, '', 0, 'disabled').d).toBe(24);
  });
  it('progress only applies to running', () => {
    expect(previewLook(st({ run_progress: 'ring' }), 'idle', 'n').progress).toBe('');
    expect(previewLook(st({ run_progress: 'ring' }), 'running', 'n').progress).toBe('ring');
  });
});

describe('previewLayout mirrors layoutOverlay (Go ui/overlay_indicator_test.go vectors)', () => {
  it('no indicator keeps the whole window as the text box', () => {
    expect(previewLayout(136, 32, '', 0)).toMatchObject({ d: 0, textLeft: 0, textRight: 136 });
  });
  it('ring reserves a 24px zone on the left', () => {
    expect(previewLayout(136, 32, 'ring', 0)).toMatchObject({ d: 24, cx: 18, cy: 16, textLeft: 34, textRight: 130 });
  });
  it('percent also reserves the right zone', () => {
    expect(previewLayout(136, 32, 'percent', 34)).toMatchObject({ textLeft: 34, textRight: 92, pctWidth: 34 });
  });
  it('a too-short overlay drops the indicator', () => {
    expect(previewLayout(136, 24, 'ring', 0).d).toBe(16);
    expect(previewLayout(136, 10, 'ring', 0).d).toBe(0);
  });
});

describe('overlay text and colour validation', () => {
  it('cleans text like the backend', () => {
    expect(cleanOverlayText('  ')).toBe('');
    expect(cleanOverlayText('a\u0000b\n')).toBe('ab');
    expect([...cleanOverlayText('x'.repeat(40))]).toHaveLength(24);
  });
  it('rejects a malformed per-state colour or progress mode', () => {
    expect(validateOverlayStyle(st({ run_background: 'red' }))).toBe('run_background');
    expect(validateOverlayStyle(st({ idle_text_color: '#12' }))).toBe('idle_text_color');
    expect(validateOverlayStyle(st({ run_progress: 'bar' as never }))).toBe('run_progress');
    expect(validateOverlayStyle(st({ run_text: 'x'.repeat(25) }))).toBe('run_text');
    expect(validateOverlayStyle(st({ run_background: '#AABBCC', run_progress: 'percent' }))).toBe('');
  });
  it('clamps like the backend: blank text back to default, colours upper-cased', () => {
    expect(clampOverlayStyle(st({ run_text: ' ', idle_background: '#aabbcc' }))).toMatchObject({ run_text: '', idle_background: '#AABBCC' });
  });
});

describe('native font approximation', () => {
  it('reserves the System font width of "100%"', async () => {
    const m = await import('./overlayPreview');
    expect(m.NATIVE_PCT_WIDTH).toBe(39);
    expect(m.NATIVE_FONT_CSS).toContain('700 13px');
  });
});

describe('an empty text field shows no text', () => {
  it('cleanOverlayText keeps empty and blank as empty', () => {
    expect(cleanOverlayText('')).toBe('');
    expect(cleanOverlayText('  ')).toBe('');
    expect(cleanOverlayText(' WAIT ')).toBe('WAIT');
  });
  it('clampOverlayStyle and the preview keep empty text empty, never-set keeps the default', () => {
    const e = clampOverlayStyle(st({ idle_text: '', run_text: '', run_show_name: false }));
    expect(e).toMatchObject({ idle_text: '', run_text: '' });
    expect(previewLook(e, 'idle', 'x').text).toBe('');
    expect(previewLook(e, 'running', 'x').text).toBe('');
    expect(previewLook({ ...e, run_show_name: true }, 'running', 'x').text).toBe('x');
    expect(previewLook(clampOverlayStyle(st()), 'idle', 'x').text).toBe('IDLE');
  });
});
