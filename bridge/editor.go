package bridge

import (
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/google/uuid"
	"github.com/yanmad27/supcua-v2/model"
)

const maxJSONText = 1 << 20

// editorSession is the only editor state kept: it lives until editor.close and holds at most the
// last draft whose save failed (for autosave-on-close).
type editorSession struct {
	id       string
	scriptID string
	gen      uint64 // editor window generation (0 for the legacy in-main route)
	draft    *model.Script
	draftRev uint64

	// Guarded by Bridge.mu (editor-window contract §6.1, §6.5).
	lastSavedRev uint64
	dirtyRev     uint64
	checkpoint   *checkpoint
	entry        *model.Script // the newest save payload, published at save entry (§6.5 amendment D)
	entryRev     uint64
	etag         uint64 // the store revision of scriptID this session last saw (open or its own enqueue)

	// Lock-free state: the UI-thread teardown and the bounded recovery must never wait on Bridge.mu.
	closingFlag atomic.Bool // cleanup began: new saves are refused, uncommitted ones rejected
	detachedA   atomic.Bool // teardown released it: no lookup returns it (Bridge.session is cleared lazily)

	// sealed orders entry publication against recovery's final snapshot without a lock (amendment
	// I): recovery stores sealed then loads snap; a publish stores snap then loads sealed. With
	// sequentially consistent atomics a payload is in the snapshot, or its publisher sees sealed and
	// writes its own file (possibly both: an extra file, never a lost one).
	sealed atomic.Bool

	// Late payloads (published after the seal) go to ONE writer per session, coalesced to the
	// newest revision, so a page flooding saves after close cannot spawn unbounded writers.
	lateMu      sync.Mutex
	lateNext    *RecoveryEnvelope // newest payload waiting for the writer
	lateMax     uint64            // highest revision covered: the sealed snapshot, queued or written
	lateRunning bool

	savingN atomic.Int32            // saves holding the lease
	notify  chan struct{}           // a lease was released (cap 1)
	snap    atomic.Pointer[recSnap] // newest unsaved draft, republished under Bridge.mu on every change
}

// recSnap is what recovery reads without any lock.
type recSnap struct {
	ok        bool
	script    model.Script
	rev       uint64
	lastSaved uint64
}

// seal takes recovery's final snapshot and seals the session against later entry publication.
func (s *editorSession) seal() *recSnap {
	s.sealed.Store(true)
	snap := s.snap.Load()
	if snap != nil && snap.ok {
		s.lateMu.Lock()
		if snap.rev > s.lateMax {
			s.lateMax = snap.rev
		}
		s.lateMu.Unlock()
	}
	return snap
}

// isClosing reports whether cleanup began.
func (s *editorSession) isClosing() bool { return s.closingFlag.Load() }

// publishLocked republishes the recovery snapshot; call with Bridge.mu held after any change to
// the checkpoint, the failed-save draft or lastSavedRev.
func (s *editorSession) publishLocked() {
	sc, rev, ok := s.newestDraftLocked()
	s.snap.Store(&recSnap{ok: ok, script: sc, rev: rev, lastSaved: s.lastSavedRev})
}

// liveLocked is the current session (Bridge.mu held). A session the UI-thread teardown detached
// (lock-free, editor-window §6.5 amendment E) is dropped here, so no lookup ever returns it.
func (b *Bridge) liveLocked() *editorSession {
	if s := b.session; s != nil && s.detachedA.Load() {
		b.session = nil
		b.sessAtomic.CompareAndSwap(s, nil)
	}
	return b.session
}

// detach releases sess without any lock: it is closing and no lookup returns it any more.
func (s *editorSession) detach(b *Bridge) {
	s.closingFlag.Store(true)
	s.detachedA.Store(true)
	b.lastClosed.Store(s)
	b.sessAtomic.CompareAndSwap(s, nil)
}

// ownsLocked reports whether sess is still the bridge's current session.
func (b *Bridge) ownsLocked(sess *editorSession) bool { return b.liveLocked() == sess }

// setSessionLocked assigns the current session and its lock-free mirror (Bridge.mu held).
func (b *Bridge) setSessionLocked(s *editorSession) {
	b.session = s
	b.sessAtomic.Store(s)
}

// draftBytes is the one size measure for every draft kind: the compact JSON encoding.
func draftBytes(s model.Script) int {
	raw, err := json.Marshal(s)
	if err != nil {
		return maxDraftBytes + 1
	}
	return len(raw)
}

