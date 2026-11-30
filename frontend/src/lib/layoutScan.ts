// Geometry scan for clipped text and unreachable controls (i18n contract 7.3). Browser-side: the
// Playwright harness injects/imports it and reports the violations; the pure helpers are unit-tested.

export interface Box {
  left: number;
  top: number;
  right: number;
  bottom: number;
}
export interface Violation {
  kind: 'clipped-text' | 'text-outside-clip' | 'diacritic-clip' | 'unreachable' | 'covered' | 'zero-size' | 'page-scroll-x';
  selector: string;
  detail: string;
  overflow?: { x: number; y: number };
  text?: string;
  tooltip?: string | null;
  clipBox?: Box;
  textBox?: Box;
  coveredBy?: { selector: string; text: string } | null;
  scanTarget?: string;
}
export interface Metrics {
  scrollWidth: number;
  clientWidth: number;
  scrollHeight: number;
  clientHeight: number;
  overflowX: string;
  overflowY: string;
}

const CLIPPING = new Set(['hidden', 'clip']);
export const DIACRITIC_SAMPLE = 'Tiếng Việt ệ ỹ ặ Ữ Ộ';

/** Text is clipped when a hidden/clipping box is smaller than its content (1px tolerance for rounding). */
export function isClipped(m: Metrics, tolerance = 1): boolean {
  return (CLIPPING.has(m.overflowX) && m.scrollWidth > m.clientWidth + tolerance) || (CLIPPING.has(m.overflowY) && m.scrollHeight > m.clientHeight + tolerance);
}

export function outside(inner: Box, outer: Box, tolerance = 1): boolean {
  return inner.left < outer.left - tolerance || inner.top < outer.top - tolerance || inner.right > outer.right + tolerance || inner.bottom > outer.bottom + tolerance;
}

export function intersects(a: Box, b: Box): boolean {
  return a.left < b.right && a.right > b.left && a.top < b.bottom && a.bottom > b.top;
}

export function describe(el: Element, indices?: Map<Element, number>): string {
  const id = el.id ? `#${el.id}` : '';
  const cls = typeof el.className === 'string' && el.className ? `.${el.className.trim().split(/\s+/).slice(0, 2).join('.')}` : '';
  const label = el.getAttribute('aria-label');
  const index = indices?.get(el) ?? Array.from(el.ownerDocument.querySelectorAll('*')).indexOf(el);
  return `${el.tagName.toLowerCase()}${id}${cls}${label ? `[aria-label="${label}"]` : ''}[element-index=${index}]`;
}

const CONTROLS = 'button, a[href], input, select, textarea, [role=button], [role=tab], [role=switch], [role=radio], [role=combobox], [tabindex]:not([tabindex="-1"])';

const box = (r: DOMRect): Box => ({ left: r.left, top: r.top, right: r.right, bottom: r.bottom });

/** Scrolls every scrollable ancestor chain to the element, so reachability is judged after scrolling. */
function reachable(el: Element, win: Window): { ok: boolean; why: string; coveredBy?: Violation['coveredBy'] } {
  (el as HTMLElement).scrollIntoView?.({ block: 'center', inline: 'center' });
  const r = el.getBoundingClientRect();
  if (r.width === 0 || r.height === 0) return { ok: false, why: 'zero-size' };
  const c = { x: r.left + r.width / 2, y: r.top + r.height / 2 };
  if (c.x < 0 || c.y < 0 || c.x > win.innerWidth || c.y > win.innerHeight) return { ok: false, why: 'unreachable' };
  const top = win.document.elementFromPoint(c.x, c.y);
  if (!top || (top !== el && !el.contains(top) && !top.contains(el))) return { ok: false, why: 'covered', coveredBy: top ? { selector: describe(top), text: top.textContent?.trim().slice(0, 180) ?? '' } : null };
  return { ok: true, why: '' };
}

/**
 * Scans the current document. Run it per route, per language, per viewport; compare the English
 * result with the Vietnamese one and count only the violations that appear in Vietnamese.
 */
