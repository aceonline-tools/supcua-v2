import { layoutSwitchGesture } from './chord';
import { isBareTypable } from './hotkeyAdvice';
import { t, i18n, toErrorRef, type ErrorRef, type MsgId } from '../i18n';
import { describeEditorAction } from './format';
import { pickableScripts, type ScriptRefInfo } from './scriptRefs';
import { saveErrorMessage } from './saveError';
import { ApiError, type Client } from '../api/client';
import { resolveDefaults, validMs, type MsKind } from './editorDefaults';
import type { EditorDefaultsDTO } from '../api/types';
import { canonKey, recordEvent, sequenceOf, toKeyPressPayload, type KeyPressAction, type KeyStroke } from './keySequence';
import type { Action, ActionSpec, CaptureEndReason, CloseDecision, HotkeyConflict, HotkeyField, Script } from '../api/types';
import { CheckpointSender, draftBytes, MAX_DRAFT_BYTES } from './checkpoint';
import { dropIndex, insertIndex } from './reorder';
import { pageGen } from './role';

export interface EditorHost {
  error: ErrorRef | null;
  scripts: { id: string; name: string }[];
  editorDefaults?: Partial<EditorDefaultsDTO> | null;
  settings?: { os_layout_switch?: readonly string[] } | null;
}

type SaveResult = 'ok' | 'stale' | 'conflict' | 'name' | 'failed';
const MAX_SAVE_PASSES = 5;
export const GUARD_PING_MS = 1000;
type CaptureEventName = 'hotkey' | 'key' | 'mouse' | 'ended';
export type Capturing = HotkeyField | 'key' | 'keys' | null;

export interface ActionDialogState {
  index: number;
  action: Action;
  spec: ActionSpec;
  base?: Action;
}

export const FIELD_LABEL = { toggle_hotkey: 'editor.fieldToggle', start_hotkey: 'editor.fieldStart', stop_hotkey: 'editor.fieldStop' } as const;

export class EditorStore {
  sessionId = $state<string | null>(null);
  script = $state<Script | null>(null);
  catalog = $state<ActionSpec[]>([]);
  private englishLabels = $state<string[]>([]);
  labels = $derived.by(() => {
    const base = i18n.lang === 'en' ? this.englishLabels : (this.script?.actions.map((a) => describeEditorAction(a)) ?? []);
    return (this.script?.actions ?? []).map((a, i) => (a.type === 'run_script' ? describeEditorAction(a, (id) => this.scriptName(id)) : base[i] ?? a.type));
  });

  /** The current name of a referenced script (follows renames); empty-looking targets read as missing. */
  scriptName(id: string | undefined): string { if (!id) return t('editor.scriptChoose'); return this.scriptList.find((s) => s.id === id)?.name ?? t('editor.scriptMissing'); }
  scriptMissing(id: string | undefined): boolean { return !!id && !this.scriptList.some((s) => s.id === id); }
  /** Scripts offered by a Script row: all but this one and the ones that run it; the row's own target stays listed. */
  scriptChoices(current: string | undefined): ScriptRefInfo[] {
    const all = this.scriptList;
    const list = pickableScripts(all, this.script?.id ?? '');
    const own = all.find((s) => s.id === current);
    return own && !list.some((s) => s.id === own.id) && own.id !== this.script?.id ? [...list, own] : list;
  }
  selected = $state(-1);
  dirty = $state(false);
  saveFailed = $state(false);
  private saveFailure = $state.raw<{ error: unknown; script: Script } | null>(null);
  get saveError(): string | null { return this.saveFailure ? saveErrorMessage(this.saveFailure.error, this.saveFailure.script) : null; }
  set saveError(value: null) { this.saveFailure = value; }
  mouse = $state({ x: 0, y: 0 });
  private remembered = $state<Partial<EditorDefaultsDTO>>({});
  get defaults(): EditorDefaultsDTO { return resolveDefaults(this.app.editorDefaults, this.remembered); }
  private remember(kind: MsKind, value: unknown): void {
    if (!validMs(kind, value) || this.defaults[kind] === value) return;
    this.remembered[kind] = value;
    void this.api.call('settings.setEditorDefaults', { [kind]: value }).catch((e) => console.warn(`editor: remembering ${kind}=${value} was not persisted`, e));
  }
  rememberKeyDelay(value: unknown): void { this.remember('key_delay_ms', value); }
  private fresh = new WeakSet<object>();
  /** True for rows added in this editor session: only those start from the remembered defaults. */
  isFresh(i: number): boolean { const a = this.script?.actions[i]; return !!a && this.fresh.has(a); }
  builder = $state({ key: '', delay: 100, loop: 1 });
  capturing = $state<Capturing>(null);
  recordMods = $state<string[]>([]);
  private recordNoteRef = $state<{ id: MsgId; key?: string } | null>(null);
  get recordNote(): string { const ref = this.recordNoteRef; return ref ? ref.id === 'editor.unsupportedKey' ? t('editor.unsupportedKey', { key: ref.key ?? '' }) : t('editor.maximumKeys') : ''; }
  conflicts = $state<HotkeyConflict[] | null>(null);
  actionDialog = $state<ActionDialogState | null>(null);
  raw = $state<{ text: string; error: MsgId | '' } | null>(null);
  isNew = $state(false);
  groups = $state<string[]>([]);
  /** Saved scripts (with the scripts each runs) as of the editor's open: the Script action's candidates and names. */
  scriptList = $state<ScriptRefInfo[]>([]);
  private closing = false;
  private guardPromise: Promise<void> | null = null;
  private rev = 0;
  private savedRev = 0;
  private baseRev = 0;
  private nameError: 'NAME_EMPTY' | 'NAME_TAKEN' | null = null;
  private conflictWaiter: ((override: boolean) => void) | null = null;
  private discardWaiter: ((discard: boolean) => void) | null = null;
  private pingTimer: ReturnType<typeof setInterval> | null = null;
  private pingBusy = false;
  private checkpoint = new CheckpointSender(() => this.sendCheckpoint());
  private discardOpen = $state(false);
  private discardFailure = $state.raw<{ error: unknown; script: Script } | null>(null);
  get discardPrompt(): string | null { return this.discardOpen ? this.discardFailure ? saveErrorMessage(this.discardFailure.error, this.discardFailure.script) : t('editor.saveTooFast') : null; }
  set discardPrompt(value: null) { this.discardOpen = false; this.discardFailure = null; }
  // Host-side capture is single-mode (bridge/capture.go). Every start returns a monotonic capture_id and
  // every capture event carries one; only events for the current capture are acted on. Transitions are
  // serialized on `chain`, and events that arrive while a start is in flight are buffered until its
  // capture_id is known.
  private curId: number | null = null;
  private curKind: 'mouse' | 'hotkey' | 'key' | null = null;
  private lastId = 0;
  private starting = false;
  private buffered: { name: CaptureEventName; e: any }[] = [];
  private chain: Promise<unknown> = Promise.resolve();
  private needResume = false;
  // Capture intent (`capturing`) belongs to one request (`capturingOp`) and is set only when that request's
  // queued transition runs, so an earlier completion can never clear a later request's intent.
  private opSeq = 0;
  private curOp: number | null = null;
  private capturingOp: number | null = null;
  private lastReqOp = 0;
  private pendingStarts = 0;

