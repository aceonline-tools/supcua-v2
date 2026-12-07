import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { createClient } from '../api/client';
import { MockBackend } from '../api/mock';
import type { AppStore } from '../lib/store.svelte';
import { decisions, editorStore } from '../lib/test-editor';
import EditorScreen from './EditorScreen.svelte';
import { t } from '../i18n';
import css from '../app.css?inline';
import editorCss from '../editor-a.css?inline';

let mock: MockBackend;
let store: AppStore;
let host: HTMLElement;

const count = (m: string) => mock.calls.filter((c) => c.method === m).length;
const settle = async () => { for (let i = 0; i < 6; i++) await Promise.resolve(); flushSync(); };
const types = () => store.editor.script!.actions.map((a) => a.type);
const rows = () => Array.from(host.querySelectorAll<HTMLElement>('.action-row'));
const ev = (type: string, x: number, y: number, pointerId = 1) => new PointerEvent(type, { bubbles: true, clientX: x, clientY: y, button: 0, pointerId });
let app: ReturnType<typeof mount>;
const rowBtn = (i: number, label: string) => rows()[i].querySelector<HTMLButtonElement>(`.ea-btns button[aria-label="${label}"]`)!;

beforeEach(async () => {
  host = document.createElement('div');
  document.body.replaceChildren(host);
  mock = new MockBackend();
  store = await editorStore(mock, 's3');
  app = mount(EditorScreen, { target: host, props: { store } });
  flushSync();
  const list = host.querySelector<HTMLElement>('.list')!;
  list.getBoundingClientRect = () => ({ top: 0, bottom: rows().length * 24, left: 0, right: 300, width: 300, height: rows().length * 24, x: 0, y: 0, toJSON() {} });
  rows().forEach((r, i) => { r.getBoundingClientRect = () => ({ top: i * 24, bottom: i * 24 + 24, left: 0, right: 300, width: 300, height: 24, x: 0, y: i * 24, toJSON() {} }); });
});

