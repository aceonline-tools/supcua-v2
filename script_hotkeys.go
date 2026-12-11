package main

import (
	"log"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/yanmad27/supcua-v2/bridge"
	"github.com/yanmad27/supcua-v2/hotkey"
	"github.com/yanmad27/supcua-v2/model"
)

type hotkeyRegistrar interface {
	Register(model.Hotkey, hotkey.HotkeyCallback) (int, error)
}

type scriptRunner interface {
	GetRunningScriptID() string
	StartScriptFromHotkey(model.Script, uint64)
	StopRunningScriptFromHotkey(uint64)
}

// scriptHotkeySet serializes script-hotkey bookkeeping. Callers may be the UI
// thread, hotkey callbacks, or executor goroutines; every state transition
// happens under mu so no registration ID is ever lost or double-tracked.
// It keeps its own copy of the script list so goroutines never read UI state.
type scriptHotkeySet struct {
	mu       sync.Mutex
	ids      []int
	scripts  []model.Script
	active   bool
	pending  bool // startup deferred: record state, register nothing until Start
	stopped  bool // shutdown: never register again
	touched  bool // SetScripts was called (the list is newer than any startup snapshot)
	isActive func() bool
	cleared  func() // legacy mode: every registration was released, so recorded refusals no longer apply

	// Diff mode (production): plan turns scripts into wanted bindings and live tracks what is
	// registered, so a change only touches the bindings that differ and a save can reserve its
	// new combos before anything is released (Reserve). Without plan the set re-registers everything.
	reg        hotkeyRegistry
	plan       func([]model.Script) map[string]reg
	live       map[string]reg
	report     func([]bridge.HotkeyFailure)
	txOpen     bool
	lookup     atomic.Pointer[map[string]model.Script]
	register   func(scripts []model.Script) []int
	unregister func(id int) error
}

// newScriptHotkeySet starts inactive with no scripts, so SetActive/SetScripts
// are safe to call at any time; nothing is registered until scripts are set.
// isActive is read under the set's mutex, so the final registrations always
// reflect the latest state regardless of caller interleaving.
func newScriptHotkeySet(isActive func() bool, register func([]model.Script) []int, unregister func(int) error) *scriptHotkeySet {
	return &scriptHotkeySet{isActive: isActive, register: register, unregister: unregister}
}

func (s *scriptHotkeySet) clearLocked() {
	for _, id := range s.ids {
		if err := s.unregister(id); err != nil {
			log.Printf("warning: failed to unregister hotkey %d: %v", id, err)
		}
	}
	s.ids = nil
	if s.cleared != nil {
		s.cleared()
	}
}

// Reconcile aligns registrations with the current global active state; it is
// a no-op when the state did not change.
func (s *scriptHotkeySet) Reconcile() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return
	}
	active := s.isActive()
	if active == s.active {
		return
	}
	s.active = active
	if s.pending || s.txOpen {
		return
	}
	s.applyLocked(active)
}

// applyLocked aligns the OS registrations with the wanted state (active, s.scripts).
func (s *scriptHotkeySet) applyLocked(active bool) {
	if s.plan == nil {
		s.clearLocked()
		if active {
			s.ids = s.register(s.scripts)
		}
		return
	}
	want := map[string]reg{}
	if active {
		want = s.plan(s.scripts)
	}
	tx, _, _ := buildTx(s.reg, s.live, want, func(string) bool { return false })
	tx.Commit()
	s.live = tx.next
	if s.report != nil {
		s.report(failuresOf(tx.soft, want))
	}
}

func (s *scriptHotkeySet) setScriptsLocked(scripts []model.Script) {
	s.scripts = append([]model.Script(nil), scripts...)
	byID := make(map[string]model.Script, len(scripts))
	for _, sc := range scripts {
		byID[sc.ID] = sc
	}
	s.lookup.Store(&byID)
}

// scriptByID is the current script a fired hotkey must act on (never a stale registration-time copy).
func (s *scriptHotkeySet) scriptByID(id string) (model.Script, bool) {
	m := s.lookup.Load()
	if m == nil {
		return model.Script{}, false
	}
	sc, ok := (*m)[id]
	return sc, ok
}

