<script lang="ts">
  import { t } from '../i18n';
  import Icon from './Icon.svelte';
  import Toggle from './Toggle.svelte';
  import type { IconName } from '../lib/icons';
  import type { AppStore } from '../lib/store.svelte';
  import type { HotkeyField } from '../api/types';
  import { gapAt, dropIndex, scrollStep } from '../lib/reorder';
  import GroupCombobox from './GroupCombobox.svelte';
  import HotkeyInput from './HotkeyInput.svelte';
  import ActionDialog from './ActionDialog.svelte';
  import RawEditorDialog from './RawEditorDialog.svelte';
  import ConflictDialog from './ConflictDialog.svelte';
  import DiscardDialog from './DiscardDialog.svelte';
  let { store }: { store: AppStore } = $props();
  const ed = $derived(store.editor);
  const enabledLabel = $derived(t('editor.enabled').replace(/\s*[:：]\s*$/, ''));
  const groupNames = $derived(ed.groups);
  const sc = $derived(ed.script);
  const num = (i: number) => String(i + 1).padStart(2, '0');
  const mouseButtons = $derived<[string, string, IconName][]>([
    [t('editor.buttonLeftClick'), 'mouse_left_click', 'mouse-left'], [t('editor.buttonRightClick'), 'mouse_right_click', 'mouse-right'], [t('editor.buttonLeftDouble'), 'mouse_left_double', 'mouse-pointer-click'],
    [t('editor.buttonRightDouble'), 'mouse_right_double', 'mouse-pointer-click'], [t('editor.buttonLeftDown'), 'mouse_left_down', 'arrow-down-to-line'], [t('editor.buttonRightDown'), 'mouse_right_down', 'arrow-down-to-line'],
    [t('editor.buttonLeftUp'), 'mouse_left_up', 'arrow-up-from-line'], [t('editor.buttonRightUp'), 'mouse_right_up', 'arrow-up-from-line'], [t('editor.buttonStorePos'), 'mouse_store_pos', 'map-pin'], [t('editor.buttonMoveStored'), 'mouse_move_stored', 'locate-fixed'],
  ]);
  const locks = $derived<[string, string, IconName][]>([
    [t('editor.buttonLockMouse'), 'lock_mouse', 'mouse-off'], [t('editor.buttonUnlockMouse'), 'unlock_mouse', 'mouse'], [t('editor.buttonLockKeyboard'), 'lock_keyboard', 'keyboard-off'], [t('editor.buttonUnlockKeyboard'), 'unlock_keyboard', 'keyboard'],
  ]);
  const hk = (field: HotkeyField) => (field === 'toggle' ? sc?.toggle_hotkey : field === 'start' ? sc?.start_hotkey : sc?.stop_hotkey);

  function onkeydown(e: KeyboardEvent) {
    if (e.key !== 'Escape') return;
    if (drag) { e.preventDefault(); endDrag(false); return; }
    if (ed.capturing || ed.capturePending()) { e.preventDefault(); void ed.cancelCapture(); }
    else if (ed.conflicts) ed.resolveConflict(false);
    else if (ed.actionDialog) ed.closeActionDialog();
    else if (ed.raw) ed.closeRaw();
  }

  let listEl = $state<HTMLElement>();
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
  const tick = () => {
    if (!drag || !listEl) return;
    const r = listEl.getBoundingClientRect();
    const step = scrollStep(pointerY, r.top, r.bottom);
    if (step) { listEl.scrollTop += step; updateGap(); }
    raf = requestAnimationFrame(tick);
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
    raf = requestAnimationFrame(tick);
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
  const caret = $derived(ed.insertAt);
  let caretTop = $state(0);
  let caretEl = $state<HTMLElement>();
  $effect(() => {
    const at = caret;
    void sc?.actions.length;
    if (!listEl || drag) return;
    const rows = listEl.querySelectorAll<HTMLElement>('.action-row');
    const last = rows[rows.length - 1];
    const raw = at < rows.length ? rows[at].offsetTop : last ? last.offsetTop + last.offsetHeight : 0;
    caretTop = Math.max(3, Math.min(raw, listEl.scrollHeight - 5));
    queueMicrotask(() => caretEl?.scrollIntoView?.({ block: 'nearest' }));
  });
  $effect(() => { void sc; return () => endDrag(false); });
  const indicatorTop = $derived.by(() => {
    if (!drag || dropIndex(drag.from, drag.gap) === drag.from || !listEl) return null;
    const rows = listEl.querySelectorAll<HTMLElement>('.action-row');
    if (!rows.length) return null;
    return drag.gap < rows.length ? rows[drag.gap].offsetTop : rows[rows.length - 1].offsetTop + rows[rows.length - 1].offsetHeight;
  });
</script>

<svelte:window {onkeydown} />

{#if sc}
  <main class="editor-main" id="editor-root">
    <div class="page-head">
      <div class="head-text">
        <h1><Icon name="braces" size={14} /><span>{ed.isNew ? t('editor.newScript') : t('editor.editScript')}</span></h1>
        <p class="ellip">{sc.name}{#if sc.group}<span class="muted">&nbsp;/ {sc.group}</span>{/if}</p>
      </div>
      <span class="indicator" class:ok={ed.indicator.saved} role="status">{ed.indicator.saved ? '✓' : '●'} {ed.indicator.text}</span>
      {#if ed.saveError}
        <div class="save-toast" role="alert" title={ed.saveError}>
          <strong>{t('editor.saveTitle')}</strong><span class="save-reason">{ed.saveError}</span>
          <button aria-label={t('editor.dismissSaveError')} onclick={() => ed.saveError = null}><Icon name="x" /></button>
        </div>
      {/if}
    </div>

    <div class="editor-grid">
      <div class="editor-left">
      <div class="script-col">
        <div class="card editor-card script-card">
          <h3><Icon name="braces" size={14} /><span>{t('editor.script')}</span></h3>
          <div class="script-fields">
          <div class="field"><label for="ed-name">{t('editor.name')}</label>
            <input id="ed-name" class="input full" bind:value={sc.name} oninput={() => ed.markDirty()} /></div>
          <div class="field"><label for="ed-group">{t('editor.group')}</label>
            <GroupCombobox id="ed-group" bind:value={sc.group} options={groupNames} onchange={() => ed.markDirty()} /></div>
          <div class="field enabled-field"><label for="ed-enabled" id="ed-enabled-label">{enabledLabel}<span aria-hidden="true">:</span></label>
            <Toggle id="ed-enabled" labelledby="ed-enabled-label" checked={sc.enabled} label={enabledLabel} onchange={(value) => { sc.enabled = value; ed.markDirty(); }} /></div>
          <div class="field run-mode-field"><span class="lbl" id="rm">{t('editor.runMode')}</span>
            <div class="radio-line" role="radiogroup" aria-labelledby="rm">
              <label><input type="radio" value="once" bind:group={sc.run_mode} onchange={() => ed.markDirty()} /> {t('main.runOnce')}</label>
              <label><input type="radio" value="infinite" bind:group={sc.run_mode} onchange={() => ed.markDirty()} /> {t('main.runInfinite')}</label>
            </div></div>
          <div class="field hotkey-mode-field"><span class="lbl" id="hm">{t('editor.hotkeyMode')}</span>
            <div class="radio-line" role="radiogroup" aria-labelledby="hm">
              <label><input type="radio" value="toggle" bind:group={sc.hotkey_mode} onchange={() => ed.markDirty()} /> {t('main.hotkeyToggle')}</label>
              <label><input type="radio" value="separate" bind:group={sc.hotkey_mode} onchange={() => ed.markDirty()} /> {t('main.hotkeySeparate')}</label>
            </div></div>
          {#if sc.hotkey_mode === 'toggle'}
            <div class="field"><span class="lbl">{t('editor.toggleHint')}</span>
              <HotkeyInput label={t('editor.saveToggleHotkey')} testId="editor-hotkey-toggle" hotkey={hk('toggle')} capturing={ed.capturing === 'toggle'}
                onstart={() => ed.startCapture('toggle')} oncancel={() => ed.cancelCapture()} onclear={() => ed.clearHotkey('toggle')} /></div>
          {:else}
            <div class="field"><span class="lbl">{t('editor.separateHint')}</span>
              <div class="hotkey-pair"><div class="inline"><span>{t('editor.start')}</span>
                <HotkeyInput label={t('editor.saveStartHotkey')} testId="editor-hotkey-start" hotkey={hk('start')} capturing={ed.capturing === 'start'}
                  onstart={() => ed.startCapture('start')} oncancel={() => ed.cancelCapture()} onclear={() => ed.clearHotkey('start')} /></div>
              <div class="inline"><span>{t('editor.stop')}</span>
                <HotkeyInput label={t('editor.saveStopHotkey')} testId="editor-hotkey-stop" hotkey={hk('stop')} capturing={ed.capturing === 'stop'}
                  onstart={() => ed.startCapture('stop')} oncancel={() => ed.cancelCapture()} onclear={() => ed.clearHotkey('stop')} /></div></div></div>
          {/if}
          </div>
          <div class="muted small">{t('editor.hotkeyHint')}</div>
        </div>
      </div>
      <div class="add-col card editor-card builder">
        <h3><Icon name="plus" size={14} /><span>{t('editor.addAction')}</span></h3>
        <div class="add-column mouse-column">
        <div class="action-section">
        <section>
          <h3><Icon name="mouse" size={14} /><span>{t('editor.mouse')}</span></h3>
          <div class="inline" style:margin-bottom="8px"><span>{t('editor.paramx')} {ed.mouse.x}</span><span>{t('editor.paramy')} {ed.mouse.y}</span><span class="spacer"></span>
            <button onclick={() => ed.addMouseMove()}><Icon name="move" size={12} />{t('editor.move')}</button></div>
          <div class="button-grid">{#each mouseButtons as [label, type, icon] (type)}<button title={label} onclick={() => ed.addSimple(type)}><Icon name={icon} size={12} /><span class="btn-label">{label}</span></button>{/each}</div>
          <div class="muted small tight">{t('editor.capturePosition', { key: store.settings?.capture_hotkey ?? 'P' })}</div>
        </section>
        </div>
        </div>
        <div class="add-column key-column">
        <div class="action-section keyboard-section">
        <section>
          <h3><Icon name="keyboard" size={14} /><span>{t('editor.keyboard')}</span></h3>
          <div class="inline" style:margin-bottom="6px">
            <button type="button" class="input hk-field" class:capturing={ed.capturing === 'key'} aria-label={t('editor.key')}
              onclick={() => ed.startKeyCapture()}><Icon name="keyboard" />{#if ed.capturing === 'key'}<span class="accent">{t('editor.pressKey')}</span>{:else if ed.builder.key}<span class="capture-text">{ed.builder.key}</span>{:else}<span class="muted">{t('editor.clickKey')}</span>{/if}</button>
            <button onclick={() => ed.addKey('key_press')}><Icon name="corner-down-left" size={12} />{t('editor.press')}</button>
          </div>
          <div class="button-grid"><button title={t('editor.keyDown')} onclick={() => ed.addKey('key_down')}><Icon name="arrow-down-to-line" size={12} /><span class="btn-label">{t('editor.keyDown')}</span></button><button title={t('editor.keyUp')} onclick={() => ed.addKey('key_up')}><Icon name="arrow-up-from-line" size={12} /><span class="btn-label">{t('editor.keyUp')}</span></button></div>
        </section>
        </div>
        <div class="action-section wait-section">
          <h3><Icon name="repeat" size={14} /><span>{t('editor.waitLoop')}</span></h3>
          <section class="inline"><span class="side">{t('editor.wait')}</span>
            <input class="input" type="number" min="1" aria-label={t('editor.waitMs')} bind:value={ed.builder.delay} /><span class="muted">{t('editor.ms')}</span>
            <button onclick={() => ed.addDelay()}><Icon name="timer" size={12} />{t('editor.wait')}</button></section>
          <section class="inline loop-row"><span class="side">{t('editor.loop')}</span>
            <input class="input" type="number" min="0" title={t('editor.zeroInfinite')} aria-label={t('editor.loopCount')} bind:value={ed.builder.loop} />
            <button onclick={() => ed.addLoop()}><Icon name="repeat" size={12} />{t('editor.startLoop')}</button><button onclick={() => ed.addSimple('loop_end')}><Icon name="circle-stop" size={12} />{t('editor.endLoop')}</button></section>
          </div>

        <div class="action-section">
        <section>
          <h3><Icon name="key" size={14} /><span>{t('editor.lock')}</span></h3>
          <div class="button-grid">{#each locks as [label, type, icon] (type)}<button title={label} onclick={() => ed.addSimple(type)}><Icon name={icon} size={12} /><span class="btn-label">{label}</span></button>{/each}</div>
        </section>
        </div>

        </div>
      </div>
      </div>
      <div class="card action-list">
        <h3><Icon name="list" size={14} /><span>{t('editor.actions')}</span></h3>
        <div class="list" class:dragging={drag !== null} class:empty={sc.actions.length === 0} role="listbox" aria-label={t('editor.actions')} bind:this={listEl}>
          {#each sc.actions as a, i (i)}
            <div class="action-row" class:selected={ed.selected === i} role="option" aria-selected={ed.selected === i} tabindex="0"
              onclick={(e) => { if (!(e.target as Element).closest('.grip')) ed.selectAction(i); }} ondblclick={() => ed.editSelected()}
              onkeydown={(e) => { if (e.key === 'Enter') ed.editSelected(); else if (e.key === ' ') { e.preventDefault(); ed.selectAction(i); } }}>
              <span class="grip" role="button" tabindex="-1" aria-label={t('editor.dragReorder')} title={t('editor.dragReorder')}
                onpointerdown={(e) => startDrag(e, i)} ondblclick={(e) => e.stopPropagation()}><Icon name="grip-vertical" size={14} /></span>
              <span class="num">{num(i)}</span><span class="ellip">{ed.labels[i] ?? a.type}</span>
            </div>
          {/each}
          {#if !drag}<div class="caret-line" data-index={caret} bind:this={caretEl} style="top:{caretTop}px"></div>{/if}
          {#if indicatorTop !== null}<div class="drop-line" style="top:{indicatorTop}px"></div>{/if}
        </div>
        <div class="action-tools">
          <button disabled={ed.selected < 0} onclick={() => ed.editSelected()}><Icon name="pencil" />{t('common.edit')}</button>
          <button disabled={ed.selected < 0} onclick={() => ed.deleteSelected()}><Icon name="trash-2" />{t('common.delete')}</button>
          <button disabled={ed.selected <= 0} onclick={() => ed.move(-1)}><Icon name="arrow-up" />{t('editor.up')}</button>
          <button disabled={ed.selected < 0 || ed.selected >= sc.actions.length - 1} onclick={() => ed.move(1)}><Icon name="arrow-down" />{t('editor.down')}</button>
        </div>
      </div>
    </div>

    <div class="editor-foot"><button data-testid="editor-raw-json" onclick={() => ed.openRaw()}><Icon name="braces" />{t('editor.rawJSON')}</button><span class="spacer"></span>
      <button class="primary" onclick={() => ed.requestClose()}><Icon name="x" />{t('common.close')}</button></div>
  </main>
  <ActionDialog {ed} />
  <RawEditorDialog {ed} />
  <ConflictDialog {ed} />
  <DiscardDialog {ed} />
{/if}

<style>
  .page-head { position: relative; }
  .save-toast { position: absolute; top: 0; left: 150px; right: 180px; height: 24px; display: flex; align-items: center; gap: 8px; padding: 0 4px 0 8px; border: 1px solid var(--danger); border-radius: 5px; background: var(--surface); color: var(--text); box-shadow: 0 2px 8px #0003; font-size: 12px; line-height: 16px; z-index: 1001; }
  .save-toast strong { flex: none; font-weight: var(--w-title); white-space: nowrap; }
  .save-reason { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .save-toast button { flex: none; min-height: 18px; height: 18px; padding: 0 2px; }
</style>