export function scanLayout(win: Window = window): Violation[] {
  const doc = win.document;
  const out: Violation[] = [];
  const indices = new Map<Element, number>(Array.from(doc.querySelectorAll('*')).map((el, index) => [el, index]));
  const label = (el: Element) => describe(el, indices);
  const root = doc.scrollingElement;
  if (root && root.scrollWidth > win.innerWidth + 1) out.push({ kind: 'page-scroll-x', selector: 'document', detail: `${root.scrollWidth} > ${win.innerWidth}`, overflow: { x: root.scrollWidth-win.innerWidth, y: 0 } });

  for (const el of Array.from(doc.body.querySelectorAll<HTMLElement>('*'))) {
    if (el.closest('[inert],[hidden]') || el.hasAttribute('data-ellipsis') || !el.childNodes.length) continue;
    const hasText = Array.from(el.childNodes).some((n) => n.nodeType === 3 && /\S/.test(n.textContent ?? ''));
    if (!hasText) continue;
    const cs = win.getComputedStyle(el);
    const m: Metrics = { scrollWidth: el.scrollWidth, clientWidth: el.clientWidth, scrollHeight: el.scrollHeight, clientHeight: el.clientHeight, overflowX: cs.overflowX, overflowY: cs.overflowY };
    const evidence = { text: el.textContent?.trim(), tooltip: el.closest('[title]')?.getAttribute('title') ?? null };
    if (isClipped(m)) out.push({ kind: 'clipped-text', selector: label(el), detail: `${m.scrollWidth}x${m.scrollHeight} in ${m.clientWidth}x${m.clientHeight}`, ...evidence, overflow: { x: CLIPPING.has(m.overflowX) ? Math.max(0,m.scrollWidth-m.clientWidth) : 0, y: CLIPPING.has(m.overflowY) ? Math.max(0,m.scrollHeight-m.clientHeight) : 0 } });
    const range = doc.createRange();
    range.selectNodeContents(el);
    const tr = range.getBoundingClientRect?.() ?? el.getBoundingClientRect();
    for (let p: HTMLElement | null = el; p; p = p.parentElement) {
      const pcs = win.getComputedStyle(p);
      if (!CLIPPING.has(pcs.overflowX) && !CLIPPING.has(pcs.overflowY)) continue;
      if (tr.width > 0 && outside(box(tr), box(p.getBoundingClientRect()), 1.5)) {
        out.push({ kind: 'text-outside-clip', selector: label(el), detail: `clipped by ${label(p)}`, ...evidence, textBox: box(tr), clipBox: box(p.getBoundingClientRect()), overflow: edgeOverflow(box(tr),box(p.getBoundingClientRect())) });
        // Report every clipping ancestor: first-ancestor changes between languages
        // must not conceal the same outer clip in the English baseline.
      }
    }
    if (CLIPPING.has(cs.overflowY) || CLIPPING.has(cs.overflow)) {
      const lh = parseFloat(cs.lineHeight);
      const fs = parseFloat(cs.fontSize);
      if (Number.isFinite(lh) && Number.isFinite(fs) && lh < fs * 1.3 && /[À-ỹ]/.test(el.textContent ?? '')) {
        out.push({ kind: 'diacritic-clip', selector: label(el), detail: `line-height ${lh}px < 1.3 x ${fs}px with overflow clipping` });
      }
    }
  }
  for (const el of Array.from(doc.body.querySelectorAll<HTMLElement>(CONTROLS))) {
    if ((el as HTMLButtonElement).disabled || el.closest('[inert],[hidden]')) continue;
    const r = reachable(el, win);
    if (!r.ok) out.push({ kind: r.why as Violation['kind'], selector: label(el), detail: r.why, text: el.textContent?.trim() || el.getAttribute('aria-label') || '', coveredBy: r.coveredBy });
  }
  return out;
}

/** Pixel overflow on each axis, independent of which edge is cut. */
export function edgeOverflow(inner: Box, outer: Box): { x: number; y: number } {
  return { x: Math.max(0, outer.left-inner.left, inner.right-outer.right), y: Math.max(0, outer.top-inner.top, inner.bottom-outer.bottom) };
}

export function violationKey(v: Violation): string {
  const normal = (s: string) => s.replace(/\[aria-label="[^"]*"\]/g, '[aria-label]');
  return `${v.scanTarget ?? 'initial'}|${v.kind}|${normal(v.selector)}|${v.kind === 'text-outside-clip' ? normal(v.detail) : ''}`;
}

/** Same-key Vietnamese overflow is a regression when either axis grows by more than 1px. */
export function newInVietnamese(en: Violation[], vi: Violation[]): Violation[] {
  const baseline = new Map<string, { x: number; y: number }>();
  for (const v of en) {
    const key=violationKey(v), previous=baseline.get(key), amount=v.overflow ?? { x:0,y:0 };
    baseline.set(key, {x:Math.max(previous?.x ?? 0,amount.x),y:Math.max(previous?.y ?? 0,amount.y)});
  }
  return vi.filter(v => {
    const old=baseline.get(violationKey(v)), amount=v.overflow ?? {x:0,y:0};
    return !old || amount.x>old.x+1 || amount.y>old.y+1;
  });
}
