import { describe, expect, it } from 'vitest';
import { describe as describeElement, intersects, isClipped, newInVietnamese, outside, scanLayout } from './layoutScan';

const m = (o: Partial<Parameters<typeof isClipped>[0]>) => ({ scrollWidth: 100, clientWidth: 100, scrollHeight: 20, clientHeight: 20, overflowX: 'hidden', overflowY: 'hidden', ...o });

describe('layoutScan geometry', () => {
  it('detects clipped text only when the box clips', () => {
    expect(isClipped(m({}))).toBe(false);
    expect(isClipped(m({ scrollWidth: 140 }))).toBe(true);
    expect(isClipped(m({ scrollHeight: 30 }))).toBe(true);
    expect(isClipped(m({ scrollWidth: 140, overflowX: 'visible' }))).toBe(false);
    expect(isClipped(m({ scrollWidth: 101 }))).toBe(false);
  });
  it('detects outside and intersecting boxes', () => {
    const o = { left: 0, top: 0, right: 100, bottom: 20 };
    expect(outside({ left: 0, top: 0, right: 101, bottom: 20 }, o)).toBe(false);
    expect(outside({ left: 0, top: 0, right: 130, bottom: 20 }, o)).toBe(true);
    expect(intersects(o, { left: 50, top: 5, right: 150, bottom: 15 })).toBe(true);
    expect(intersects(o, { left: 100, top: 0, right: 150, bottom: 20 })).toBe(false);
  });
  it('counts only violations new in Vietnamese', () => {
    const a = { kind: 'clipped-text', selector: 'p.a', detail: '' } as const;
    const b = { kind: 'clipped-text', selector: 'p.b', detail: '' } as const;
    expect(newInVietnamese([a], [a, b])).toEqual([b]);
  });
  it('distinguishes generic elements so an English clip cannot hide a new Vietnamese one', () => {
    document.body.innerHTML = '<section><p>first</p></section><section><p>second</p></section>';
    const [a, b] = [...document.querySelectorAll('p')].map((el) => ({ kind: 'clipped-text' as const, selector: describeElement(el), detail: '' }));
    expect(a.selector).not.toBe(b.selector);
    expect(newInVietnamese([a], [a, b])).toEqual([b]);
  });
  it('reports every clipping ancestor so a shorter translation cannot appear to add an outer clip', () => {
    document.body.innerHTML = '<div id="outer" style="overflow-x:hidden"><div id="inner" style="overflow-x:hidden"><span>text</span></div></div>';
    for (const id of ['outer', 'inner']) document.getElementById(id)!.getBoundingClientRect = () => new DOMRect(0, 0, 10, 10);
    document.querySelector('span')!.getBoundingClientRect = () => new DOMRect(0, 0, 50, 10);
    const clips = scanLayout(window).filter(v => v.kind === 'text-outside-clip');
    expect(clips.some(v => v.detail.includes('#outer'))).toBe(true);
    expect(clips.some(v => v.detail.includes('#inner'))).toBe(true);
  });
  it('ignores intentionally inert modal background text', () => {
    document.body.innerHTML = '<div inert style="overflow-x:hidden"><span>background text</span></div>';
    document.querySelector('span')!.getBoundingClientRect = () => new DOMRect(0, 0, 50, 10);
    expect(scanLayout(window)).toEqual([]);
  });
  it('detects increased same-key overflow, including save reasons and update errors', () => {
    const finding=(selector:string,scroll:number,client:number)=>({kind:'clipped-text' as const,selector,detail:'',overflow:{x:scroll-client,y:0}});
    const en=[finding('span.save-reason',524,479),finding('span.upd-status.upd-err',230,200)];
    const vi=[finding('span.save-reason',552,485),finding('span.upd-status.upd-err',255,200)];
    expect(newInVietnamese(en,vi)).toEqual(vi);
    expect(newInVietnamese(en,[finding('span.save-reason',525,479)])).toEqual([]);
    expect(newInVietnamese(en,[finding('span.save-reason',526,479)])).toHaveLength(1);
    expect(newInVietnamese([{...en[0],overflow:{x:0,y:3}}],[{...en[0],overflow:{x:0,y:5}}])).toHaveLength(1);
  });
  it('runs on a document without throwing', () => {
    document.body.innerHTML = '<button aria-label="Go">Go</button><p>text</p>';
    expect(Array.isArray(scanLayout(window))).toBe(true);
  });
});