func (b *Bridge) editorOpen(p struct {
	ID *string `json:"id"`
}) (any, error) {
	w := b.winCtl()
	var gen uint64 // read before b.mu: the controller's lock is taken before b.mu elsewhere
	if w != nil {  // a session opened by the editor window is for the script that window was opened for
		if id, ok := w.pendingID(); ok {
			p.ID = id
		}
		gen = w.currentGen()
	}
	isNew := p.ID == nil // after the host's pending id replaced the page's: is the host opening a NEW script?
	b.sessMu.Lock()
	defer b.sessMu.Unlock()
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil, newErr(CodeEditorClosed)
	}
	if b.liveLocked() != nil {
		b.mu.Unlock()
		return nil, newErr(CodeEditorBusy)
	}
	var script model.Script
	if p.ID != nil {
		i := b.indexLocked(*p.ID)
		if i < 0 {
			b.mu.Unlock()
			return nil, newErr(CodeNotFound)
		}
		script = b.scripts[i]
	} else {
		name := "New Script"
		for n := 2; b.nameTakenLocked(name, ""); n++ {
			name = fmt.Sprintf("New Script %d", n)
		}
		script = model.Script{
			ID: uuid.New().String(), Name: name, Enabled: true,
			RunMode: model.RunModeOnce, HotkeyMode: model.HotkeyModeToggle, Actions: []model.Action{},
		}
	}
	sess := &editorSession{id: uuid.New().String(), scriptID: script.ID, notify: make(chan struct{}, 1)}
	sess.gen = gen
	if rs, ok := b.d.Store.(RevStore); ok {
		sess.etag = rs.Revision(script.ID)
	}
	b.setSessionLocked(sess)
	rev := sess.lastSavedRev
	groups := b.groupNamesLocked()
	refs := b.scriptRefsLocked()
	b.mu.Unlock()

	// An editor window raised the gate at creation start; the legacy route raises it here.
	b.d.Controller.SetEditDialogOpen(true)
	return EditorSession{SessionID: sess.id, Script: script, Catalog: buildCatalog(), Revision: rev, IsNew: isNew, Groups: groups, Scripts: refs}, nil
}

// scriptRefsLocked lists every saved script with the IDs it runs, for the editor's Script picker.
func (b *Bridge) scriptRefsLocked() []ScriptRef {
	out := make([]ScriptRef, 0, len(b.scripts))
	for _, s := range b.scripts {
		refs := model.ScriptRefs(s.Actions)
		if refs == nil {
			refs = []string{}
		}
		out = append(out, ScriptRef{ID: s.ID, Name: s.Name, Refs: refs})
	}
	return out
}