  constructor(private api: Client, private app: EditorHost) {
    api.on('capture.hotkey', (e) => this.onCaptureEvent('hotkey', e));
    api.on('capture.key', (e) => this.onCaptureEvent('key', e));
    api.on('capture.mouse', (e) => this.onCaptureEvent('mouse', e));
    api.on('capture.ended', (e) => this.onCaptureEvent('ended', e));
    api.on('editor.reset', (e) => this.onReset(e.session_id));
    api.on('editor.closeRequested', (e) => this.onCloseRequested(e));
    if (typeof window !== 'undefined') window.addEventListener('focus', () => this.onActivated());
  }

  get indicator(): { saved: boolean; text: string } {
    const sc = this.script;
    if (!sc) return { saved: true, text: t('editor.saved') };
    const name = sc.name.trim();
    if (!name) return { saved: false, text: t('editor.nameRequired') };
    if (this.app.scripts.some((x) => x.id !== sc.id && x.name.toLowerCase() === name.toLowerCase())) return { saved: false, text: t('editor.nameTaken') };
    if (this.nameError) return { saved: false, text: this.nameError === 'NAME_EMPTY' ? t('editor.nameRequired') : t('editor.nameTaken') };
    if (this.saveFailed) return { saved: false, text: t('editor.saveFailed') };
    return this.dirty ? { saved: false, text: t('editor.notSaved') } : { saved: true, text: t('editor.saved') };
  }

  // The editor window's session: the host decides which script (editor.openWindow) and the page only
  // attaches to it.
  // Mouse capture starts off the measure's critical path, but the window is only revealed once it did.
  captureReady: Promise<void> = Promise.resolve();

  async open(): Promise<boolean> {
    if (this.sessionId) return true;
    try {
      const r = await this.api.call('editor.open', { id: null }); // the host's pending id decides which script
      this.sessionId = r.sessionId;
      this.script = r.script;
      this.catalog = r.catalog;
      this.isNew = r.isNew === true;
      this.groups = r.groups ?? [];
      this.scriptList = r.scripts ?? [];
      this.rev = this.savedRev = this.baseRev = r.revision ?? 0;
      this.dirty = false;
    } catch (e) {
      this.app.error = e instanceof ApiError ? toErrorRef(e) : { code: 'INTERNAL', field: 'editorOpen' };
      return false;
    }
    await this.refreshLabels();
    this.captureReady = this.enqueue(() => this.doResume());
    return true;
  }

  markDirty(): void {
    this.rev++;
    this.dirty = true;
    this.saveFailed = false;
    this.saveError = null;
    this.nameError = null;
    this.checkpoint.touch();
  }

