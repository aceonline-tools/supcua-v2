<script lang="ts">
  import Icon from './Icon.svelte';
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
  const groupNames = $derived(ed.groups);
  const sc = $derived(ed.script);
  const num = (i: number) => String(i + 1).padStart(2, '0');
  const mouseButtons: [string, string, IconName][] = [
    ['Left Click', 'mouse_left_click', 'mouse-left'], ['Right Click', 'mouse_right_click', 'mouse-right'], ['Left Double', 'mouse_left_double', 'mouse-pointer-click'],
    ['Right Double', 'mouse_right_double', 'mouse-pointer-click'], ['Left Down', 'mouse_left_down', 'arrow-down-to-line'], ['Right Down', 'mouse_right_down', 'arrow-down-to-line'],
    ['Left Up', 'mouse_left_up', 'arrow-up-from-line'], ['Right Up', 'mouse_right_up', 'arrow-up-from-line'], ['Store Pos', 'mouse_store_pos', 'map-pin'], ['Move Stored', 'mouse_move_stored', 'locate-fixed'],
  ];
  const locks: [string, string, IconName][] = [
    ['Lock Mouse', 'lock_mouse', 'mouse-off'], ['Unlock Mouse', 'unlock_mouse', 'mouse'], ['Lock Keyboard', 'lock_keyboard', 'keyboard-off'], ['Unlock Keyboard', 'unlock_keyboard', 'keyboard'],
  ];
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
        <h1>{ed.isNew ? 'New Script' : 'Edit Script'}</h1>
        <p class="ellip">{sc.name}{#if sc.group}<span class="muted">&nbsp;/ {sc.group}</span>{/if}</p>
      </div>
      <span class="indicator" class:ok={ed.indicator.saved} role="status">{ed.indicator.saved ? '✓' : '●'} {ed.indicator.text}</span>
      {#if ed.saveError}
        <div class="save-toast" role="alert" title={ed.saveError}>
          <strong>Script not saved</strong><span class="save-reason">{ed.saveError}</span>
          <button aria-label="Dismiss save error" onclick={() => ed.saveError = null}><Icon name="x" /></button>
        </div>
      {/if}
    </div>

    <div class="editor-grid">
      <div class="editor-col script-col">
        <div class="card editor-card">
          <h3>Script</h3>
          <div class="field"><label for="ed-name">Name:</label>
            <input id="ed-name" class="input full" bind:value={sc.name} oninput={() => ed.markDirty()} /></div>
          <div class="field"><label for="ed-group">Group:</label>
            <GroupCombobox id="ed-group" bind:value={sc.group} options={groupNames} onchange={() => ed.markDirty()} /></div>
          <div class="field"><label for="ed-enabled">Enabled:</label>
            <label class="hit"><input id="ed-enabled" class="cb" type="checkbox" bind:checked={sc.enabled} onchange={() => ed.markDirty()} /></label></div>
          <div class="field"><span class="lbl" id="rm">Run Mode:</span>
            <div class="radio-line" role="radiogroup" aria-labelledby="rm">
              <label><input type="radio" value="once" bind:group={sc.run_mode} onchange={() => ed.markDirty()} /> Once</label>
              <label><input type="radio" value="infinite" bind:group={sc.run_mode} onchange={() => ed.markDirty()} /> Infinite</label>
            </div></div>
          <div class="field"><span class="lbl" id="hm">Hotkey Mode:</span>
            <div class="radio-line" role="radiogroup" aria-labelledby="hm">
              <label><input type="radio" value="toggle" bind:group={sc.hotkey_mode} onchange={() => ed.markDirty()} /> Toggle</label>
              <label><input type="radio" value="separate" bind:group={sc.hotkey_mode} onchange={() => ed.markDirty()} /> Separate</label>
            </div></div>
          {#if sc.hotkey_mode === 'toggle'}
            <div class="field"><span class="lbl">Toggle Hotkey (click &amp; press keys)</span>
              <HotkeyInput label="Toggle hotkey" hotkey={hk('toggle')} capturing={ed.capturing === 'toggle'}
                onstart={() => ed.startCapture('toggle')} oncancel={() => ed.cancelCapture()} onclear={() => ed.clearHotkey('toggle')} /></div>
          {:else}
            <div class="field"><span class="lbl">Start / Stop Hotkeys (click &amp; press keys)</span>
              <div class="hotkey-pair"><div class="inline"><span>Start:</span>
                <HotkeyInput label="Start hotkey" hotkey={hk('start')} capturing={ed.capturing === 'start'}
                  onstart={() => ed.startCapture('start')} oncancel={() => ed.cancelCapture()} onclear={() => ed.clearHotkey('start')} /></div>
              <div class="inline"><span>Stop:</span>
                <HotkeyInput label="Stop hotkey" hotkey={hk('stop')} capturing={ed.capturing === 'stop'}
                  onstart={() => ed.startCapture('stop')} oncancel={() => ed.cancelCapture()} onclear={() => ed.clearHotkey('stop')} /></div></div></div>
          {/if}
          <div class="muted small">Click the hotkey field, then press your shortcut.</div>
        </div>
      </div>
      <div class="editor-col add-col card editor-card builder">
        <h3>Add action</h3>
        <div class="add-column mouse-column">
        <div class="action-section">
        <section>
          <h3>Mouse</h3>
          <div class="inline" style:margin-bottom="8px"><span>X: {ed.mouse.x}</span><span>Y: {ed.mouse.y}</span><span class="spacer"></span>
            <button onclick={() => ed.addMouseMove()}><Icon name="move" size={12} />Move</button></div>
          <div class="button-grid">{#each mouseButtons as [label, type, icon] (type)}<button title={label} onclick={() => ed.addSimple(type)}><Icon name={icon} size={12} /><span class="btn-label">{label}</span></button>{/each}</div>
          <div class="muted small tight">Press {store.settings?.capture_hotkey ?? 'P'} to capture cursor position</div>
        </section>
        </div>
        <div class="action-section">
        <section>
          <h3>Lock</h3>
          <div class="button-grid">{#each locks as [label, type, icon] (type)}<button title={label} onclick={() => ed.addSimple(type)}><Icon name={icon} size={12} /><span class="btn-label">{label}</span></button>{/each}</div>
        </section>
        </div>
        </div>
        <div class="add-column key-column">
        <div class="action-section keyboard-section">
        <section>
          <h3>Keyboard</h3>
          <div class="inline" style:margin-bottom="6px">
            <button type="button" class="input hk-field" class:capturing={ed.capturing === 'key'} aria-label="Key"
              onclick={() => ed.startKeyCapture()}><Icon name="keyboard" />{#if ed.capturing === 'key'}<span class="accent">Press a key…</span>{:else if ed.builder.key}<span class="capture-text">{ed.builder.key}</span>{:else}<span class="muted">Click &amp; press key</span>{/if}</button>
            <button onclick={() => ed.addKey('key_press')}><Icon name="corner-down-left" size={12} />Press</button>
          </div>
          <div class="button-grid"><button title="Key Down" onclick={() => ed.addKey('key_down')}><Icon name="arrow-down-to-line" size={12} /><span class="btn-label">Key Down</span></button><button title="Key Up" onclick={() => ed.addKey('key_up')}><Icon name="arrow-up-from-line" size={12} /><span class="btn-label">Key Up</span></button></div>
        </section>
        </div>
        <div class="action-section wait-section">
          <h3>Wait &amp; Loop</h3>
          <section class="inline"><span class="side">Wait</span>
            <input class="input" type="number" min="1" aria-label="Wait ms" bind:value={ed.builder.delay} /><span class="muted">ms</span>
            <button onclick={() => ed.addDelay()}><Icon name="timer" size={12} />Wait</button></section>
          <section class="inline loop-row"><span class="side">Loop</span>
            <input class="input" type="number" min="0" title="0 = infinite" aria-label="Loop count" bind:value={ed.builder.loop} />
            <button onclick={() => ed.addLoop()}><Icon name="repeat" size={12} />Start Loop</button><button onclick={() => ed.addSimple('loop_end')}><Icon name="circle-stop" size={12} />End Loop</button></section>
          </div>

        </div>
      </div>
      <div class="card action-list">
        <h3>Actions</h3>
        <div class="list" class:dragging={drag !== null} class:empty={sc.actions.length === 0} role="listbox" aria-label="Actions" bind:this={listEl}>
          {#each sc.actions as a, i (i)}
            <div class="action-row" class:selected={ed.selected === i} role="option" aria-selected={ed.selected === i} tabindex="0"
              onclick={() => ed.selectAction(i)} ondblclick={() => ed.editSelected()}
              onkeydown={(e) => { if (e.key === 'Enter') ed.editSelected(); else if (e.key === ' ') { e.preventDefault(); ed.selectAction(i); } }}>
              <span class="grip" role="button" tabindex="-1" aria-label="Drag to reorder" title="Drag to reorder"
                onpointerdown={(e) => startDrag(e, i)} ondblclick={(e) => e.stopPropagation()}><Icon name="grip-vertical" size={14} /></span>
              <span class="num">{num(i)}</span><span class="ellip">{ed.labels[i] ?? a.type}</span>
            </div>
          {/each}
          {#if !drag}<div class="caret-line" data-index={caret} bind:this={caretEl} style="top:{caretTop}px"></div>{/if}
          {#if indicatorTop !== null}<div class="drop-line" style="top:{indicatorTop}px"></div>{/if}
        </div>
        <div class="action-tools">
          <button disabled={ed.selected < 0} onclick={() => ed.editSelected()}><Icon name="pencil" />Edit</button>
          <button disabled={ed.selected < 0} onclick={() => ed.deleteSelected()}><Icon name="trash-2" />Delete</button>
          <button disabled={ed.selected <= 0} onclick={() => ed.move(-1)}><Icon name="arrow-up" />Up</button>
          <button disabled={ed.selected < 0 || ed.selected >= sc.actions.length - 1} onclick={() => ed.move(1)}><Icon name="arrow-down" />Down</button>
        </div>
      </div>
    </div>

    <div class="editor-foot"><button onclick={() => ed.openRaw()}><Icon name="braces" />Raw JSON</button><span class="spacer"></span>
      <button class="primary" onclick={() => ed.requestClose()}><Icon name="x" />Close</button></div>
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