// groupNamesLocked lists the distinct non-empty group names in the Scripts list order (case-insensitive).
func (b *Bridge) groupNamesLocked() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range b.scripts {
		if s.Group != "" && !seen[s.Group] {
			seen[s.Group] = true
			out = append(out, s.Group)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out
}

func (b *Bridge) requireSession(id string) (*editorSession, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if s := b.liveLocked(); s == nil || s.id != id || id == "" {
		return nil, newErr(CodeEditorClosed)
	}
	return b.session, nil
}

type saveResult struct {
	Script   model.Script `json:"script"`
	Rev      uint64       `json:"rev"`
	SavedRev uint64       `json:"savedRev"`
}

func (b *Bridge) editorSave(p struct {
	SessionID         string       `json:"sessionId"`
	Script            model.Script `json:"script"`
	OverrideConflicts bool         `json:"overrideConflicts"`
	IgnoreConflicts   bool         `json:"ignore_conflicts"`
	SnapshotRev       *uint64      `json:"snapshotRev"`
}) (any, error) {
	sess, err := b.acquireSaveLease(p.SessionID)
	if err != nil {
		if sess != nil { // refused by the closing fence: the payload is still the newest draft (amendment D)
			b.publishEntry(sess, p.Script, p.SnapshotRev)
		}
		return nil, err
	}
	defer b.releaseSaveLease(sess)
	b.mu.Lock()
	rev := sess.dirtyRev + 1
	if p.SnapshotRev != nil {
		rev = *p.SnapshotRev
	}
	b.mu.Unlock()
	if rev == 0 || rev > maxRevision {
		return nil, newErr(CodeBadRequest)
	}
	res, err := b.saveScript(sess, p.Script, saveOpts{override: p.OverrideConflicts, ignore: p.IgnoreConflicts, rev: rev})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// publishEntry publishes a refused save's payload at the revision the save would have used.
func (b *Bridge) publishEntry(sess *editorSession, script model.Script, snapshotRev *uint64) {
	b.mu.Lock()
	rev := sess.dirtyRev + 1
	b.mu.Unlock()
	if snapshotRev != nil {
		rev = *snapshotRev
	}
	if rev == 0 || rev > maxRevision {
		return
	}
	script.ID = sess.scriptID
	b.publishEntryRev(sess, script, rev)
}

// publishEntryRev makes a save's payload the session's newest draft at save entry, before any
// check that can reject it (editor-window §6.5 amendment D), so recovery always sees it.
func (b *Bridge) publishEntryRev(sess *editorSession, script model.Script, rev uint64) {
	b.at("publish")
	if draftBytes(script) > maxDraftBytes {
		return
	}
	b.mu.Lock()
	if rev <= sess.lastSavedRev || rev <= sess.entryRev {
		b.mu.Unlock()
		return
	}
	sess.entry, sess.entryRev = &script, rev
	if rev > sess.dirtyRev {
		sess.dirtyRev = rev
	}
	sess.publishLocked()
	b.mu.Unlock()
	if sess.sealed.Load() { // recovery may have taken its final snapshot before this publish
		b.lateRecoveryFile(sess, script, rev)
	}
}

// maxRevision is the largest JS-safe integer (2^53-1).
const maxRevision = 1<<53 - 1

type saveOpts struct {
	override, ignore bool
	rev              uint64
}

// acquireSaveLease returns the session and holds a save lease on it (contract §6.5): from this
// point until releaseSaveLease the session's cleanup waits (bounded) for the save to finish.
func (b *Bridge) acquireSaveLease(id string) (*editorSession, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if s := b.liveLocked(); s == nil || s.id != id || id == "" {
		if d := b.lastClosed.Load(); d != nil && d.id == id && id != "" {
			return d, newErr(CodeSessionClosing) // detached by a teardown: closing, not unknown
		}
		return nil, newErr(CodeEditorClosed)
	}
	if b.session.isClosing() {
		return b.session, newErr(CodeSessionClosing)
	}
	b.session.savingN.Add(1)
	return b.session, nil
}

func (b *Bridge) releaseSaveLease(s *editorSession) {
	s.savingN.Add(-1)
	select {
	case s.notify <- struct{}{}:
	default:
	}
}

// saveScript validates and persists script as the session's script (one QueueSave for everything
// changed, including hotkeys cleared on other scripts). The draft is remembered only on failure.
func (b *Bridge) saveScript(sess *editorSession, in model.Script, o saveOpts) (saveResult, error) {
	override, ignore := o.override, o.ignore
	script := in
	script.ID = sess.scriptID
	b.publishEntryRev(sess, script, o.rev)
	fail := func(e error) (saveResult, error) {
		b.mu.Lock()
		// The draft is kept at its revision for recovery (also after the session detached, so a save
		// rejected by the closing fence is not lost); the same 1 MiB bound as every draft kind.
		if (b.ownsLocked(sess) || sess.detachedA.Load()) && o.rev >= sess.draftRev && o.rev > sess.lastSavedRev && draftBytes(script) <= maxDraftBytes {
			d := script
			sess.draft, sess.draftRev = &d, o.rev
			if o.rev > sess.dirtyRev {
				sess.dirtyRev = o.rev
			}
			sess.publishLocked()
		}
		b.mu.Unlock()
		return saveResult{}, e
	}
	if e := validateScript(&script, b.known); e != nil {
		return fail(e)
	}

	b.mu.Lock()
	taken := b.nameTakenLocked(script.Name, script.ID)
	others := make([]model.Script, 0, len(b.scripts))
	for _, s := range b.scripts {
		if s.ID != script.ID {
			others = append(others, s)
		}
	}
	b.mu.Unlock()
	b.at("validated")
	if model.ReferenceCycle(others, script) != nil {
		e := newErr(CodeScriptCycle)
		e.Field = "actions"
		return fail(e)
	}
	if taken || b.d.Store.NameOrFileTakenExcept(script.Name, script.ID) {
		return fail(newErr(CodeNameTaken))
	}

	var conflicts []scriptHotkeyConflict
	if !ignore { // close-time flush: keep duplicate hotkeys as is and touch no other script
		conflicts = b.findConflicts(script, others)
	}
	if len(conflicts) > 0 && (!override || unresolvable(conflicts)) {
		e := newErr(CodeHotkeyConflict)
		for _, conflict := range conflicts {
			e.Conflicts = append(e.Conflicts, conflict.HotkeyConflict)
		}
		e.Field = conflicts[0].ownField
		return fail(e)
	}
	if !ignore {
		if e := b.probeScriptHotkeys(script); e != nil {
			return fail(e)
		}
	}
	changed := []model.Script{script}
	if len(conflicts) > 0 {
		cleared := map[string]int{}
		for i := range others {
			for _, c := range conflicts {
				if others[i].ID == c.ScriptID {
					b.checker.ClearConflictingHotkey(&others[i], c.Field)
					if _, ok := cleared[others[i].ID]; !ok {
						cleared[others[i].ID] = i
					}
				}
			}
		}
		for _, i := range cleared {
			changed = append(changed, others[i])
		}
	}

	b.at("commit")
	b.mu.Lock()
	if sess.isClosing() { // the commit-time fence (§6.5): not past its commit point before closing began
		b.mu.Unlock()
		return fail(newErr(CodeSessionClosing))
	}
	if !b.ownsLocked(sess) { // ResetSession (or close) invalidated this operation
		b.mu.Unlock()
		return saveResult{}, newErr(CodeEditorClosed)
	}
	for _, s := range changed {
		if i := b.indexLocked(s.ID); i >= 0 {
			b.scripts[i] = s
		} else {
			b.scripts = append(b.scripts, s)
		}
	}
	b.rev++
	rev := b.rev
	if o.rev > sess.dirtyRev && b.ownsLocked(sess) {
		sess.dirtyRev = o.rev
	}
	b.mu.Unlock()

	if !b.queueFor(changed, sess) {
		e := newErr(CodeSaveFailed)
		e.Field = "script_file"
		return fail(e)
	}
	flushed := b.d.Store.FlushSaves(saveWait)
	b.mu.Lock()
	var failed bool
	for _, s := range changed {
		if _, bad := b.failed[s.ID]; bad {
			failed = true
		}
	}
	b.mu.Unlock()
	if failed || !flushed {
		e := newErr(CodeSaveFailed)
		e.Field = "script_file"
		return fail(e)
	}
	// Only now, with queue and flush done, is the revision saved: a failed disk write above keeps
	// the draft (and the checkpoint) for recovery.
	b.mu.Lock()
	if b.ownsLocked(sess) || sess.detachedA.Load() {
		if o.rev > sess.lastSavedRev {
			sess.lastSavedRev = o.rev
		}
		if sess.draftRev <= sess.lastSavedRev {
			sess.draft = nil
		}
		if sess.entryRev <= sess.lastSavedRev {
			sess.entry = nil
		}
		if sess.checkpoint != nil && sess.checkpoint.Revision <= sess.lastSavedRev {
			sess.checkpoint = nil
		}
		sess.publishLocked()
	}
	b.mu.Unlock()
	b.emit(EvScriptsChanged, revResult{rev})
	return saveResult{Script: script, Rev: rev, SavedRev: o.rev}, nil
}

// Conflict kinds that "override" cannot resolve: the other side is not another script's field.
const (
	ConflictSelf = "self"
	ConflictApp  = "app"
)

func unresolvable(conflicts []scriptHotkeyConflict) bool {
	for _, c := range conflicts {
		if c.Kind != "" {
			return true
		}
	}
	return false
}

type scriptHotkeyConflict struct {
	HotkeyConflict
	ownField string
}

type scriptHotkeyField struct {
	name   string
	hotkey *model.Hotkey
}

func activeHotkeyFields(script model.Script) []scriptHotkeyField {
	if script.HotkeyMode == model.HotkeyModeSeparate {
		return []scriptHotkeyField{{"start_hotkey", script.StartHotkey}, {"stop_hotkey", script.StopHotkey}}
	}
	return []scriptHotkeyField{{"toggle_hotkey", script.ToggleHotkey}}
}

// appHotkeyFields are the fixed app hotkeys, which always take part in conflict checks.
func (b *Bridge) appHotkeyFields() []scriptHotkeyField {
	cfg := b.d.Config.Get()
	return []scriptHotkeyField{
		{"global_hotkey", &cfg.GlobalHotkey}, {"overlay_hotkey", &cfg.OverlayHotkey}, {"capture_hotkey", &cfg.CaptureHotkey},
	}
}

// findConflicts records the matched own field and checks only active fields on both scripts. It
// also reports two fields of the same script holding one combo (Kind "self") and a script field
// equal to a fixed app hotkey (Kind "app"); neither can be resolved by clearing another script.
func (b *Bridge) findConflicts(script model.Script, others []model.Script) []scriptHotkeyConflict {
	var out []scriptHotkeyConflict
	mine := activeHotkeyFields(script)
	for i, own := range mine {
		if own.hotkey == nil {
			continue
		}
		for _, other := range others {
			for _, theirs := range activeHotkeyFields(other) {
				if theirs.hotkey != nil && b.checker.HotkeysEqual(*own.hotkey, *theirs.hotkey) {
					out = append(out, scriptHotkeyConflict{
						HotkeyConflict: HotkeyConflict{ScriptID: other.ID, Name: other.Name, Field: theirs.name, Hotkey: *theirs.hotkey},
						ownField:       own.name,
					})
				}
			}
		}
		for _, later := range mine[i+1:] {
			if later.hotkey != nil && b.checker.HotkeysEqual(*own.hotkey, *later.hotkey) {
				out = append(out, scriptHotkeyConflict{
					HotkeyConflict: HotkeyConflict{Kind: ConflictSelf, ScriptID: script.ID, Name: script.Name, Field: own.name, Hotkey: *own.hotkey},
					ownField:       later.name,
				})
			}
		}
		for _, app := range b.appHotkeyFields() {
			if app.hotkey.Key != "" && b.checker.HotkeysEqual(*own.hotkey, *app.hotkey) {
				out = append(out, scriptHotkeyConflict{
					HotkeyConflict: HotkeyConflict{Kind: ConflictApp, Field: app.name, Hotkey: *app.hotkey},
					ownField:       own.name,
				})
			}
		}
	}
	sortConflicts(out)
	return out
}

func sortConflicts(c []scriptHotkeyConflict) {
	for i := 1; i < len(c); i++ {
		for j := i; j > 0 && (c[j].ScriptID < c[j-1].ScriptID ||
			(c[j].ScriptID == c[j-1].ScriptID && c[j].Field < c[j-1].Field)); j-- {
			c[j], c[j-1] = c[j-1], c[j]
		}
	}
}

type closeResult struct {
	Saved  bool   `json:"saved"`
	Rev    uint64 `json:"rev"`
	Reason string `json:"reason,omitempty"`
}

// editorClose is the close of the selftest-only gen-0 route (the leak check's main-page cycles; no
// production caller, denied by the role matrix outside self-test runs). Autosave defaults to true
// when omitted (§9.1); it always releases the session, stops captures and re-enables execution. With autosave,
// the supplied (or last failed) draft is saved when valid; the result reports Saved / Not saved: reason.
func (b *Bridge) editorClose(p struct {
	SessionID string        `json:"sessionId"`
	Autosave  *bool         `json:"autosave"`
	Script    *model.Script `json:"script"`
}) (any, error) {
	sess, err := b.requireSession(p.SessionID)
	if err != nil {
		return nil, err
	}
	b.capture.End(EndEditorClosed)

	res := closeResult{}
	if p.Autosave == nil || *p.Autosave {
		draft := p.Script
		if draft == nil {
			b.mu.Lock()
			draft = sess.draft
			b.mu.Unlock()
		}
		if draft != nil {
			b.mu.Lock()
			rev := sess.dirtyRev + 1
			b.mu.Unlock()
			saved, serr := b.saveScript(sess, *draft, saveOpts{rev: rev})
			if serr != nil {
				var e *Error
				if errAs(serr, &e) {
					res.Reason = e.Message
				} else {
					res.Reason = messages[CodeInternal]
				}
			} else {
				res.Saved, res.Rev = true, saved.Rev
			}
		}
	}
	b.sessMu.Lock()
	b.mu.Lock()
	if b.session == sess {
		b.setSessionLocked(nil)
	}
	if !res.Saved {
		res.Rev = b.rev
	}
	b.mu.Unlock()
	b.releaseGate()
	b.sessMu.Unlock()
	return res, nil
}

func errAs(err error, target **Error) bool {
	e, ok := err.(*Error)
	if ok {
		*target = e
	}
	return ok
}

func (b *Bridge) editorDescribe(p struct {
	Actions []model.Action `json:"actions"`
}) (any, error) {
	if len(p.Actions) > maxActions {
		return nil, badRequest()
	}
	out := make([]string, len(p.Actions))
	for i, a := range p.Actions {
		out[i] = describeAction(a)
	}
	return out, nil
}

func (b *Bridge) editorToJSON(p struct {
	Script model.Script `json:"script"`
}) (any, error) {
	data, err := json.MarshalIndent(p.Script, "", "  ")
	if err != nil {
		return nil, newErr(CodeInternal)
	}
	return struct {
		Text string `json:"text"`
	}{string(data)}, nil
}

func (b *Bridge) editorFromJSON(p struct {
	Text string `json:"text"`
}) (any, error) {
	if len(p.Text) > maxJSONText {
		return nil, badRequest()
	}
	var s model.Script
	dec := json.NewDecoder(strings.NewReader(p.Text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil || dec.More() {
		return nil, badRequest()
	}
	if validateScript(&s, b.known) != nil {
		return nil, badRequest()
	}
	return struct {
		Script model.Script `json:"script"`
	}{s}, nil
}

func (b *Bridge) captureStart(sessionID string, mode CaptureMode, field string) (any, error) {
	// sessMu makes "session still open" and the capture start one step against ResetSession.
	b.sessMu.Lock()
	defer b.sessMu.Unlock()
	if _, err := b.requireSession(sessionID); err != nil {
		return nil, err
	}
	id, err := b.capture.Start(sessionID, mode, field, b.d.Config.Get().CaptureHotkey)
	if err != nil {
		return nil, err
	}
	return captureStarted{CaptureID: id}, nil
}

type captureStarted struct {
	CaptureID uint64 `json:"capture_id"`
}

func (b *Bridge) captureHotkeyStart(p struct {
	SessionID string `json:"sessionId"`
	Field     string `json:"field"`
}) (any, error) {
	switch p.Field {
	case "toggle", "start", "stop":
	default:
		return nil, badRequest()
	}
	return b.captureStart(p.SessionID, CaptureHotkey, p.Field)
}

type sessionParam struct {
	SessionID string `json:"sessionId"`
}

func (b *Bridge) captureKeyStart(p sessionParam) (any, error) {
	return b.captureStart(p.SessionID, CaptureKey, "")
}

func (b *Bridge) captureMouseStart(p sessionParam) (any, error) {
	return b.captureStart(p.SessionID, CaptureMouse, "")
}

type stopParam struct {
	SessionID string  `json:"sessionId"`
	CaptureID *uint64 `json:"capture_id"`
}

// captureStop ends the active capture. With capture_id present it only acts on that capture;
// a stale or unknown id is a no-op, so the page never ends a newer capture by accident.
func (b *Bridge) captureStop(p stopParam) (any, error) {
	if _, err := b.requireSession(p.SessionID); err != nil {
		return nil, err
	}
	if p.CaptureID != nil && *p.CaptureID != b.capture.CurrentID() {
		return empty{}, nil
	}
	b.capture.End(EndStopped)
	return empty{}, nil
}

// probeScriptHotkeys asks the OS whether each new active hotkey of an enabled script is free. A
// hotkey already held by this app (any script's active field before this save, or a fixed hotkey)
// is skipped: the OS would refuse it for the app's own registration. A refusal rejects the save,
// before anything is committed, so the previous binding and persisted value stay.
func (b *Bridge) probeScriptHotkeys(script model.Script) *Error {
	prober, ok := b.d.Hotkeys.(HotkeyProber)
	if !ok || !script.Enabled {
		return nil
	}
	b.mu.Lock()
	var held []model.Hotkey
	for _, s := range b.scripts {
		for _, f := range activeHotkeyFields(s) {
			if f.hotkey != nil {
				held = append(held, *f.hotkey)
			}
		}
	}
	b.mu.Unlock()
	for _, f := range b.appHotkeyFields() {
		held = append(held, *f.hotkey)
	}
	for _, f := range activeHotkeyFields(script) {
		if f.hotkey == nil || b.heldBy(held, *f.hotkey) {
			continue
		}
		if err := prober.Probe(*f.hotkey); err != nil {
			log.Printf("bridge: hotkey %s unavailable: %v", DisplayHotkey(*f.hotkey), err)
			e := newErr(CodeHotkeyRegisterFail)
			e.Field = f.name
			return e
		}
	}
	return nil
}

func (b *Bridge) heldBy(held []model.Hotkey, hk model.Hotkey) bool {
	for _, h := range held {
		if b.checker.HotkeysEqual(h, hk) {
			return true
		}
	}
	return false
}