  private async sendCheckpoint(): Promise<void> {
    const sid = this.sessionId;
    if (!sid || !this.script || !this.dirty || this.closing) return;
    const revision = this.rev;
    const script = $state.snapshot(this.script);
    if (draftBytes(script) > MAX_DRAFT_BYTES) return;
    try {
      await this.api.call('editor.checkpoint', { sessionId: sid, revision, script });
    } catch (e) {
      if (e instanceof ApiError && ['EDITOR_CLOSED', 'STALE_GEN', 'SHUTTING_DOWN', 'SESSION_CLOSING'].includes(e.code)) this.checkpoint.stop();
    }
  }

  private async refreshLabels(): Promise<void> {
    if (!this.script) return;
    try {
      this.englishLabels = await this.api.call('editor.describeActions', { actions: $state.snapshot(this.script.actions) });
    } catch {
      this.englishLabels = this.script.actions.map((a) => a.type);
    }
  }

  private async changed(): Promise<void> {
    this.markDirty();
    await this.refreshLabels();
  }

  get insertAt(): number { return insertIndex(this.selected, this.script?.actions.length ?? 0); }

  async insert(action: Action, position?: number): Promise<void> {
    if (!this.script) return;
    const at = position === undefined ? this.insertAt : Math.max(0, Math.min(position, this.script.actions.length));
    this.script.actions.splice(at, 0, action);
    this.fresh.add(this.script.actions[at]);
    this.selected = at;
    await this.changed();
  }

  addSimple(type: string): Promise<void> { return this.insert({ type }); }
  addMouseMove(): Promise<void> { return this.insert({ type: 'mouse_move', x: this.mouse.x, y: this.mouse.y }); }
  async addKey(type: 'key_press' | 'key_down' | 'key_up'): Promise<void> { if (this.builder.key) await this.insert({ type, key: this.builder.key }); }
  async addDelay(): Promise<void> { if (this.builder.delay > 0) await this.insert({ type: 'delay', ms: Math.trunc(this.builder.delay) }); }
  addLoop(): Promise<void> { return this.insert({ type: 'loop', count: Math.max(0, Math.trunc(this.builder.loop)) }); }

  selectAction(i: number): void {
    if (this.pendingKey) void this.cancelCapture();
    this.selected = i;
  }

  // Inline editing: `actionDialog` is the live draft of the selected row. Committed drafts are mirrored into the
  // script in place (identity stays stable) so capture plumbing that targets the row keeps working.
  private inlineFor: object | null = null;
  // Bumped by revertInline so the inline editor drops every local draft field (typed text, delay text, errors).
  draftRev = $state(0);

  syncInline(i: number): void {
    const a = this.script?.actions[i];
    if (a && this.inlineFor === a) return;
    if (this.actionDialog && !this.pendingKey && (this.capturing === 'key' || this.capturing === 'keys' || this.capturePending())) void this.cancelCapture();
    const spec = this.catalog.find((c) => c.type === a?.type);
    this.inlineFor = a ?? null;
    if (!a || !spec || spec.params.length === 0 || (a.type === 'mouse_move' && a.source === 'found')) { this.actionDialog = null; return; }
    this.actionDialog = { index: i, action: structuredClone($state.snapshot(a)), spec, base: structuredClone($state.snapshot(a)) };
  }

  async commitInline(next: Action, remember = true): Promise<void> {
    const t = this.inlineFor as Record<string, unknown> | null;
    if (!t) return;
    if (remember) {
      const n = next as unknown as Record<string, unknown>;
      if (next.type === 'delay' && n.ms !== t.ms) this.remember('wait_ms', n.ms);
      else if (next.type === 'wait_for_image' && n.timeout_ms !== t.timeout_ms) this.remember('other_ms', n.timeout_ms);
    }
    for (const k of Object.keys(t)) delete t[k];
    Object.assign(t, next);
    await this.changed();
  }

  revertInline(): void {
    const d = this.actionDialog;
    if (!d?.base) return;
    if (this.capturing === 'key' || this.capturing === 'keys' || this.capturePending()) void this.cancelCapture();
    const base = $state.snapshot(d.base) as Action;
    d.action = structuredClone(base);
    this.draftRev++;
    void this.commitInline(structuredClone(base), false);
  }

  async deleteSelected(): Promise<void> {
    const sc = this.script;
    if (!sc || this.selected < 0 || this.selected >= sc.actions.length) return;
    sc.actions.splice(this.selected, 1);
    this.selected = Math.min(this.selected, sc.actions.length - 1);
    await this.changed();
  }

  async move(delta: -1 | 1): Promise<void> {
    const sc = this.script;
    const from = this.selected;
    const to = from + delta;
    if (!sc || from < 0 || to < 0 || to >= sc.actions.length) return;
    [sc.actions[from], sc.actions[to]] = [sc.actions[to], sc.actions[from]];
    this.selected = to;
    await this.changed();
  }

