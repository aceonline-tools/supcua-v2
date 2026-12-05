import type { OverlayStyleDTO } from '../api/types';

export type PreviewState = 'idle' | 'running' | 'disabled';

// Mirrors ui/overlay_present.go (status colours) and ui/overlay_indicator.go (layout).
export const STATUS_COLOURS: Record<PreviewState, string> = { idle: '#808080', running: '#00FF00', disabled: '#FF0000' };
const PAD = 6;
const GAP = 4;

export interface PreviewLook { text: string; colour: string; background: string; progress: '' | 'ring' | 'percent'; glyph: '' | 'idle' | 'disabled'; }

/** The text, colours and indicator the native overlay would use for a state; mirrors presentWith. */
export function previewLook(st: OverlayStyleDTO, state: PreviewState, scriptName: string): PreviewLook {
  if (state === 'disabled') return { text: st.disabled_text, colour: st.disabled_text_color || st.text_color || STATUS_COLOURS.disabled, background: st.disabled_background || st.background, progress: '', glyph: 'disabled' };
  if (state === 'running') {
    return {
      text: st.run_show_name && scriptName !== '' ? (st.run_text === '' ? scriptName : `${st.run_text}: ${scriptName}`) : st.run_text,
      colour: st.run_text_color || st.text_color || STATUS_COLOURS.running,
      background: st.run_background || st.background, progress: st.run_progress, glyph: '',
    };
  }
  return { text: st.idle_text, colour: st.idle_text_color || st.text_color || STATUS_COLOURS.idle, background: st.idle_background || st.background, progress: '', glyph: 'idle' };
}

export interface PreviewLayout { d: number; cx: number; cy: number; textLeft: number; textRight: number; pctWidth: number; }

/** Mirrors layoutOverlay: with no indicator the text box is the whole window. */
export function previewLayout(w: number, h: number, progress: '' | 'ring' | 'percent', pctWidth: number, glyph: '' | 'idle' | 'disabled' = ''): PreviewLayout {
  const none = { d: 0, cx: 0, cy: 0, textLeft: 0, textRight: w, pctWidth: 0 };
  const d = Math.min(h - 8, 24);
  if ((progress === '' && glyph === '') || d < 8) return none;
  let right = w - PAD;
  const pct = glyph === '' && progress === 'percent' ? pctWidth : 0;
  if (pct > 0) right = w - PAD - pct - GAP;
  const left = PAD + d + GAP;
  return { d, cx: PAD + d / 2, cy: h / 2, textLeft: left, textRight: Math.max(right, left), pctWidth: pct };
}

/**
 * The native overlay never selects a font, so GDI draws with the memory DC's default: the stock
 * SYSTEM_FONT ("System", bold, 16 px cell, 8 px digits at 96 DPI). A browser cannot load that raster
 * font, so the preview approximates it with a bold 13 px sans stack, and reserves the width of "100%"
 * from the System font's metrics (3 digits x 8 px + the 15 px bold percent sign) like the native
 * GetTextExtentPoint32 measurement does.
 */
export const NATIVE_FONT_CSS = "700 13px/1 'MS Shell Dlg 2', 'Microsoft Sans Serif', Tahoma, Arial, sans-serif";
export const NATIVE_PCT_WIDTH = 3 * 8 + 15;
