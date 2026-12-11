<script lang="ts">
  import { tick } from 'svelte';
  import { t, i18n } from '../i18n';
  import Icon from './Icon.svelte';
  import Toggle from './Toggle.svelte';
  import type { IconName } from '../lib/icons';
  import type { AppStore } from '../lib/store.svelte';
  import type { Action, HotkeyField } from '../api/types';
  import { gapAt, dropIndex, scrollStep } from '../lib/reorder';
  import GroupCombobox from './GroupCombobox.svelte';
  import KeyCapture from './KeyCapture.svelte';
  import { strokesOfHotkey, strokesOfKey, strokesOfSequence } from '../lib/keycaps';
  import { sequenceOf } from '../lib/keySequence';
  import Keycaps from './Keycaps.svelte';
  import ActionInline from './ActionInline.svelte';
  import RawEditorDialog from './RawEditorDialog.svelte';
  import ConflictDialog from './ConflictDialog.svelte';
  import DiscardDialog from './DiscardDialog.svelte';
  import '../editor-a.css';
  let { store }: { store: AppStore } = $props();
  const ed = $derived(store.editor);
  const enabledLabel = $derived(t('editor.enabled').replace(/\s*[:：]\s*$/, ''));
  const stripColon = (s: string) => s.replace(/\s*[:：]\s*$/, '');
  const groupNames = $derived(ed.groups);
  const sc = $derived(ed.script);
  const num = (i: number) => String(i + 1).padStart(2, '0');
  const hk = (field: HotkeyField) => (field === 'toggle' ? sc?.toggle_hotkey : field === 'start' ? sc?.start_hotkey : sc?.stop_hotkey);
  const captureKey = $derived(store.settings?.capture_hotkey ?? 'P');

  const ICONS: Record<string, IconName> = {
    mouse_move: 'move', mouse_left_click: 'mouse-left', mouse_right_click: 'mouse-right', mouse_left_double: 'mouse-left-dbl', mouse_right_double: 'mouse-right-dbl',
    mouse_left_down: 'mouse-left-down', mouse_right_down: 'mouse-right-down', mouse_left_up: 'mouse-left-up', mouse_right_up: 'mouse-right-up',
    mouse_store_pos: 'map-pin', mouse_move_stored: 'locate-fixed', key_press: 'keyboard', key_down: 'key-down', key_up: 'key-up',
    delay: 'timer', loop: 'repeat', loop_end: 'circle-stop', wait_for_image: 'image-wait', if_image: 'image-if',
    run_script: 'braces', lock_mouse: 'mouse-lock', unlock_mouse: 'mouse-unlock', lock_keyboard: 'keyboard-lock', unlock_keyboard: 'keyboard-unlock',
  };
  type Item = { label: string; icon: IconName; make: () => Action; keyed?: 'key_press' | 'key_down' | 'key_up'; wide?: boolean };
  const simple = (label: string, type: string): Item => ({ label, icon: ICONS[type], make: () => ({ type }) });
  const menus = $derived<{ id: string; title: string; icon: IconName; items: Item[] }[]>([
    { id: 'mouse', title: t('editor.mouse'), icon: 'mouse', items: [
      { label: t('editor.move'), icon: ICONS.mouse_move, wide: true, make: () => ({ type: 'mouse_move', x: ed.mouse.x, y: ed.mouse.y }) },
      simple(t('editor.buttonLeftClick'), 'mouse_left_click'), simple(t('editor.buttonRightClick'), 'mouse_right_click'),
      simple(t('editor.buttonLeftDouble'), 'mouse_left_double'), simple(t('editor.buttonRightDouble'), 'mouse_right_double'),
      simple(t('editor.buttonLeftDown'), 'mouse_left_down'), simple(t('editor.buttonRightDown'), 'mouse_right_down'),
      simple(t('editor.buttonLeftUp'), 'mouse_left_up'), simple(t('editor.buttonRightUp'), 'mouse_right_up'),
      simple(t('editor.buttonStorePos'), 'mouse_store_pos'), simple(t('editor.buttonMoveStored'), 'mouse_move_stored'),
    ] },
    { id: 'keyboard', title: t('editor.keyboard'), icon: 'keyboard', items: [
      { label: t('editor.press'), icon: ICONS.key_press, keyed: 'key_press', make: () => ({ type: 'key_press' }) },
      { label: t('editor.keyDown'), icon: ICONS.key_down, keyed: 'key_down', make: () => ({ type: 'key_down' }) },
      { label: t('editor.keyUp'), icon: ICONS.key_up, keyed: 'key_up', make: () => ({ type: 'key_up' }) },
    ] },
    { id: 'wait', title: t('editor.waitLoop'), icon: 'repeat', items: [
      { label: t('editor.wait'), icon: ICONS.delay, make: () => ({ type: 'delay', ms: ed.defaults.wait_ms }) },
      { label: t('editor.startLoop'), icon: ICONS.loop, make: () => ({ type: 'loop', count: 1 }) },
      simple(t('editor.endLoop'), 'loop_end'),
      { label: t('editor.runScript'), icon: ICONS.run_script, make: () => ({ type: 'run_script', script_id: '' }) },
    ] },
    { id: 'lock', title: t('editor.lock'), icon: 'key', items: [
      simple(t('editor.buttonLockMouse'), 'lock_mouse'), simple(t('editor.buttonUnlockMouse'), 'unlock_mouse'),
      simple(t('editor.buttonLockKeyboard'), 'lock_keyboard'), simple(t('editor.buttonUnlockKeyboard'), 'unlock_keyboard'),
    ] },
  ]);
  const TYPE_LABEL = $derived<Record<string, string>>({
    mouse_move: t('editor.move'), key_press: t('editor.press'), key_down: t('editor.keyDown'), key_up: t('editor.keyUp'), delay: t('editor.wait'), loop: t('editor.loop'),
    wait_for_image: t('editor.imageWait'), if_image: t('editor.imageIf'), run_script: t('editor.runScript'),
  });
  const blocks = $derived.by(() => {
    const acts = sc?.actions ?? [];
    const out: { depth: number; blk: '' | 'start' | 'in' | 'end' }[] = acts.map(() => ({ depth: 0, blk: '' }));
    const stack: number[] = [];
    acts.forEach((a, i) => {
      if (a.type === 'loop_end' && stack.length) { const st = stack.pop()!; out[i] = { depth: Math.min(stack.length, 3), blk: 'end' }; out[st].blk = 'start'; }
      else { out[i] = { depth: Math.min(stack.length, 3), blk: stack.length ? 'in' : '' }; if (a.type === 'loop') stack.push(i); }
    });
    stack.forEach((st) => { out[st].blk = 'start'; });
    return out;
  });
  // The part of the host's row text the value fields do not show (a loop's or branch's action counts).
  const viewTail = (a: Action, i: number) => (a.type === 'loop' || a.type === 'if_image' ? rowLabel(i).match(/\([^()]*\)\s*$/)?.[0] : undefined);
  const inlineSpec = (a: Action) => (a.type === 'mouse_move' && a.source === 'found' ? undefined : ed.catalog.find((c) => c.type === a.type && c.params.length > 0));
  const rowLabel = (i: number) => i18n.lang && (ed.labels[i] ?? sc?.actions[i].type ?? '');

  let menuOpen = $state<string | null>(null);
  let note = $state({ text: '', bad: false });
  const onnote = (text: string, bad: boolean) => { if (note.text !== text || note.bad !== bad) note = { text, bad }; };
  let listEl = $state<HTMLElement>();
  // The selected row's description when its one-line cell cuts it: shown in full in the footer (no hover needed).
  let cutLabel = $state('');
  let toolbarEl = $state<HTMLElement>();

  $effect(() => { if (sc) ed.syncInline(ed.selected); });
  const msg = $derived(ed.addingKey ? t('editor.addKeyPrompt') : ed.actionDialog && note.text && note.bad ? note.text : cutLabel || (ed.actionDialog && note.text) || (ed.hotkeyAdvisory ? t('hotkey.typingAdvisory', ed.hotkeyAdvisory) : ed.layoutAdvisory ? t('hotkey.layoutAdvisory', ed.layoutAdvisory) : t('editor.captureHint')));
  const fullText = $derived(ed.saveError ?? msg);
  let footEl = $state<HTMLElement>();
  let noteCut = $state(false);
  let fullOpen = $state(false);
  const isCut = (e: Element | null | undefined) => !!e && e.scrollWidth > e.clientWidth + 1;
  // What the one-line cells cut is recomputed whenever the selection, text or any size changes.
  function measureCuts() {
    if ('measure' in document.documentElement.dataset) return; // the host's size measurement is untouched by this bookkeeping
    const cut = listEl?.querySelector<HTMLElement>('.action-row.selected .ea-cell > .ellip, .action-row.selected .ea-cell .kcs, .action-row.selected .ea-seq');
    cutLabel = isCut(cut) && ed.selected >= 0 ? rowLabel(ed.selected) : '';
    void tick().then(() => { noteCut = isCut(footEl?.querySelector('.ea-note:not(.save-toast), .ea-note .save-reason')); if (!noteCut) fullOpen = false; });
  }
  $effect(() => {
    void ed.selected; void ed.labels; void i18n.lang; void ed.actionDialog?.action; void msg; void ed.saveError;
    void tick().then(measureCuts);
  });
  $effect(() => {
    if (typeof document === 'undefined') return;
    // A pointer press anywhere but the Save button stops a key recording and keeps its keys; the press itself is not swallowed.
    const stopOnOutsidePress = (e: Event) => {
      if (ed.capturing !== 'keys' && !ed.capturePending()) return;
      const target = e.target as Element | null;
      if (target?.closest?.('.ea-rec')) return;
      void ed.stopRecordingNow();
    };
    document.addEventListener('pointerdown', stopOnOutsidePress, true);
    return () => document.removeEventListener('pointerdown', stopOnOutsidePress, true);
  });
  $effect(() => {
    if (typeof ResizeObserver === 'undefined' || !listEl || !footEl) return;
    const ro = new ResizeObserver(() => measureCuts());
    ro.observe(listEl); ro.observe(footEl);
    return () => ro.disconnect();
  });
  $effect(() => { if (ed.pendingKey && listEl) queueMicrotask(() => listEl?.querySelector('.pending-row')?.scrollIntoView?.({ block: 'nearest' })); });
  $effect(() => { void ed.selected; if (listEl) queueMicrotask(() => listEl?.querySelector('.action-row.selected')?.scrollIntoView?.({ block: 'nearest' })); });

  async function add(item: Item) {
    menuOpen = null;
    if (item.keyed) { await ed.addKeyed(item.keyed); return; }
    await ed.insert(item.make());
    await tick(); await tick();
    const row = listEl?.querySelector<HTMLElement>('.action-row.selected');
    // A new mouse move keeps focus on the row: a focused input would swallow the capture hotkey (P) the user presses next.
    const first = ed.script?.actions[ed.selected]?.type === 'mouse_move' ? null : row?.querySelector<HTMLElement>('[data-first]');
    (first ?? row)?.focus();
  }
  // A pointer click on an unselected row opens its editor under the pointer: the value that was clicked gets focus, so no second click is needed.
  async function openAt(e: MouseEvent, i: number) {
    if ((e.target as Element).closest('.grip,.ea-btns')) return;
    const was = ed.selected === i;
    ed.selectAction(i);
    if (was || e.detail === 0) return;
    const { clientX: x, clientY: y } = e;
    await tick(); await tick();
    const row = listEl?.querySelectorAll<HTMLElement>('.action-row')[i];
    const hit = Array.from(row?.querySelectorAll<HTMLElement>('[data-first]') ?? []).find((el) => { const r = el.getBoundingClientRect(); return x >= r.left && x <= r.right && y >= r.top && y <= r.bottom; });
    (hit ?? (ed.script?.actions[i]?.type === 'mouse_move' ? null : row?.querySelector<HTMLElement>('[data-first]')))?.focus();
  }
  async function focusRow(i: number) { await tick(); await tick(); listEl?.querySelectorAll<HTMLElement>('.action-row')[i]?.focus(); }
  async function moveBy(d: -1 | 1) { await ed.move(d); await focusRow(ed.selected); }
  async function del() { await ed.deleteSelected(); await focusRow(ed.selected); }

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      if (fullOpen) { e.preventDefault(); fullOpen = false; return; }
      if (drag) { e.preventDefault(); endDrag(false); return; }
      if (ed.capturing || ed.capturePending()) { e.preventDefault(); void ed.discardRecording(); return; }
      if (ed.conflicts) { ed.resolveConflict(false); return; }
      if (ed.raw) { ed.closeRaw(); return; }
      if (menuOpen) { menuOpen = null; return; }
      const el = document.activeElement as HTMLElement | null;
      if (el && listEl?.contains(el) && el.closest('.ea-inline')) { e.preventDefault(); ed.revertInline(); void focusRow(ed.selected); }
    }
  }
  function onListKey(e: KeyboardEvent) {
    const target = e.target as HTMLElement;
    const inField = target.closest('input,textarea') !== null;
    if (e.altKey && (e.key === 'ArrowUp' || e.key === 'ArrowDown')) { e.preventDefault(); void moveBy(e.key === 'ArrowUp' ? -1 : 1); return; }
    if (inField || !target.classList.contains('action-row')) return;
    if (e.key === 'ArrowUp' || e.key === 'ArrowDown') {
      e.preventDefault();
      const n = Math.max(0, Math.min((sc?.actions.length ?? 1) - 1, ed.selected + (e.key === 'ArrowUp' ? -1 : 1)));
      ed.selectAction(n); void focusRow(n);
    } else if (e.key === 'Delete') { e.preventDefault(); void del(); }
    else if (e.key === 'Enter') { e.preventDefault(); target.querySelector<HTMLElement>('[data-first]')?.focus(); }
  }
  function onMenuKey(e: KeyboardEvent) {
    const items = Array.from((e.currentTarget as HTMLElement).querySelectorAll<HTMLElement>('[role=menuitem]'));
    const at = items.indexOf(document.activeElement as HTMLElement);
    if (e.key === 'ArrowDown') { e.preventDefault(); items[(at + 1) % items.length]?.focus(); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); items[(at - 1 + items.length) % items.length]?.focus(); }
  }
  async function openMenu(id: string) {
    menuOpen = menuOpen === id ? null : id;
    if (menuOpen) { await tick(); toolbarEl?.querySelector<HTMLElement>('.ea-menu [role=menuitem]')?.focus(); }
  }
  function onWinDown(e: PointerEvent) {
    const el = e.target as Element;
    if (menuOpen && !el.closest('.ea-menu-wrap')) menuOpen = null;
    if (ed.pendingKey && ed.pendingKey !== 'key_press' && ed.capturing === 'key' && !el.closest('.pending-row')) void ed.cancelCapture();
    if (fullOpen && !el.closest('.ea-pop,.ea-showall')) fullOpen = false;
  }

  let drag = $state<{ from: number; gap: number } | null>(null);
  let pointerY = 0;
  let pointerX = 0;
  let raf = 0;
  const rowRects = () => Array.from(listEl?.querySelectorAll('.action-row') ?? [], (r) => r.getBoundingClientRect());
  const inside = () => {
    const r = listEl?.getBoundingClientRect();
    return !!r && pointerX >= r.left && pointerX <= r.right && pointerY >= r.top && pointerY <= r.bottom;
  };
  const updateGap = () => { if (drag) drag.gap = gapAt(pointerY, rowRects()); };
  const tickScroll = () => {
    if (!drag || !listEl) return;
    const r = listEl.getBoundingClientRect();
    const step = scrollStep(pointerY, r.top, r.bottom);
    if (step) { listEl.scrollTop += step; updateGap(); }
    raf = requestAnimationFrame(tickScroll);
  };
  let pointerId = -1;
  let grip: HTMLElement | null = null;
  const mine = (e: PointerEvent) => e.pointerId === pointerId;
  function onMove(e: PointerEvent) { if (!drag || !mine(e)) return; pointerX = e.clientX; pointerY = e.clientY; updateGap(); }
  function onUp(e: PointerEvent) {
    if (!drag || !mine(e)) return;
    pointerX = e.clientX; pointerY = e.clientY;
    const ok = inside();
    updateGap();
    endDrag(ok);
  }
  function onPointerCancel(e: PointerEvent) { if (mine(e)) endDrag(false); }
  const onAbort = () => endDrag(false);
  const onHidden = () => { if (document.visibilityState === 'hidden') endDrag(false); };
  function startDrag(e: PointerEvent, i: number) {
    if (e.button !== 0 || drag) return;
    e.preventDefault();
    pointerX = e.clientX; pointerY = e.clientY;
    pointerId = e.pointerId;
    grip = e.currentTarget as HTMLElement;
    try { grip.setPointerCapture?.(e.pointerId); } catch { /* pointer already gone */ }
    ed.selectAction(i);
    drag = { from: i, gap: i };
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
    window.addEventListener('pointercancel', onPointerCancel);
    window.addEventListener('blur', onAbort);
    document.addEventListener('visibilitychange', onHidden);
    grip.addEventListener('lostpointercapture', onAbort);
    raf = requestAnimationFrame(tickScroll);
  }
  function endDrag(commit: boolean) {
    const d = drag;
    drag = null;
    cancelAnimationFrame(raf);
    window.removeEventListener('pointermove', onMove);
    window.removeEventListener('pointerup', onUp);
    window.removeEventListener('pointercancel', onPointerCancel);
    window.removeEventListener('blur', onAbort);
    document.removeEventListener('visibilitychange', onHidden);
    if (grip) {
      grip.removeEventListener('lostpointercapture', onAbort);
      try { grip.releasePointerCapture?.(pointerId); } catch { /* already released */ }
      grip = null;
    }
    if (commit && d && dropIndex(d.from, d.gap) !== d.from) void ed.moveTo(d.from, d.gap);
  }
  $effect(() => { void sc; return () => endDrag(false); });
  const indicatorTop = $derived.by(() => {
    if (!drag || dropIndex(drag.from, drag.gap) === drag.from || !listEl) return null;
    const rows = listEl.querySelectorAll<HTMLElement>('.action-row');
    if (!rows.length) return null;
    return drag.gap < rows.length ? rows[drag.gap].offsetTop : rows[rows.length - 1].offsetTop + rows[rows.length - 1].offsetHeight;
  });
  const insertText = $derived(ed.selected >= 0 && ed.selected < (sc?.actions.length ?? 0) ? t('editor.insertAfter', { n: ed.selected + 1 }) : t('editor.insertEnd'));