  async moveTo(from: number, gap: number): Promise<void> {
    const sc = this.script;
    if (!sc || from < 0 || from >= sc.actions.length) return;
    const to = dropIndex(from, Math.max(0, Math.min(sc.actions.length, gap)));
    if (to === from) return;
    const [a] = sc.actions.splice(from, 1);
    sc.actions.splice(to, 0, a);
    this.selected = to;
    await this.changed();
  }

  private enqueue(fn: () => Promise<void>): Promise<void> {
    const run = this.chain.then(fn);
    this.chain = run.catch(() => {});
    return run.catch(() => {});
  }

  private async doStart(kind: 'mouse' | 'hotkey' | 'key', call: () => Promise<{ capture_id: number }>, op = ++this.opSeq): Promise<boolean> {
    const sid = this.sessionId;
    this.lastId = Math.max(this.lastId, this.curId ?? 0);
    this.curId = null;
    this.curKind = null;
    this.curOp = null;
    this.starting = true;
    this.buffered = [];
    try {
      const r = await call();
      if (this.sessionId !== sid) { this.starting = false; this.buffered = []; return false; }
      this.curId = r.capture_id;
      this.curKind = kind;
      this.curOp = op;
      this.lastId = Math.max(this.lastId, r.capture_id);
      if (this.abortedOps.delete(op)) {
        // Aborted while the start was in flight: nothing buffered or arriving later is applied; the queued stop ends the host capture.
        this.starting = false;
        this.buffered = [];
        return true;
      }
    } catch {
      this.abortedOps.delete(op);
      this.starting = false;
      this.buffered = [];
      if (this.capturingOp === op) { this.capturing = null; this.capturingOp = null; }
      if (this.pendingOp === op) this.dropPending();
      return false;
    }
    this.starting = false;
    const pending = this.buffered;
    this.buffered = [];
    for (const b of pending) if (b.e.capture_id === this.curId) this.apply(b.name, b.e);
    return true;
  }

  // Stops only the capture the caller scheduled the stop for (by id, or by the request that started it).
  private async doStop(sid: string | null, match: { id?: number; op?: number }): Promise<void> {
    const id = this.curId;
    if (!sid || sid !== this.sessionId || id === null) return;
    if (match.id !== undefined && match.id !== id) return;
    if (match.op !== undefined && match.op !== this.curOp) return;
    await this.api.call('capture.stop', { sessionId: sid, capture_id: id }).catch(() => {});
    if (this.curId === id) { this.curId = null; this.curKind = null; this.curOp = null; }
  }

  private async doResume(): Promise<void> {
    const sessionId = this.sessionId;
    if (!sessionId || this.closing || this.curId !== null || this.starting) return;
    this.needResume = false;
    await this.doStart('mouse', () => this.api.call('capture.mouse.start', { sessionId }));
  }

  private stopAndResume(match: { id?: number; op?: number }): Promise<void> {
    const sid = this.sessionId;
    return this.enqueue(async () => {
      await this.doStop(sid, match);
      await this.doResume();
    });
  }

  private requestStart(kind: 'hotkey' | 'key', intent: Capturing, call: (sessionId: string) => Promise<{ capture_id: number }>): Promise<void> {
    const sid = this.sessionId;
    if (!sid) return Promise.resolve();
    const op = ++this.opSeq;
    this.lastReqOp = op;
    this.pendingStarts++;
    return this.enqueue(async () => {
      this.pendingStarts--;
      this.keysOps.delete(op);
      if (this.abortedOps.delete(op)) return;
      if (this.sessionId !== sid) { if (this.pendingOp === op) this.dropPending(); return; }
      this.capturing = intent;
      this.capturingOp = op;
      if (!(await this.doStart(kind, () => call(sid), op))) await this.doResume();
    });
  }

  startCapture(field: HotkeyField): Promise<void> {
    this.hotkeyAdvisory = null;
    this.layoutAdvisory = null;
    this.dropPending();
    return this.requestStart('hotkey', field, (sessionId) => this.api.call('capture.hotkey.start', { sessionId, field }));
  }

  // A keyboard row appears at once, selected and recording, but only as a pending row: it lives outside script.actions
  // (so no save, autosave or checkpoint can ever carry a keyless action) until it has its key.
  pendingKey = $state<'key_press' | 'key_down' | 'key_up' | null>(null);
  pendingAt = $state(0);
  pendingKeys = $state<KeyStroke[]>([]);
  private pendingPrevSel = -1;
  // The capture request that owns the pending row: only a fence, failure or event of that very op may settle it.
  private pendingOp: number | null = null;

  addKeyed(type: 'key_press' | 'key_down' | 'key_up'): Promise<void> {
    this.dropPending();
    this.pendingAt = this.insertAt;
    this.pendingPrevSel = this.selected;
    this.pendingKeys = [];
    this.selected = -1;
    this.pendingKey = type;
    const before = this.opSeq;
    const started = type === 'key_press' ? this.startKeyRecording(true) : this.startKeyCapture(true);
    if (this.opSeq > before) this.pendingOp = this.opSeq; else this.dropPending();
    return started;
  }