describe('drag reorder', () => {
  it('a completed drag reorders once through the existing path and persists the new order', async () => {
    const before = types();
    const describes = count('editor.describeActions');
    host.querySelectorAll<HTMLElement>('.grip')[0].dispatchEvent(ev('pointerdown', 5, 12));
    flushSync();
    window.dispatchEvent(ev('pointermove', 50, 24 * 3 + 2));
    flushSync();
    expect(host.querySelector('.drop-line')).not.toBeNull();
    window.dispatchEvent(ev('pointerup', 50, 24 * 3 + 2));
    await settle();
    expect(host.querySelector('.drop-line')).toBeNull();
    expect(count('editor.describeActions') - describes).toBe(1);
    const expected = [...before.slice(1, 3), before[0], ...before.slice(3)];
    expect(types()).toEqual(expected);
    expect(store.editor.selected).toBe(2);
    await store.editor.guard();
    expect(decisions(mock).at(-1)).toBe('saved');
    expect(count('editor.save')).toBe(1);
    const saved = mock.calls.find((c) => c.method === 'editor.save')!.params as { script: { actions: { type: string }[] } };
    expect(saved.script.actions.map((a) => a.type)).toEqual(expected);
  });

  it('dropping onto itself changes nothing and does not save', async () => {
    const before = types();
    const describes = count('editor.describeActions');
    host.querySelectorAll<HTMLElement>('.grip')[1].dispatchEvent(ev('pointerdown', 5, 30));
    window.dispatchEvent(ev('pointermove', 50, 36));
    flushSync();
    expect(host.querySelector('.drop-line')).toBeNull();
    window.dispatchEvent(ev('pointerup', 50, 36));
    await settle();
    expect(types()).toEqual(before);
    expect(count('editor.describeActions')).toBe(describes);
    await store.editor.guard();
    expect(count('editor.save')).toBe(0);
  });

  it('Esc cancels the drag', async () => {
    const before = types();
    host.querySelectorAll<HTMLElement>('.grip')[0].dispatchEvent(ev('pointerdown', 5, 12));
    window.dispatchEvent(ev('pointermove', 50, 70));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    window.dispatchEvent(ev('pointerup', 50, 70));
    await settle();
    expect(types()).toEqual(before);
    expect(host.querySelector('.drop-line')).toBeNull();
    await store.editor.guard();
    expect(count('editor.save')).toBe(0);
  });

  it('dropping outside the list cancels', async () => {
    const before = types();
    host.querySelectorAll<HTMLElement>('.grip')[0].dispatchEvent(ev('pointerdown', 5, 12));
    window.dispatchEvent(ev('pointermove', 50, 70));
    window.dispatchEvent(ev('pointerup', 900, 70));
    await settle();
    expect(types()).toEqual(before);
    await store.editor.guard();
    expect(count('editor.save')).toBe(0);
  });

  it('Up/Down buttons still work', async () => {
    const before = types();
    rows()[1].click();
    flushSync();
    host.querySelector<HTMLButtonElement>('.action-row.selected button[aria-label="Up"]')!.click();
    await settle();
    expect(types().slice(0, 2)).toEqual([before[1], before[0]]);
  });

  it('window blur cancels the drag with no change and no save', async () => {
    const before = types();
    host.querySelectorAll<HTMLElement>('.grip')[0].dispatchEvent(ev('pointerdown', 5, 12));
    window.dispatchEvent(ev('pointermove', 50, 24 * 3 + 2));
    window.dispatchEvent(new Event('blur'));
    window.dispatchEvent(ev('pointerup', 50, 24 * 3 + 2));
    await settle();
    expect(types()).toEqual(before);
    expect(host.querySelector('.drop-line')).toBeNull();
    await store.editor.guard();
    expect(count('editor.save')).toBe(0);
  });

  it('hidden visibility and lost pointer capture cancel the drag', async () => {
    const before = types();
    const grip = host.querySelectorAll<HTMLElement>('.grip')[0];
    grip.dispatchEvent(ev('pointerdown', 5, 12));
    grip.dispatchEvent(new Event('lostpointercapture'));
    window.dispatchEvent(ev('pointerup', 50, 24 * 3 + 2));
    await settle();
    expect(types()).toEqual(before);
    grip.dispatchEvent(ev('pointerdown', 5, 12));
    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden');
    document.dispatchEvent(new Event('visibilitychange'));
    window.dispatchEvent(ev('pointerup', 50, 24 * 3 + 2));
    await settle();
    expect(types()).toEqual(before);
    vi.restoreAllMocks();
  });

  it('unmounting during a drag removes listeners and later pointerup mutates nothing', async () => {
    const before = types();
    const removed = vi.spyOn(window, 'removeEventListener');
    host.querySelectorAll<HTMLElement>('.grip')[0].dispatchEvent(ev('pointerdown', 5, 12));
    window.dispatchEvent(ev('pointermove', 50, 24 * 3 + 2));
    await unmount(app);
    for (const t of ['pointermove', 'pointerup', 'pointercancel', 'blur']) expect(removed).toHaveBeenCalledWith(t, expect.any(Function));
    const describes = count('editor.describeActions');
    window.dispatchEvent(ev('pointerup', 50, 24 * 3 + 2));
    await settle();
    expect(types()).toEqual(before);
    expect(count('editor.describeActions')).toBe(describes);
    removed.mockRestore();
  });

  it('closing the editor during a drag cancels it', async () => {
    host.querySelectorAll<HTMLElement>('.grip')[0].dispatchEvent(ev('pointerdown', 5, 12));
    await store.editor.guard();
    flushSync();
    window.dispatchEvent(ev('pointerup', 50, 24 * 3 + 2));
    await settle();
    expect(count('editor.save')).toBe(0);
  });

  it('ignores move/up from other pointers', async () => {
    const before = types();
    host.querySelectorAll<HTMLElement>('.grip')[0].dispatchEvent(ev('pointerdown', 5, 12, 1));
    window.dispatchEvent(ev('pointermove', 50, 24 * 3 + 2, 2));
    flushSync();
    expect(host.querySelector('.drop-line')).toBeNull();
    window.dispatchEvent(ev('pointerup', 50, 24 * 3 + 2, 2));
    await settle();
    expect(types()).toEqual(before);
    window.dispatchEvent(ev('pointerup', 50, 12, 1));
    await settle();
    expect(types()).toEqual(before);
  });

  it('pointerup recomputes the gap from its own coordinates', async () => {
    const before = types();
    host.querySelectorAll<HTMLElement>('.grip')[0].dispatchEvent(ev('pointerdown', 5, 12));
    window.dispatchEvent(ev('pointermove', 50, 24 * 2 + 2));
    window.dispatchEvent(ev('pointerup', 50, 24 * 5 + 2));
    await settle();
    expect(types()).toEqual([...before.slice(1, 5), before[0], ...before.slice(5)]);
  });

  const marker = () => host.querySelector('.ea-insert')?.textContent?.trim() ?? '';

  it('the insert marker follows selection, move, insert, delete and drag-drop', async () => {
    const ed = store.editor;
    expect(marker()).toBe(`Insert at end`);
    rows()[2].click();
    flushSync();
    expect(marker()).toBe('Insert after 3');
    rowBtn(2, 'Down').click();
    await settle();
    expect(ed.insertAt).toBe(4);
    expect(marker()).toBe('Insert after 4');
    await ed.addSimple('mouse_left_click');
    await settle();
    expect(marker()).toBe(`Insert after ${ed.selected + 1}`);
    await ed.deleteSelected();
    await settle();
    expect(marker()).toBe(`Insert after ${ed.selected + 1}`);
    host.querySelectorAll<HTMLElement>('.grip')[0].dispatchEvent(ev('pointerdown', 5, 12));
    window.dispatchEvent(ev('pointermove', 50, 28 * 3 + 2));
    window.dispatchEvent(ev('pointerup', 50, 28 * 3 + 2));
    await settle();
    expect(marker()).toBe(`Insert after ${ed.insertAt}`);
  });

  it('the drop line shows during a drag and goes away after cancel', async () => {
    host.querySelectorAll<HTMLElement>('.grip')[0].dispatchEvent(ev('pointerdown', 5, 12));
    window.dispatchEvent(ev('pointermove', 50, 28 * 3 + 2));
    flushSync();
    expect(host.querySelector('.drop-line')).not.toBeNull();
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await settle();
    expect(host.querySelector('.drop-line')).toBeNull();
    expect(marker()).not.toBe('');
  });

  it('an empty list says where to add and the marker reads "Insert at end"', async () => {
    await unmount(app);
    await store.editor.guard();
    store = await editorStore(mock, null);
    host.replaceChildren();
    app = mount(EditorScreen, { target: host, props: { store } });
    flushSync();
    expect(marker()).toBe('Insert at end');
    expect(host.querySelector('.ea-empty')?.textContent).toContain('No actions yet');
  });

  it('an empty list keeps one row of height so the empty hint is visible', async () => {
    expect(css).toContain('.drop-line');
    expect(editorCss).toMatch(/\.ea \.list\{[^}]*min-height:var\(--ea-row\)/);
    await unmount(app);
    await store.editor.guard();
    store = await editorStore(mock, null);
    host.replaceChildren();
    app = mount(EditorScreen, { target: host, props: { store } });
    flushSync();
    expect(host.querySelector('.list')!.classList.contains('empty')).toBe(true);
    expect(rows()).toHaveLength(0);
  });

  it('row actions are always rendered and never hidden by CSS (no hover-only controls)', () => {
    for (let i = 0; i < rows().length; i++) for (const l of ['Up', 'Down', 'Delete']) expect(rowBtn(i, l), `${i}/${l}`).not.toBeNull();
    expect(rowBtn(0, 'Up').disabled).toBe(true);
    expect(rowBtn(rows().length - 1, 'Down').disabled).toBe(true);
    expect(editorCss).not.toMatch(/\.ea-btns[^{}]*\{[^}]*(visibility:hidden|display:none)/);
    expect(editorCss).not.toMatch(/\.ea-btns[^{}]*\{[^}]*opacity:0[;}]/);
  });

  it('Delete, Alt+Up and Alt+Down act on the selected row from the keyboard', async () => {
    rows()[2].click();
    flushSync();
    const before = types();
    rows()[2].dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowUp', altKey: true, bubbles: true }));
    await settle();
    expect(types().slice(1, 3)).toEqual([before[2], before[1]]);
    rows()[1].dispatchEvent(new KeyboardEvent('keydown', { key: 'Delete', bubbles: true }));
    await settle();
    expect(types()).toHaveLength(before.length - 1);
  });
});