// Count is the number of currently registered script hotkeys.
func (s *scriptHotkeySet) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.plan != nil {
		return len(s.live)
	}
	return len(s.ids)
}

// SetScripts replaces the script list and re-registers if currently active.
func (s *scriptHotkeySet) SetScripts(scripts []model.Script) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setScriptsLocked(scripts)
	s.touched = true
	if s.stopped || s.pending || s.txOpen {
		return
	}
	s.active = s.isActive()
	s.applyLocked(s.active)
}

// Defer postpones every registration until Start, so construction on the UI thread never waits
// on the hotkey listener.
func (s *scriptHotkeySet) Defer() {
	s.mu.Lock()
	s.pending = true
	s.mu.Unlock()
}

// Start ends the deferred phase and registers for the latest state. load supplies the startup
// script list and is only used when no SetScripts (save/delete/sync) has already provided a
// newer one; it runs outside the lock and may touch the filesystem.
func (s *scriptHotkeySet) Start(load func() []model.Script) {
	var loaded []model.Script
	s.mu.Lock()
	need := !s.touched
	s.mu.Unlock()
	if need && load != nil {
		loaded = load()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = false
	if s.stopped {
		return
	}
	if !s.touched {
		s.setScriptsLocked(loaded)
	}
	s.active = s.isActive()
	s.applyLocked(s.active)
}

type noTx struct{}

func (noTx) Commit() {}
func (noTx) Abort()  {}

// Reserve registers the combos next adds or changes, before anything is released (bridge.HotkeyReserver).
// A refusal of a binding the user just asked for fails with *bridge.ReserveError and leaves every
// live binding as it was; a binding that was already configured and is merely not live (it failed
// at startup, say) is retried without blocking the save. While the returned tx is open, script-list
// changes are recorded but not applied; Commit adopts the reservation (and releases the replaced
// registrations), Abort releases it and re-registers anything released early. With the global state
// inactive nothing is registered, so there is nothing to reserve.
func (s *scriptHotkeySet) Reserve(next []model.Script) (bridge.HotkeyTx, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.plan == nil || s.stopped || s.pending || s.txOpen || !s.isActive() {
		return noTx{}, nil
	}
	oldWant, want := s.plan(s.scripts), s.plan(next)
	strict := func(k string) bool {
		o, ok := oldWant[k]
		return !ok || !bindingChecker.HotkeysEqual(o.hk, want[k].hk)
	}
	tx, key, err := buildTx(s.reg, s.live, want, strict)
	if err != nil {
		w := want[key]
		return nil, &bridge.ReserveError{ScriptID: w.scriptID, Field: w.field, Err: err}
	}
	s.txOpen = true
	return &scriptTx{s: s, tx: tx}, nil
}

type scriptTx struct {
	s  *scriptHotkeySet
	tx *regTx
}

func (t *scriptTx) finish(restored map[string]reg, commit bool) {
	s := t.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.txOpen {
		return
	}
	if commit {
		t.tx.Commit()
		s.live = t.tx.next
	} else {
		for k, v := range restored {
			s.live[k] = v
		}
	}
	s.txOpen = false
	if !s.stopped && !s.pending {
		s.active = s.isActive()
		s.applyLocked(s.active)
	}
}

func (t *scriptTx) Commit() { t.finish(nil, true) }
func (t *scriptTx) Abort() {
	t.s.mu.Lock()
	restored := t.tx.Abort()
	t.s.mu.Unlock()
	t.finish(restored, false)
}

// Stop forbids further registrations (shutdown); it waits for one in flight.
func (s *scriptHotkeySet) Stop() {
	s.mu.Lock()
	s.stopped = true
	s.mu.Unlock()
}

func registerScriptHotkeys(
	appController scriptRunner,
	hotkeyManager hotkeyRegistrar,
	scripts []model.Script,
) []int {
	ids, _ := registerScriptHotkeysReport(appController, hotkeyManager, scripts)
	return ids
}

// registerScriptHotkeysReport registers every enabled script's active hotkeys and also returns the
// ones the OS (or the key vocabulary) refused, so the caller can show them instead of only logging.
func registerScriptHotkeysReport(
	appController scriptRunner,
	hotkeyManager hotkeyRegistrar,
	scripts []model.Script,
) ([]int, []bridge.HotkeyFailure) {
	byID := make(map[string]model.Script, len(scripts))
	for _, sc := range scripts {
		byID[sc.ID] = sc
	}
	want := planScriptBindings(appController, hotkeyManager, scripts, func(id string) (model.Script, bool) { sc, ok := byID[id]; return sc, ok })
	tx, _, _ := buildTx(registryOf(hotkeyManager), nil, want, func(string) bool { return false })
	var ids []int
	for _, a := range tx.added {
		ids = append(ids, a.id)
	}
	for _, k := range tx.soft {
		log.Printf("warning: failed to register %s for script %s", want[k].field, want[k].name)
	}
	return ids, failuresOf(tx.soft, want)
}

// registryOf adapts a register-only manager (test doubles) to the transaction engine.
func registryOf(r hotkeyRegistrar) hotkeyRegistry {
	if full, ok := r.(hotkeyRegistry); ok {
		return full
	}
	return registerOnly{r}
}

type registerOnly struct{ hotkeyRegistrar }

func (registerOnly) Unregister(int) error { return nil }

func failuresOf(keys []string, want map[string]reg) []bridge.HotkeyFailure {
	var out []bridge.HotkeyFailure
	sort.Strings(keys)
	for _, k := range keys {
		w := want[k]
		out = append(out, newFailure("script", w.scriptID, w.name, w.field, w.hk))
	}
	return out
}

// planScriptBindings is the wanted registration set of scripts: one entry per enabled script's
// active hotkey field. Callbacks resolve the script by ID when the key fires, so a binding that
// stays registered across an edit always runs the current script.
func planScriptBindings(
	appController scriptRunner,
	hotkeyManager hotkeyRegistrar,
	scripts []model.Script,
	lookup func(id string) (model.Script, bool),
) map[string]reg {
	want := map[string]reg{}
	add := func(sc model.Script, field string, hk *model.Hotkey, cb func(epoch uint64, cur model.Script), stopPreview bool) {
		if hk == nil {
			return
		}
		id := sc.ID
		r := reg{
			hk: *hk, scriptID: id, name: sc.Name, field: field,
			cb: func(_ int, epoch uint64) {
				if cur, ok := lookup(id); ok {
					cb(epoch, cur)
				}
			},
		}
		if stopPreview {
			r.bound = func(rid int) { bindStopPreview(hotkeyManager, appController, rid, id) }
		}
		want[id+"/"+field] = r
	}
	stopOrStart := func(epoch uint64, cur model.Script) {
		if appController.GetRunningScriptID() == cur.ID {
			appController.StopRunningScriptFromHotkey(epoch)
		} else {
			appController.StartScriptFromHotkey(cur, epoch)
		}
	}
	for _, sc := range scripts {
		if !sc.Enabled {
			continue
		}
		switch sc.HotkeyMode {
		case "toggle":
			add(sc, "toggle_hotkey", sc.ToggleHotkey, stopOrStart, true)
		case "separate":
			add(sc, "start_hotkey", sc.StartHotkey, func(epoch uint64, cur model.Script) { appController.StartScriptFromHotkey(cur, epoch) }, false)
			add(sc, "stop_hotkey", sc.StopHotkey, func(epoch uint64, cur model.Script) {
				if appController.GetRunningScriptID() == cur.ID {
					appController.StopRunningScriptFromHotkey(epoch)
				}
			}, true)
		}
	}
	return want
}

type previewBinder interface {
	SetPreview(int, hotkey.Preview) bool
}

type stopPreviewer interface {
	BeginStopPreview(scriptID string, epoch uint64) uint64
	CancelPreview(token uint64)
}

// bindStopPreview lets a polled bare-modifier script hotkey (e.g. RCtrl) show "stopped" on the overlay
// at key-down while its script is running. It is a no-op for other hotkeys and test doubles.
func bindStopPreview(reg hotkeyRegistrar, runner scriptRunner, id int, scriptID string) {
	b, ok := reg.(previewBinder)
	sp, ok2 := runner.(stopPreviewer)
	if !ok || !ok2 {
		return
	}
	b.SetPreview(id, hotkey.Preview{
		Begin:  func(epoch uint64) uint64 { return sp.BeginStopPreview(scriptID, epoch) },
		Cancel: sp.CancelPreview,
	})
}