  get addingKey(): boolean { return this.pendingKey !== null && (this.capturing === 'key' || this.capturing === 'keys' || this.capturePending()); }

  private dropPending(): void {
    if (!this.pendingKey) return;
    this.pendingKey = null;
    this.pendingKeys = [];
    this.pendingOp = null;
    if (this.selected === -1) this.selected = Math.min(this.pendingPrevSel, (this.script?.actions.length ?? 0) - 1);
  }

  private commitPending(downUpKey?: string): void {
    const type = this.pendingKey;
    if (!type) return;
    let action: Action;
    if (type === 'key_press') {
      const keys = $state.snapshot(this.pendingKeys) as KeyStroke[];
      if (!keys.length) { void this.cancelCapture(); return; }
      action = toKeyPressPayload({ type: 'key_press' } as KeyPressAction, keys, this.defaults.key_delay_ms);
    } else action = { type, key: downUpKey ?? '' };
    const at = this.pendingAt;
    this.pendingKey = null;
    this.pendingKeys = [];
    this.pendingOp = null;
    this.capturing = null;
    this.capturingOp = null;
    void this.stopAndResume({ id: this.curId ?? undefined });
    void this.insert(action, at);
  }

  private onPendingKey(key: string, mods?: string[] | null): void {
    const type = this.pendingKey;
    const n = canonKey(key);
    if (!type || n === 'escape' || n === 'esc') { void this.cancelCapture(); return; }
    if (type !== 'key_press') { this.commitPending(n); return; }
    const r = recordEvent({ keys: this.pendingKeys, mods: this.recordMods }, key, mods);
    this.recordNoteRef = r.ignored ? (r.stop ? { id: 'editor.maximumKeys' } : { id: 'editor.unsupportedKey', key }) : null;
    this.pendingKeys = r.keys;
    this.recordMods = r.mods;
    if (r.stop) this.commitPending();
  }

  startKeyCapture(pending = false): Promise<void> {
    if (!pending) this.dropPending();
    return this.requestStart('key', 'key', (sessionId) => this.api.call('capture.key.start', { sessionId }));
  }

  // Records a key sequence into the open key_press dialog; the host keeps streaming key-downs
  // until Esc / Stop, and global hotkeys stay suspended for the whole capture.
  startKeyRecording(pending = false): Promise<void> {
    if (!pending) this.dropPending();
    this.recordMods = [];
    this.recordNoteRef = null;
    const a = this.actionDialog?.action as KeyPressAction | undefined;
    this.keysOps.add(this.opSeq + 1);
    this.recordBackup = !pending && a?.type === 'key_press' ? { keys: a.keys ? structuredClone($state.snapshot(a.keys)) : undefined, key: a.key } : null;
    return this.requestStart('key', 'keys', (sessionId) => this.api.call('capture.key.start', { sessionId }));
  }

  private recordBackup: { keys?: KeyPressAction['keys']; key?: string } | null = null;

  private keysOps = new Set<number>();
  private abortedOps = new Set<number>();

  // Ends the most recent key recording (queued, starting or active) synchronously: nothing arriving afterwards is
  // applied. Returns its op id, or null (touching nothing) when no key recording is the target.
  private fenceRecording(): number | null {
    let target: number | null = null;
    if (this.pendingStarts > 0 && this.keysOps.has(this.lastReqOp)) { target = this.lastReqOp; this.abortedOps.add(target); }
    else if (this.capturing === 'keys' && this.capturingOp !== null) {
      target = this.capturingOp;
      if (this.starting) this.abortedOps.add(target);
      this.capturing = null;
      this.capturingOp = null;
    }
    if (target !== null) this.recordBackup = null;
    return target;
  }

  // A pending row follows the recording that was just fenced: it keeps the keys recorded so far, or is removed (keyless, or discarded by Esc).
  private settlePending(keep: boolean, op: number): void {
    const type = this.pendingKey;
    if (!type || this.pendingOp !== op) return;
    const keys = $state.snapshot(this.pendingKeys) as KeyStroke[];
    const at = this.pendingAt;
    if (keep && type === 'key_press' && keys.length) {
      this.pendingKey = null;
      this.pendingKeys = [];
      this.pendingOp = null;
      void this.insert(toKeyPressPayload({ type: 'key_press' } as KeyPressAction, keys, this.defaults.key_delay_ms), at);
    } else this.dropPending();
  }

  private stopFenced(op: number): Promise<void> {
    const sid = this.sessionId;
    return this.enqueue(async () => {
      await this.doStop(sid, { op });
      await this.doResume();
    });
  }

  // Outside press: keeps the keys captured so far; unrelated pending captures are left untouched.
  stopRecordingNow(): Promise<void> {
    const op = this.fenceRecording();
    if (op !== null) this.settlePending(true, op);
    return op === null ? Promise.resolve() : this.stopFenced(op);
  }

  // Save: stops the recording and keeps the keys captured so far.
  finishRecording(): Promise<void> {
    const op = this.fenceRecording();
    if (op !== null) this.settlePending(true, op);
    return op === null ? Promise.resolve() : this.stopFenced(op);
  }