describe('list-first editing', () => {
  const click = async (el: Element) => { (el as HTMLElement).click(); await settle(); };
  const menuBtn = (id: string) => host.querySelector<HTMLButtonElement>(`.ea-menubtn[data-menu="${id}"]`)!;
  const item = (label: string) => Array.from(host.querySelectorAll<HTMLElement>('.ea-menu [role=menuitem]')).find((b) => b.textContent!.trim() === label)!;

  it('the Mouse menu reads by button: Move alone, then left|right pairs, then Save|Go to saved', async () => {
    await click(menuBtn('mouse'));
    const btns = Array.from(host.querySelectorAll<HTMLElement>('.ea-menu [role=menuitem]'));
    const names = btns.map((b) => b.textContent!.trim());
    expect(names.length).toBe(11);
    expect(host.querySelector('.ea-menu')!.classList.contains('two')).toBe(true);
    expect(btns.map((b) => b.classList.contains('wide'))).toEqual([true, ...Array(10).fill(false)]);
    const rows = [[names[0]], ...[1, 3, 5, 7, 9].map((i) => [names[i], names[i + 1]])];
    expect(rows.map((r) => r.length)).toEqual([1, 2, 2, 2, 2, 2]);
    expect(rows.slice(1, 5).map(([l, r]) => [/left|trái/i.test(l), /right|phải/i.test(r)])).toEqual(Array(4).fill([true, true]));
    expect(rows[5]).toEqual([t('editor.buttonStorePos'), t('editor.buttonMoveStored')]);
    expect(rows[0]).toEqual([t('editor.move')]);
    expect(rows.slice(1, 5).flat()).toEqual([
      t('editor.buttonLeftClick'), t('editor.buttonRightClick'), t('editor.buttonLeftDouble'), t('editor.buttonRightDouble'),
      t('editor.buttonLeftDown'), t('editor.buttonRightDown'), t('editor.buttonLeftUp'), t('editor.buttonRightUp'),
    ]);
    expect(editorCss).toMatch(/\.ea-menu\.two \.wide\{grid-column:1\/-1\}/);
    btns[0].focus();
    const key = (k: string) => { host.querySelector('.ea-menu')!.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true })); };
    const seen: string[] = [];
    for (let i = 0; i < 4; i++) { key('ArrowDown'); seen.push(document.activeElement!.textContent!.trim()); }
    expect(seen).toEqual(names.slice(1, 5));
  });

  it('the four add menus are always on screen, each with an icon, and open on click', async () => {
    expect(['mouse', 'keyboard', 'wait', 'lock'].map((id) => !!menuBtn(id))).toEqual([true, true, true, true]);
    for (const id of ['mouse', 'keyboard', 'wait', 'lock']) expect(menuBtn(id).querySelector('svg'), id).not.toBeNull();
    expect(host.querySelector('.ea-menu')).toBeNull();
    await click(menuBtn('mouse'));
    expect(host.querySelectorAll('.ea-menu [role=menuitem]').length).toBe(11);
    await click(menuBtn('mouse'));
    expect(host.querySelector('.ea-menu')).toBeNull();
  });

  it('adds after the selection and selects the new row; with nothing selected it appends', async () => {
    const n = rows().length;
    store.editor.selectAction(1);
    await click(menuBtn('mouse'));
    await click(item('Left Click'));
    expect(types()[2]).toBe('mouse_left_click');
    expect(types()).toHaveLength(n + 1);
    expect(store.editor.selected).toBe(2);
    store.editor.selectAction(-1);
    await settle();
    await click(menuBtn('lock'));
    await click(host.querySelector<HTMLElement>('.ea-menu [role=menuitem]')!);
    expect(types().at(-1)).toBe('lock_mouse');
  });

  const isText = (el: Element | null) => !!el && (el.tagName === 'TEXTAREA' || (el.tagName === 'INPUT' && !['checkbox', 'radio', 'button'].includes((el as HTMLInputElement).type)));
  const pointerClick = async (el: Element) => { el.dispatchEvent(new MouseEvent('click', { bubbles: true, detail: 1, clientX: -999, clientY: -999 })); await settle(); };

  it('a newly added mouse move leaves no text input focused, and the capture hotkey still reaches the row', async () => {
    host.querySelectorAll('input').forEach((i) => i.blur());
    await click(menuBtn('mouse'));
    await click(item('Move'));
    const i = store.editor.selected;
    expect(types()[i]).toBe('mouse_move');
    await new Promise((r) => setTimeout(r, 0)); await settle();
    expect(isText(document.activeElement)).toBe(false);
    expect(document.activeElement).toBe(rows()[i]);
    // P is a host-side hotkey: it arrives as a capture.mouse event, which the store drops while a text input has focus.
    await vi.waitFor(() => expect(mock.currentCaptureId).toBeGreaterThan(0));
    mock.push('capture.mouse', { capture_id: mock.currentCaptureId, x: 321, y: 123 });
    await settle();
    expect(store.editor.mouse).toEqual({ x: 321, y: 123 });
    const a = store.editor.script!.actions[i] as { x: number; y: number };
    expect([a.x, a.y]).toEqual([321, 123]);
  });

  it('display rows keep the full row text on hover and the loop/branch details they showed before', async () => {
    store.editor.script!.actions[1] = { type: 'wait_for_image', timeout_ms: 5000 } as never;
    store.editor.script!.actions[2] = { type: 'loop', count: 0 } as never;
    store.editor.script!.actions[3] = { type: 'loop', count: 3 } as never;
    store.editor.selectAction(-1);
    await settle();
    expect(rows()[1].querySelector('.ea-cell')!.getAttribute('title')).toBe(store.editor.labels[1]);
    expect(rows()[1].querySelector('.ea-view')!.textContent).toContain('5000');
    const hint = (i: number) => rows()[i].querySelector<HTMLElement>('.ea-view .ellip')!;
    expect(hint(2).textContent).toBe('∞');
    expect(hint(2).classList.contains('ro-off')).toBe(false);
    expect(hint(3).classList.contains('ro-off')).toBe(true);
    store.editor.selectAction(1);
    await settle();
    expect(rows()[1].querySelector('.ea-cell')!.hasAttribute('title')).toBe(false);
  });

  it('recording one key on the selected row does not show Recording on other key rows', async () => {
    store.editor.script!.actions[1] = { type: 'key_down', key: 'w' } as never;
    store.editor.script!.actions[2] = { type: 'key_down', key: 'q' } as never;
    store.editor.selectAction(1);
    await settle();
    void store.editor.startKeyCapture();
    await vi.waitFor(() => expect(store.editor.capturing).toBe('key'));
    await settle();
    expect(rows()[1].querySelector('.ea-inline')!.textContent).toContain('Recording');
    const other = rows()[2].querySelector('.ea-view')!;
    expect(other.textContent).not.toContain('Recording');
    expect(other.textContent!.toLowerCase()).toContain('q');
  });

  it('other new actions keep focusing their first control', async () => {
    await click(menuBtn('wait'));
    await click(item('Wait'));
    await new Promise((r) => setTimeout(r, 0)); await settle();
    expect(document.activeElement?.closest('.action-row.selected')).not.toBeNull();
    expect(isText(document.activeElement)).toBe(true);
  });

  it('clicking an unselected row opens its editor with the value under the pointer focused and the layout unchanged', async () => {
    store.editor.script!.actions[1] = { type: 'wait_for_image', timeout_ms: 5000 } as never;
    store.editor.script!.actions[2] = { type: 'mouse_move', x: 4, y: 5 } as never;
    store.editor.selectAction(-1);
    await settle();
    const before = rows().map((r) => r.className);
    const view = rows()[1].querySelector('.ea-view .ea-numv')!;
    expect(view.textContent).toBe('5000');
    const sibs = (root: Element) => Array.from(root.querySelectorAll(':scope > *'), (e) => e.className.toString().replace(/\b(ea-numv|ea-seqv)\b/, 'v').replace(/\binput\b/, '').trim() || e.tagName);
    const viewShape = sibs(rows()[1].querySelector('.ea-view')!);
    await pointerClick(rows()[1]);
    await new Promise((r) => setTimeout(r, 0)); await settle();
    const active = document.activeElement as HTMLInputElement;
    expect(active.closest('.action-row')).toBe(rows()[1]);
    expect(active.type).toBe('number');
    expect(active.value).toBe('5000');
    expect(rows().map((r) => r.className.replace(' selected', ''))).toEqual(before);
    expect(sibs(rows()[1].querySelector('.ea-inline')!).map((c) => c.replace(/\bea-(num|seq)\b/, 'v'))).toEqual(viewShape.map((c) => c.replace(/\bea-(numv|seqv)\b/, 'v')));
    // a mouse move row opens for editing without taking focus unless its x/y value itself was hit (jsdom has no layout: the click is off every control)
    store.editor.selectAction(-1); await settle();
    (document.activeElement as HTMLElement | null)?.blur();
    await pointerClick(rows()[2]);
    await new Promise((r) => setTimeout(r, 0)); await settle();
    expect(isText(document.activeElement)).toBe(false);
  });

  it('Esc closes an open add menu without adding', async () => {
    const n = rows().length;
    await click(menuBtn('keyboard'));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await settle();
    expect(host.querySelector('.ea-menu')).toBeNull();
    expect(rows()).toHaveLength(n);
  });

  describe('inline editing', () => {
    const numInput = () => host.querySelector<HTMLInputElement>('.action-row.selected .ea-inline input[type=number]')!;
    const type = async (el: HTMLInputElement, v: string) => { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); await settle(); };
    beforeEach(async () => {
      store.editor.script!.actions[1] = { type: 'wait_for_image', timeout_ms: 5000 } as never;
      store.editor.selectAction(1);
      await settle();
    });

    it('edits the selected row in place: the value commits, labels refresh and it autosaves', async () => {
      const h = rows()[1].getBoundingClientRect().height;
      await type(numInput(), '7500');
      expect((store.editor.script!.actions[1] as { timeout_ms: number }).timeout_ms).toBe(7500);
      expect(rows()[1].getBoundingClientRect().height).toBe(h);
      expect(store.editor.labels[1]).toContain('7500');
      await store.editor.guard();
      expect(count('editor.save')).toBeGreaterThan(0);
    });

    it('the loop count explains 0 in visible text, not only in a tooltip', async () => {
      store.editor.script!.actions[2] = { type: 'loop', count: 3 } as never;
      store.editor.selectAction(2);
      await settle();
      expect(host.querySelector('.action-row.selected .ea-inline')?.textContent).toContain('0 = infinite');
      expect(host.querySelector('.action-row.selected .ea-inline [title]')).toBeNull();
    });

    it('only the selected row carries editors; other rows stay plain text', async () => {
      expect(host.querySelectorAll('.ea-inline')).toHaveLength(1);
      expect(rows()[1].querySelector('.ea-inline')).not.toBeNull();
    });

    it('an invalid value is flagged in the note and not committed', async () => {
      await type(numInput(), '1.5');
      expect((store.editor.script!.actions[1] as { timeout_ms: number }).timeout_ms).toBe(5000);
      expect(numInput().classList.contains('invalid')).toBe(true);
    });

    it('Esc cancels the edit: the row returns to its value from when it was selected', async () => {
      await type(numInput(), '7500');
      numInput().focus();
      numInput().dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await settle();
      expect((store.editor.script!.actions[1] as { timeout_ms: number }).timeout_ms).toBe(5000);
    });

    it('selecting other rows and back never rewrites the action', async () => {
      const snap = JSON.stringify(store.editor.script!.actions);
      for (const i of [0, 2, 1, 3, 1]) { store.editor.selectAction(i); await settle(); }
      expect(JSON.stringify(store.editor.script!.actions)).toBe(snap);
    });
  });

  describe('keyboard rows are created only with a key', () => {
    const KEYED: [string, string, string, Record<string, unknown>][] = [
      ['Press', 'key_press', 'x', { type: 'key_press', key: 'x' }],
      ['Key Down', 'key_down', 'x', { type: 'key_down', key: 'x' }],
      ['Key Up', 'key_up', 'x', { type: 'key_up', key: 'x' }],
    ];
    const $snap = <T,>(v: T): T => JSON.parse(JSON.stringify(v));
    const keyless = () => mock.calls.filter((c) => c.method === 'editor.save' || c.method === 'editor.checkpoint')
      .flatMap((c) => ((c.params as { script?: { actions?: Record<string, unknown>[] } }).script?.actions ?? []))
      .filter((a) => ['key_press', 'key_down', 'key_up'].includes(String(a.type)) && !a.key && !(Array.isArray(a.keys) && a.keys.length));
    const choose = async (label: string) => { await click(menuBtn('keyboard')); await click(item(label)); await settle(); };

    const pendingRow = () => host.querySelector<HTMLElement>('.pending-row');
    const savedActions = () => mock.calls.filter((c) => c.method === 'editor.save' || c.method === 'editor.checkpoint')
      .flatMap((c) => ((c.params as { script?: { actions?: unknown[] } }).script?.actions ?? []));

    it.each(KEYED)('%s: the row appears at once, selected and recording, but is not part of the script', async (label, type, key, expected) => {
      const n = store.editor.script!.actions.length;
      await choose(label);
      expect(store.editor.capturing).not.toBeNull();
      expect(pendingRow()).not.toBeNull();
      expect(pendingRow()!.getAttribute('aria-selected')).toBe('true');
      expect(pendingRow()!.textContent).toContain('Recording');
      expect(host.querySelectorAll('.action-row.selected')).toHaveLength(1);
      expect(store.editor.script!.actions).toHaveLength(n);
      if (type === 'key_press') expect(pendingRow()!.textContent).toContain('Save');
      mock.pushKey(key, []); await settle(); await settle();
      if (type === 'key_press') {
        expect(pendingRow()).not.toBeNull();
        await click(pendingRow()!.querySelector('.ea-rec')!); await settle();
      }
      expect(pendingRow()).toBeNull();
      expect(store.editor.script!.actions).toHaveLength(n + 1);
      const added = store.editor.script!.actions[store.editor.selected];
      expect(added).toMatchObject(expected);
      expect(added.type).toBe(type);
      expect(store.editor.capturing).toBeNull();
    });

    it.each(KEYED)('%s: Esc (page or captured) removes the pending row and restores the selection', async (label) => {
      const n = store.editor.script!.actions.length;
      const sel = store.editor.selected;
      await choose(label);
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await settle(); await settle();
      expect(store.editor.capturing).toBeNull();
      expect(pendingRow()).toBeNull();
      expect(rows()).toHaveLength(n);
      expect(store.editor.selected).toBe(sel);
      await choose(label);
      mock.pushKey('escape', []); await settle(); await settle();
      expect(store.editor.capturing).toBeNull();
      expect(store.editor.pendingKey).toBeNull();
      expect(pendingRow()).toBeNull();
      expect(rows()).toHaveLength(n);
    });

    it.each(KEYED)('%s: clicking another row or away removes the pending row', async (label) => {
      await choose(label);
      expect(pendingRow()).not.toBeNull();
      await click(rows()[0]); await settle();
      expect(pendingRow()).toBeNull();
      expect(store.editor.pendingKey).toBeNull();
      await choose(label);
      document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }));
      await settle(); await settle();
      expect(pendingRow()).toBeNull();
    });

    it('Press: Save with no key removes the row; with keys it keeps them and the others keep their indices', async () => {
      const before = $snap(store.editor.script!.actions);
      await choose('Press');
      expect(pendingRow()!.querySelector<HTMLButtonElement>('.ea-rec')!.disabled).toBe(true);
      mock.pushKey('a', []); mock.pushKey('b', []); await settle(); await settle();
      expect(store.editor.script!.actions).toHaveLength(before.length);
      await click(pendingRow()!.querySelector('.ea-rec')!); await settle(); await settle();
      const at = store.editor.selected;
      const acts = $snap(store.editor.script!.actions);
      expect(acts[at]).toMatchObject({ type: 'key_press', keys: [{ key: 'a' }, { key: 'b' }] });
      expect([...acts.slice(0, at), ...acts.slice(at + 1)]).toEqual(before);
    });

    it('a pending row never shifts the data-index of the other rows, and removing it changes nothing', async () => {
      const idx = () => rows().filter((r) => !r.classList.contains('pending-row')).map((r) => r.dataset.index);
      const before = idx();
      await choose('Key Down');
      expect(idx()).toEqual(before);
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); await settle(); await settle();
      expect(idx()).toEqual(before);
    });

    const outsidePress = () => document.body.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }));

    it('Press: an outside press keeps the keys recorded so far and no later key is inserted', async () => {
      const n = store.editor.script!.actions.length;
      await choose('Press');
      mock.pushKey('a', []); await settle(); await settle();
      outsidePress(); await settle(); await settle();
      mock.pushKey('b', []); await settle(); await settle();
      expect(pendingRow()).toBeNull();
      expect(store.editor.script!.actions).toHaveLength(n + 1);
      expect(store.editor.script!.actions[store.editor.selected]).toMatchObject({ type: 'key_press', key: 'a' });
    });

    it('Press: an outside press while the start is still queued removes the keyless row and no later key creates one', async () => {
      const n = store.editor.script!.actions.length;
      await click(menuBtn('keyboard')); (item('Press') as HTMLElement).click();
      outsidePress();
      await settle(); await settle(); await settle();
      mock.pushKey('z', []); await settle(); await settle();
      expect(pendingRow()).toBeNull();
      expect(store.editor.pendingKey).toBeNull();
      expect(store.editor.script!.actions).toHaveLength(n);
      expect(keyless()).toEqual([]);
    });

    it('Press with a modifier chord stores the chord on the first key', async () => {
      await choose('Press');
      mock.pushKey('a', ['ctrl']); await settle(); await settle();
      await click(pendingRow()!.querySelector('.ea-rec')!); await settle(); await settle();
      expect(store.editor.script!.actions[store.editor.selected]).toMatchObject({ type: 'key_press', keys: [{ key: 'a', mods: ['ctrl'] }] });
    });

    it('no keyless keyboard action ever reaches a save, autosave or checkpoint while a row is pending', async () => {
      await choose('Key Down');
      expect(pendingRow()).not.toBeNull();
      store.editor.markDirty();
      await store.editor.guard();
      expect(count('editor.save') + count('editor.checkpoint')).toBeGreaterThan(0);
      expect(keyless()).toEqual([]);
      expect(savedActions().some((a) => (a as { type?: string }).type === 'key_down')).toBe(false);
    });

    it('Key Down / Key Up rows have no clear button, so the key cannot be emptied', async () => {
      for (const type of ['key_down', 'key_up']) {
        store.editor.script!.actions[1] = { type, key: 'q' } as never;
        store.editor.selectAction(1); await settle();
        expect(host.querySelector('.action-row.selected .ea-inline .kc-x')).toBeNull();
        store.editor.selectAction(0); await settle();
      }
    });

    it('no keyless keyboard action ever reaches a save or checkpoint payload', async () => {
      await choose('Key Down'); window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true })); await settle();
      await choose('Press'); mock.pushKey('b', []); await settle(); await settle();
      await choose('Key Up'); mock.pushKey('escape', []); await settle(); await settle();
      store.editor.markDirty();
      await store.editor.guard();
      expect(count('editor.save') + count('editor.checkpoint')).toBeGreaterThan(0);
      expect(keyless()).toEqual([]);
    });
  });

  describe('footer note: one fixed line, never a scroll area, full text through Show all', () => {
    let cut = false;
    let roCallback: (() => void) | null = null;
    beforeEach(async () => {
      cut = false;
      vi.spyOn(HTMLElement.prototype, 'scrollWidth', 'get').mockImplementation(function (this: HTMLElement) { return this.classList.contains('ea-note') && cut ? 500 : 0; });
      vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockImplementation(() => 100);
      vi.stubGlobal('ResizeObserver', class { constructor(cb: () => void) { roCallback = cb; } observe() {} disconnect() {} });
      await unmount(app);
      host.replaceChildren();
      app = mount(EditorScreen, { target: host, props: { store } });
      await settle(); await settle();
    });
    afterEach(() => { vi.restoreAllMocks(); vi.unstubAllGlobals(); });
    const showAll = () => host.querySelector<HTMLButtonElement>('.ea-showall')!;

    it('the footer note neither scrolls nor wraps in CSS', () => {
      expect(editorCss).toMatch(/\.ea-note\{[^}]*white-space:nowrap[^}]*overflow:hidden/);
      expect(editorCss).not.toMatch(/\.ea-note\{[^}]*overflow-y:auto/);
      expect(editorCss).not.toMatch(/\.ea-note\{[^}]*max-height/);
    });

    it('the Show all slot is always reserved (no jump) and enabled only when the note is cut', async () => {
      expect(showAll()).not.toBeNull();
      expect(showAll().disabled).toBe(true);
      expect(editorCss).toMatch(/\.ea-showall\.off\{visibility:hidden\}/);
      cut = true; roCallback!(); await settle(); await settle();
      expect(showAll().disabled).toBe(false);
      expect(showAll().classList.contains('off')).toBe(false);
    });

    it('opens the full text visibly, closes on Esc or a second click, and re-evaluates on resize', async () => {
      const full = host.querySelector('.ea-note')!.textContent;
      cut = true; roCallback!(); await settle(); await settle();
      await click(showAll());
      expect(host.querySelector('#ea-full')?.textContent).toBe(full);
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
      await settle();
      expect(host.querySelector('#ea-full')).toBeNull();
      await click(showAll());
      expect(host.querySelector('#ea-full')).not.toBeNull();
      cut = false; roCallback!(); await settle(); await settle();
      expect(host.querySelector('#ea-full')).toBeNull();
      expect(showAll().disabled).toBe(true);
    });

    it('a cut selected-row description is promoted into the footer in full once the window shrinks', async () => {
      store.editor.selectAction(2); await settle();
      const label = store.editor.labels[2];
      const ellip = host.querySelector<HTMLElement>('.action-row.selected .ea-cell > .ellip');
      expect(ellip).not.toBeNull();
      vi.spyOn(HTMLElement.prototype, 'scrollWidth', 'get').mockImplementation(function (this: HTMLElement) { return this.classList.contains('ellip') && cut ? 900 : 0; });
      cut = true; roCallback!(); await settle(); await settle();
      expect(host.querySelector('.ea-note')?.textContent).toBe(label);
      cut = false; roCallback!(); await settle(); await settle();
      expect(host.querySelector('.ea-note')?.textContent).not.toBe(label);
    });
  });

  describe('delete and selection', () => {
    it('Delete removes the row and selects the next one; deleting the last selects the new last', async () => {
      const n = rows().length;
      rowBtn(2, 'Delete').click();
      await settle();
      expect(rows()).toHaveLength(n - 1);
      expect(store.editor.selected).toBe(2);
      store.editor.selectAction(n - 2);
      rowBtn(n - 2, 'Delete').click();
      await settle();
      expect(store.editor.selected).toBe(n - 3);
    });
  });
});