</script>

<svelte:window {onkeydown} onpointerdown={onWinDown} />

{#snippet pendingRow()}
  {@const ptype = ed.pendingKey!}
  {@const recording = ed.capturing === 'keys' || ed.capturing === 'key'}
  <div class="action-row selected pending-row" role="option" aria-selected="true" tabindex="-1" data-pending={ptype}>
    <span class="grip" aria-hidden="true"><Icon name="grip-vertical" size={14} /></span>
    <span class="num">{num(ed.pendingAt)}</span>
    <Icon name={ICONS[ptype]} size={16} />
    <span class="ea-cell">
      <div class="ea-inline" role="group" aria-label={TYPE_LABEL[ptype]}>
        <span class="ea-type">{TYPE_LABEL[ptype]}</span>
        {#if ptype === 'key_press'}
          <span class="ea-pseq"><Keycaps strokes={strokesOfSequence(ed.pendingKeys)} placeholder={t('common.notSet')} /></span>
          <button type="button" class="hk-rec-btn ea-rec" aria-label={t('editor.saveRecordingAria')} disabled={!ed.pendingKeys.length} onclick={() => void ed.finishRecording()}><Icon name="check" size={14} />{t('editor.saveRecording')}</button>
        {/if}
        <span class="ea-recstat" class:off={!recording} role="status" aria-live="polite"><i class="rec-dot"></i>{t('common.recording')}</span>
      </div>
    </span>
    <span class="ea-btns"></span>
  </div>
{/snippet}

{#if sc}
  <main class="editor-main ea" id="editor-root">
    <div class="ea-body">
    <section class="card ea-head">
      <div class="ea-row">
        <h1><Icon name="braces" size={14} /><span>{ed.isNew ? t('editor.newScript') : t('editor.editScript')}</span></h1>
        <label class="lbl" for="ed-name">{stripColon(t('editor.name'))}</label>
        <input id="ed-name" class="input ea-name" aria-label={stripColon(t('editor.name'))} placeholder={stripColon(t('editor.name'))} bind:value={sc.name} oninput={() => ed.markDirty()} />
        <label class="lbl" for="ed-group">{stripColon(t('editor.group'))}</label>
        <div class="ea-group"><GroupCombobox id="ed-group" bind:value={sc.group} options={groupNames} onchange={() => ed.markDirty()} /></div>
        <label class="ea-en" for="ed-enabled" id="ed-enabled-label">{enabledLabel}</label>
        <Toggle id="ed-enabled" labelledby="ed-enabled-label" checked={sc.enabled} label={enabledLabel} onchange={(value) => { sc.enabled = value; ed.markDirty(); }} />
      </div>
      <div class="ea-opts">
        <span class="lbl" id="rm">{stripColon(t('editor.runMode'))}</span>
        <div class="radio-line" role="radiogroup" aria-labelledby="rm">
          <label><input type="radio" value="once" bind:group={sc.run_mode} onchange={() => ed.markDirty()} /> {t('main.runOnce')}</label>
          <label><input type="radio" value="infinite" bind:group={sc.run_mode} onchange={() => ed.markDirty()} /> {t('main.runInfinite')}</label>
        </div>
        <span></span>
        <span class="lbl" id="hm">{stripColon(t('editor.hotkeyMode'))}</span>
        <div class="radio-line" role="radiogroup" aria-labelledby="hm">
          <label><input type="radio" value="toggle" bind:group={sc.hotkey_mode} onchange={() => ed.markDirty()} /> {t('main.hotkeyToggle')}</label>
          <label><input type="radio" value="separate" bind:group={sc.hotkey_mode} onchange={() => ed.markDirty()} /> {t('main.hotkeySeparate')}</label>
        </div>
        <div class="ea-keys" class:sep={sc.hotkey_mode === 'separate'} title={t('editor.captureHint')}>
          {#if sc.hotkey_mode === 'toggle'}
            <KeyCapture label={t('editor.saveToggleHotkey')} testId="editor-hotkey-toggle" strokes={strokesOfHotkey(hk('toggle'))} placeholder={t('common.notSet')} capturing={ed.capturing === 'toggle'}
              onstart={() => ed.startCapture('toggle')} oncancel={() => ed.cancelCapture()} onclear={() => ed.clearHotkey('toggle')} />
          {:else}
            <span class="lbl">{stripColon(t('editor.start'))}</span>
            <KeyCapture short label={t('editor.saveStartHotkey')} testId="editor-hotkey-start" strokes={strokesOfHotkey(hk('start'))} placeholder={t('common.notSet')} capturing={ed.capturing === 'start'}
              onstart={() => ed.startCapture('start')} oncancel={() => ed.cancelCapture()} onclear={() => ed.clearHotkey('start')} />
            <span class="lbl">{stripColon(t('editor.stop'))}</span>
            <KeyCapture short label={t('editor.saveStopHotkey')} testId="editor-hotkey-stop" strokes={strokesOfHotkey(hk('stop'))} placeholder={t('common.notSet')} capturing={ed.capturing === 'stop'}
              onstart={() => ed.startCapture('stop')} oncancel={() => ed.cancelCapture()} onclear={() => ed.clearHotkey('stop')} />
          {/if}
        </div>
      </div>
    </section>

    <section class="card action-list ea-list-card">
      <div class="ea-toolbar" bind:this={toolbarEl}>
        <span class="ea-zone"><Icon name="plus" size={14} />{t('editor.addAction')}</span>
        {#each menus as m, mi (m.id)}
          {#if mi}<span class="ea-sep"></span>{/if}
          <div class="ea-menu-wrap">
            <button type="button" class="ea-menubtn" aria-haspopup="menu" aria-expanded={menuOpen === m.id} data-menu={m.id} onclick={() => openMenu(m.id)}><Icon name={m.icon} size={14} />{m.title}<Icon name="chevron-down" size={12} /></button>
            {#if menuOpen === m.id}
              <div class="ea-menu" class:two={m.items.length > 6} role="menu" tabindex="-1" aria-label={m.title} onkeydown={onMenuKey}>
                {#each m.items as it (it.label)}<button type="button" role="menuitem" class:wide={it.wide} onclick={() => add(it)}><Icon name={it.icon} size={14} /><span>{it.label}</span></button>{/each}
              </div>
            {/if}
          </div>
        {/each}
        <span class="spacer"></span>
        <span class="muted ea-insert" aria-live="polite"><Icon name="corner-down-left" size={12} />{insertText}</span>
      </div>
      <div class="list" class:dragging={drag !== null} class:empty={sc.actions.length === 0} role="listbox" aria-label={t('editor.actions')} tabindex="-1" bind:this={listEl} onkeydown={onListKey}>
        {#each sc.actions as a, i (i)}
          {#if ed.pendingKey && ed.pendingAt === i}{@render pendingRow()}{/if}
          {@const sel = ed.selected === i}
          <div class="action-row" class:selected={sel} role="option" aria-selected={sel} tabindex={sel || (ed.selected < 0 && i === 0) ? 0 : -1} data-index={i} class:blk={blocks[i].blk !== ''} data-blk={blocks[i].blk} style:--depth={blocks[i].depth}
            onclick={(e) => void openAt(e, i)}
            onkeydown={(e) => { if (e.key === ' ' && e.target === e.currentTarget) { e.preventDefault(); ed.selectAction(i); } }}>
            <span class="grip" role="button" tabindex="-1" aria-label={t('editor.dragReorder')} title={t('editor.dragReorder')} onpointerdown={(e) => startDrag(e, i)}><Icon name="grip-vertical" size={14} /></span>
            <span class="num">{num(i)}</span>
            <Icon name={ICONS[a.type] ?? 'braces'} size={16} />
            <span class="ea-cell" title={sel && ed.actionDialog ? undefined : rowLabel(i)}>
              {#if sel && ed.actionDialog}
                <ActionInline {ed} {captureKey} label={TYPE_LABEL[a.type] ?? ''} {onnote} />
              {:else if inlineSpec(a)}
                <ActionInline {ed} {captureKey} label={TYPE_LABEL[a.type] ?? ''} {onnote} view={{ action: a, spec: inlineSpec(a)!, index: i, tail: viewTail(a, i) }} />
              {:else}<span class="ellip" title={rowLabel(i)}>{rowLabel(i)}</span>{/if}
            </span>
            <span class="ea-btns">
              <button type="button" tabindex={sel ? 0 : -1} aria-label={t('editor.up')} title={t('editor.moveUpRow')} disabled={i === 0} onclick={() => { ed.selectAction(i); void moveBy(-1); }}><Icon name="arrow-up" size={14} /></button>
              <button type="button" tabindex={sel ? 0 : -1} aria-label={t('editor.down')} title={t('editor.moveDownRow')} disabled={i >= sc.actions.length - 1} onclick={() => { ed.selectAction(i); void moveBy(1); }}><Icon name="arrow-down" size={14} /></button>
              <button type="button" tabindex={sel ? 0 : -1} class="del" aria-label={t('common.delete')} title={t('editor.deleteRow')} onclick={() => { ed.selectAction(i); void del(); }}><Icon name="trash-2" size={14} /></button>
            </span>
          </div>
        {/each}
        {#if ed.pendingKey && ed.pendingAt >= sc.actions.length}{@render pendingRow()}{/if}
        {#if sc.actions.length === 0 && !ed.pendingKey}<div class="ea-empty muted">{t('editor.listEmpty')}</div>{/if}
        {#if indicatorTop !== null}<div class="drop-line" style="top:{indicatorTop}px"></div>{/if}
      </div>
    </section>
    </div>

    <div class="editor-foot ea-foot" bind:this={footEl}>
      <button data-testid="editor-raw-json" onclick={() => ed.openRaw()}><Icon name="braces" />{t('editor.rawJSON')}</button>
      <span class="indicator" class:ok={ed.indicator.saved} role="status">{ed.indicator.saved ? '✓' : '●'} {ed.indicator.text}</span>
      {#if ed.saveError}
        <div class="ea-note save-toast" role="alert" title={ed.saveError}>
          <strong>{t('editor.saveTitle')}</strong><span class="save-reason" data-ellipsis>{ed.saveError}</span>
          <button aria-label={t('editor.dismissSaveError')} onclick={() => ed.saveError = null}><Icon name="x" /></button>
        </div>
      {:else}
        <span class="ea-note" class:advisory={!!(ed.hotkeyAdvisory || ed.layoutAdvisory) && !ed.actionDialog} data-testid="editor-note" data-ellipsis class:bad={!!ed.actionDialog && note.bad} title={msg}>{msg}</span>
      {/if}
      <button class="ea-showall" class:off={!noteCut} disabled={!noteCut} tabindex={noteCut ? 0 : -1} aria-expanded={fullOpen} aria-controls="ea-full" onclick={() => (fullOpen = !fullOpen)}><Icon name="corner-down-left" size={12} />{t('editor.showAll')}</button>
      <button class="primary" onclick={() => ed.requestClose()}><Icon name="x" />{t('common.close')}</button>
      {#if fullOpen && noteCut}<div class="ea-pop" id="ea-full" role="dialog" aria-label={t('editor.fullText')}>{fullText}</div>{/if}
    </div>
  </main>
  <RawEditorDialog {ed} />
  <ConflictDialog {ed} />
  <DiscardDialog {ed} />
{/if}