  // Esc: restores the keys the row had when recording started, then stops. Other captures are cancelled as before.
  discardRecording(): Promise<void> {
    const a = this.actionDialog?.action as KeyPressAction | undefined;
    const backup = this.recordBackup;
    const op = this.fenceRecording();
    if (op === null) return this.cancelCapture();
    this.settlePending(false, op);
    if (a && backup) {
      if (backup.keys) { a.keys = backup.keys; delete a.key; } else { delete a.keys; if (backup.key !== undefined) a.key = backup.key; }
      this.recordMods = [];
      this.recordNoteRef = null;
    }
    return this.stopFenced(op);
  }

  capturePending(): boolean {
    return this.pendingStarts > 0;
  }

  // Cancels the most recent capture request (queued or active); later requests are unaffected.
  cancelCapture(): Promise<void> {
    this.dropPending();
    if (!this.capturing && this.pendingStarts === 0) return Promise.resolve();
    const sid = this.sessionId;
    const target = this.pendingStarts > 0 ? this.lastReqOp : this.capturingOp ?? this.curOp;
    if (target === null) return Promise.resolve();
    return this.enqueue(async () => {
      if (this.capturingOp === target) { this.capturing = null; this.capturingOp = null; }
      await this.doStop(sid, { op: target });
      await this.doResume();
    });
  }

  onActivated(): void {
    if (this.needResume) void this.enqueue(() => this.doResume());
  }

  // After a close attempt leaves the editor open the host-side capture may have ended unnoticed.
  private reconcile(): void {
    if (!this.sessionId) return;
    if (this.capturing && this.curId === null && !this.starting && this.pendingStarts === 0) { this.capturing = null; this.capturingOp = null; this.dropPending(); }
    void this.enqueue(() => this.doResume());
  }

  private onCaptureEvent(name: CaptureEventName, e: { capture_id: number }): void {
    if (this.starting) {
      if (e.capture_id > this.lastId) this.buffered.push({ name, e });
      return;
    }
    if (e.capture_id !== this.curId) return;
    this.apply(name, e);
  }

  private apply(name: CaptureEventName, e: any): void {
    switch (name) {
      case 'hotkey': return this.onCaptureHotkey(e.field, e.hotkey);
      case 'key': return this.onCaptureKey(e.key, e.mods);
      case 'mouse': return this.onCaptureMouse(e.x, e.y);
      case 'ended': return this.onCaptureEnded(e.reason);
    }
  }

  private onCaptureEnded(reason: CaptureEndReason): void {
    this.dropPending();
    if (this.capturingOp !== null && this.capturingOp === this.curOp) { this.capturing = null; this.capturingOp = null; }
    this.curId = null;
    this.curKind = null;
    this.curOp = null;
    if (!this.sessionId || reason === 'editorClosed') return;
    if (reason === 'blur') { this.needResume = true; return; }
    void this.enqueue(() => this.doResume());
  }

  private onReset(sessionId: string): void {
    if (!this.sessionId || sessionId !== this.sessionId) return;
    this.reset();
    this.app.error = { code: 'INTERNAL', field: 'editorReset' };
  }

  /** Non-blocking: the last recorded hotkey is a bare letter/digit that also fires while typing in game chat. */
  hotkeyAdvisory = $state<{ hotkey: string; key: string } | null>(null);
  /** Non-blocking: the last recorded chord equals an active OS keyboard-layout switch gesture. */
  layoutAdvisory = $state<{ gesture: string } | null>(null);

  clearHotkey(field: HotkeyField): void {
    this.hotkeyAdvisory = null;
    this.layoutAdvisory = null;
    if (!this.script) return;
    this.script[`${field}_hotkey` as const] = null;
    this.markDirty();
  }

  private onCaptureHotkey(field: HotkeyField, hotkey: { modifiers: string[]; key: string } | null): void {
    if (!this.script || this.curKind !== 'hotkey' || this.capturing !== field || this.capturingOp !== this.curOp) return;
    if (!hotkey || hotkey.key.toLowerCase() === 'esc' || hotkey.key.toLowerCase() === 'escape') { void this.cancelCapture(); return; }
    this.script[`${field}_hotkey` as const] = hotkey;
    this.hotkeyAdvisory = isBareTypable(hotkey) ? { hotkey: hotkey.key.toUpperCase(), key: hotkey.key.toUpperCase() } : null;
    const gesture = layoutSwitchGesture(hotkey, this.app.settings?.os_layout_switch);
    this.layoutAdvisory = gesture ? { gesture } : null;
    this.capturing = null;
    this.capturingOp = null;
    this.markDirty();
    void this.stopAndResume({ id: this.curId ?? undefined });
  }

  private onCaptureKey(key: string, mods?: string[] | null): void {
    if (this.pendingKey && this.pendingOp === this.capturingOp && this.curKind === 'key' && (this.capturing === 'key' || this.capturing === 'keys') && this.capturingOp === this.curOp) { this.onPendingKey(key, mods); return; }
    if (this.curKind === 'key' && this.capturing === 'keys' && this.capturingOp === this.curOp) { this.onRecordKey(key, mods); return; }
    if (this.curKind !== 'key' || this.capturing !== 'key' || this.capturingOp !== this.curOp) return;
    if (this.actionDialog) this.actionDialog.action.key = key;
    else this.builder.key = key;
    this.capturing = null;
    this.capturingOp = null;
    void this.stopAndResume({ id: this.curId ?? undefined });
  }

  private onRecordKey(key: string, mods?: string[] | null): void {
    const a = this.actionDialog?.action as KeyPressAction | undefined;
    const esc = canonKey(key);
    if (esc === 'escape' || esc === 'esc') { void this.discardRecording(); return; }
    const r = recordEvent({ keys: a ? sequenceOf(a) : [], mods: this.recordMods }, key, mods);
    if (a) {
      this.recordNoteRef = r.ignored ? (r.stop ? { id: 'editor.maximumKeys' } : { id: 'editor.unsupportedKey', key }) : null;
      a.keys = r.keys;
      delete a.key;
      this.recordMods = r.mods;
    }
    if (r.stop) {
      this.recordBackup = null;
      this.capturing = null;
      this.capturingOp = null;
      void this.stopAndResume({ id: this.curId ?? undefined });
    }
  }

  private onCaptureMouse(x: number, y: number): void {
    if (!this.sessionId || this.curKind !== 'mouse') return;
    const el = typeof document !== 'undefined' ? document.activeElement : null;
    if (el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA')) return;
    this.mouse = { x, y };
  }

  private async save(opts: { override?: boolean; ignore?: boolean } = {}): Promise<SaveResult> {
    if (!this.script || !this.sessionId) return 'failed';
    const sid = this.sessionId;
    if (this.rev === 0) this.rev = 1;
    const snap = this.rev;
    try {
      const r = await this.api.call('editor.save', {
        sessionId: sid, script: $state.snapshot(this.script), snapshotRev: snap,
        ...(opts.override ? { overrideConflicts: true } : {}), ...(opts.ignore ? { ignore_conflicts: true } : {}),
      });
      if (this.sessionId !== sid || !this.script) return 'failed';
      this.saveFailed = false;
      this.saveError = null;
      this.nameError = null;
      this.savedRev = Math.max(this.savedRev, r.savedRev ?? snap);
      if (snap !== this.rev) {
        // Edited while the save was in flight: keep the newer draft, adopt only the persisted identity.
        this.script.id = r.script.id;
        return 'stale';
      }
      this.script = r.script;
      this.dirty = false;
      this.checkpoint.cancel();
      return 'ok';
    } catch (e) {
      if (this.sessionId !== sid) return 'failed';
      if (snap !== this.rev) return 'stale';
      if (e instanceof ApiError && e.code === 'HOTKEY_CONFLICT') {
        this.saveError = null;
        this.conflicts = e.body.conflicts ?? [];
        return 'conflict';
      }
      this.saveFailure = { error: e, script: $state.snapshot(this.script!) };
      if (e instanceof ApiError) {
        if (e.code === 'NAME_EMPTY' || e.code === 'NAME_TAKEN') { this.nameError = e.code; return 'name'; }
      }
      this.saveFailed = true;
      return 'failed';
    }
  }

  private async saveUntilClean(opts: { override?: boolean; ignore?: boolean } = {}): Promise<SaveResult> {
    for (let i = 0; i < MAX_SAVE_PASSES; i++) {
      // An override authorises one save of the draft the user confirmed; after a stale pass the draft changed, so ask again.
      const r = await this.save(i === 0 ? opts : { ...opts, override: false });
      if (r !== 'stale') return r;
    }
    return 'failed';
  }

  // The in-page Close button: ask the host to start the one close path (the same as the window's X).
  requestClose(): Promise<void> {
    return this.api.call('editor.requestClose').then(() => {}, () => {});
  }

  private onCloseRequested(e: { gen: number; sessionId?: string; reason: 'user' | 'app-closing' | 'owner-closing' }): void {
    const mine = pageGen();
    if (mine !== 0 && e.gen !== mine) return;
    if (e.sessionId && this.sessionId && e.sessionId !== this.sessionId) return;
    void this.guard(e.reason === 'app-closing');
  }

  // The guard of a close request (contract §4.3). One save at most per pass; the page never releases the
  // session itself: it only reports saved / discard / cancel with closeDecision.
  guard(shutdown = false): Promise<void> {
    if (this.guardPromise) return this.guardPromise;
    if (!this.sessionId) return Promise.resolve();
    const p = this.runGuard(shutdown).finally(() => { this.guardPromise = null; });
    this.guardPromise = p;
    return p;
  }

  private async runGuard(shutdown: boolean): Promise<void> {
    const sid = this.sessionId;
    if (!sid) return;
    this.closing = true;
    this.checkpoint.cancel();
    let decision: CloseDecision = 'discard';
    try {
      decision = await this.decide(shutdown);
    } finally {
      this.stopPing();
      this.conflicts = null;
      this.discardPrompt = null;
    }
    if (this.sessionId !== sid) return;
    try {
      await this.api.call('editor.closeDecision', { sessionId: sid, decision });
    } catch (e) {
      if (!(e instanceof ApiError) || e.code === 'BAD_REQUEST') { this.app.error = { code: 'INTERNAL', field: 'editorClose' }; decision = 'cancel'; }
    }
    if (decision === 'cancel' || !this.sessionId) {
      this.closing = false;
      this.reconcile();
    }
  }

  private async decide(shutdown: boolean): Promise<CloseDecision> {
    if (!this.dirty) return 'discard';
    let override = false;
    for (;;) {
      const r = await this.saveUntilClean({ override, ignore: shutdown });
      override = false;
      if (r === 'ok') return 'saved';
      const untouched = this.rev === this.baseRev && this.isNew && !this.script?.name.trim();
      if (r === 'name' && untouched) return 'discard';
      if (shutdown) return 'cancel'; // a draft that cannot be saved is recovered by the host (discard + recovery)
      if (r === 'conflict') {
        const yes = await this.waitConflict();
        if (!yes) return 'cancel';
        override = true;
        continue;
      }
      return (await this.waitDiscard()) ? 'discard' : 'cancel';
    }
  }

  private waitConflict(): Promise<boolean> {
    this.startPing();
    return new Promise((resolve) => { this.conflictWaiter = resolve; });
  }

  private waitDiscard(): Promise<boolean> {
    this.discardFailure = this.saveFailure;
    this.discardOpen = true;
    this.startPing();
    return new Promise((resolve) => { this.discardWaiter = resolve; });
  }

  resolveConflict(override: boolean): void {
    // Self and app conflicts cannot be overridden: never authorise a save that the host would refuse.
    const blocked = !!this.conflicts?.some((c) => c.kind === 'self' || c.kind === 'app');
    this.conflicts = null;
    const w = this.conflictWaiter;
    this.conflictWaiter = null;
    w?.(override && !blocked);
  }

  keepEditing(): void {
    this.discardPrompt = null;
    const w = this.discardWaiter;
    this.discardWaiter = null;
    w?.(false);
  }

  discardAndClose(): void {
    if (this.discardPrompt === null) return;
    this.discardPrompt = null;
    const w = this.discardWaiter;
    this.discardWaiter = null;
    w?.(true);
  }

  // guardActive keeps the host's close lease alive (§4.5) only while a guard dialog is open and this page runs.
  private startPing(): void {
    this.stopPing();
    const ping = () => {
      const sid = this.sessionId;
      if (!sid || this.pingBusy) return;
      this.pingBusy = true;
      this.api.call('editor.guardActive', { sessionId: sid }).catch((e) => {
        if (e instanceof ApiError && ['STALE_GEN', 'EDITOR_CLOSED', 'SHUTTING_DOWN'].includes(e.code)) this.stopPing();
      }).finally(() => { this.pingBusy = false; });
    };
    ping();
    this.pingTimer = setInterval(ping, GUARD_PING_MS);
  }

  private stopPing(): void {
    if (this.pingTimer) clearInterval(this.pingTimer);
    this.pingTimer = null;
  }

  private reset(): void {
    this.sessionId = null;
    this.script = null;
    this.catalog = [];
    this.englishLabels = [];
    this.selected = -1;
    this.dirty = false;
    this.saveFailed = false;
    this.saveError = null;
    this.builder = { key: '', delay: 100, loop: 1 };
    this.capturing = null;
    this.pendingKey = null;
    this.pendingKeys = [];
    this.pendingOp = null;
    this.curId = null;
    this.curKind = null;
    this.curOp = null;
    this.capturingOp = null;
    this.pendingStarts = 0;
    this.starting = false;
    this.buffered = [];
    this.needResume = false;
    this.conflicts = null;
    this.hotkeyAdvisory = null;
    this.layoutAdvisory = null;
    this.actionDialog = null;
    this.raw = null;
    this.discardPrompt = null;
    this.conflictWaiter = null;
    this.discardWaiter = null;
    this.stopPing();
    this.checkpoint.cancel();
    this.rev = this.savedRev = this.baseRev = 0;
    this.nameError = null;
    this.closing = false;
  }

  async openRaw(): Promise<void> {
    if (!this.script) return;
    try {
      const r = await this.api.call('editor.toJSON', { script: $state.snapshot(this.script) });
      this.raw = { text: r.text, error: '' };
    } catch { this.app.error = { code: 'INTERNAL', field: 'editorRaw' }; }
  }

  async applyRaw(text: string): Promise<void> {
    if (!this.script) return;
    try {
      const r = await this.api.call('editor.fromJSON', { text });
      this.script = { ...r.script, id: this.script.id };
      this.raw = null;
      this.selected = -1;
      await this.changed();
    } catch {
      if (this.raw) this.raw.error = 'editor.invalidJSON';
    }
  }

  closeRaw(): void { this.raw = null; }
}
