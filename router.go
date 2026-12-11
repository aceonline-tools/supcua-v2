package main

import (
	"log"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/yanmad27/supcua-v2/bridge"
	"github.com/yanmad27/supcua-v2/hotkey"
	"github.com/yanmad27/supcua-v2/model"
)

// hotkeyRouter is the single owner of every global hotkey: script hotkeys and the fixed app
// hotkeys. It keeps one OS registration per normalized combo (live) and a routing table from combo
// to whatever owns it now (routes, published atomically). Every change goes through one
// transaction under one mutex:
//
//	Reserve  register the combos that are newly needed (the registration is the reservation); a
//	         refusal unregisters what the tx registered and fails, changing nothing
//	persist  by the caller, with every old registration still held
//	Commit   swap in the new desired state and routing, then release the combos no longer needed
//	Abort    release what the tx registered; desired state and routing are exactly as before
//
// Moving a combo between owners (including swapping two hotkeys) only reroutes: no OS call.
// Only one Reserve may be open; a second one fails with bridge.ErrHotkeyBusy. Syncs that arrive
// while it is open are queued and applied after Commit or Abort through the same mutex, except that
// after Abort a list equal to the failed save's own list is dropped (it must never be applied).
type hotkeyRouter struct {
	mu     sync.Mutex
	reg    hotkeyRegistry
	runner scriptRunner
	report func(kind string, list []bridge.HotkeyFailure)

	cur     state
	live    map[string]liveReg
	routes  atomic.Pointer[map[string]route]
	tx      *rtx
	queued  []queuedMut
	orphans map[int]orphan // registrations the OS would not release; retried before the next change
	frozen  bool           // shutdown: nothing is registered or released any more
}

type fixedDef struct {
	hk model.Hotkey
	cb hotkey.HotkeyCallback // nil: only the desired value is kept (the capture hotkey is not a global hotkey)
	pv *hotkey.Preview
}

type state struct {
	scripts                []model.Script
	fixed                  map[string]fixedDef
	scriptsLive, fixedLive bool
}

func (s state) clone() state {
	f := make(map[string]fixedDef, len(s.fixed))
	for k, v := range s.fixed {
		f[k] = v
	}
	s.fixed = f
	return s
}

type ownerRef struct{ kind, scriptID, field string } // kind: "script" or "app"

type route struct {
	id    int
	hk    model.Hotkey
	owner ownerRef
	name  string
	fire  hotkey.HotkeyCallback
	pv    *hotkey.Preview
}

type orphan struct {
	reg   liveReg
	route route
}

type liveReg struct {
	id int
	hk model.Hotkey
}

type queuedMut struct {
	fn         func(*state)
	scriptList bool
}

var fixedFields = map[string]string{bridge.HotkeyGlobal: "global_hotkey", bridge.HotkeyOverlay: "overlay_hotkey", bridge.HotkeyCapture: "capture_hotkey"}

func newHotkeyRouter(reg hotkeyRegistry, runner scriptRunner, report func(string, []bridge.HotkeyFailure)) *hotkeyRouter {
	r := &hotkeyRouter{reg: reg, runner: runner, report: report, cur: state{fixed: map[string]fixedDef{}}, live: map[string]liveReg{}, orphans: map[int]orphan{}}
	empty := map[string]route{}
	r.routes.Store(&empty)
	return r
}

var keyAliases = map[string]string{"arrowup": "up", "arrowdown": "down", "arrowleft": "left", "arrowright": "right"}

// comboKey is the normalized identity of a hotkey: key alias, modifier case, order and duplicates.
func comboKey(hk model.Hotkey) string {
	key := strings.ToLower(hk.Key)
	if a, ok := keyAliases[key]; ok {
		key = a
	}
	seen := map[string]bool{}
	mods := make([]string, 0, len(hk.Modifiers))
	for _, m := range hk.Modifiers {
		if m = strings.ToLower(strings.TrimSpace(m)); !seen[m] {
			seen[m] = true
			mods = append(mods, m)
		}
	}
	sort.Strings(mods)
	return strings.Join(append(mods, key), "+")
}

func (r *hotkeyRouter) previewFor(scriptID string) *hotkey.Preview {
	sp, ok := r.runner.(stopPreviewer)
	if !ok {
		return nil
	}
	return &hotkey.Preview{
		Begin:  func(epoch uint64) uint64 { return sp.BeginStopPreview(scriptID, epoch) },
		Cancel: sp.CancelPreview,
	}
}

// wantOf is the set of combos a state asks for. Disabled scripts and empty hotkeys are absent,
// so a route exists exactly while its owner is enabled and configured.
func (r *hotkeyRouter) wantOf(s state) map[string]route {
	want := map[string]route{}
	put := func(rt route) {
		if k := comboKey(rt.hk); rt.hk.Key != "" || hotkey.ValidChord(rt.hk) {
			if _, dup := want[k]; !dup {
				want[k] = rt
			}
		}
	}
	if s.fixedLive {
		kinds := make([]string, 0, len(s.fixed))
		for k := range s.fixed {
			kinds = append(kinds, k)
		}
		sort.Strings(kinds)
		for _, kind := range kinds {
			if d := s.fixed[kind]; d.cb != nil {
				put(route{hk: d.hk, owner: ownerRef{"app", "", fixedFields[kind]}, fire: d.cb, pv: d.pv})
			}
		}
	}
	if !s.scriptsLive {
		return want
	}
	for _, sc := range s.scripts {
		if !sc.Enabled {
			continue
		}
		sc := sc
		add := func(field string, hk *model.Hotkey, fire func(epoch uint64), withPreview bool) {
			if hk == nil {
				return
			}
			rt := route{hk: *hk, owner: ownerRef{"script", sc.ID, field}, name: sc.Name, fire: func(_ int, epoch uint64) { fire(epoch) }}
			if withPreview {
				rt.pv = r.previewFor(sc.ID)
			}
			put(rt)
		}
		stopOrStart := func(epoch uint64) {
			if r.runner.GetRunningScriptID() == sc.ID {
				r.runner.StopRunningScriptFromHotkey(epoch)
			} else {
				r.runner.StartScriptFromHotkey(sc, epoch)
			}
		}
		switch sc.HotkeyMode {
		case "toggle":
			add("toggle_hotkey", sc.ToggleHotkey, stopOrStart, true)
		case "separate":
			add("start_hotkey", sc.StartHotkey, func(epoch uint64) { r.runner.StartScriptFromHotkey(sc, epoch) }, false)
			add("stop_hotkey", sc.StopHotkey, func(epoch uint64) {
				if r.runner.GetRunningScriptID() == sc.ID {
					r.runner.StopRunningScriptFromHotkey(epoch)
				}
			}, true)
		}
	}
	return want
}

// dispatch runs the current owner of combo, only for the registration that currently owns it.
func (r *hotkeyRouter) dispatch(combo string, id int, epoch uint64) {
	if rt, ok := (*r.routes.Load())[combo]; ok && rt.id == id {
		rt.fire(id, epoch)
	}
}

type rtx struct {
	r     *hotkeyRouter
	next  state
	want  map[string]route
	added map[string]liveReg
}

// beginLocked registers the combos next needs that are not live. With strict, a refusal of a combo
// that was not wanted before fails the whole tx; any other refusal (a binding that was already
// configured and simply is not live) is left for hotkey_failures and never blocks.
func (r *hotkeyRouter) beginLocked(next state, strict bool) (*rtx, error) {
	want, old := r.wantOf(next), r.wantOf(r.cur)
	tx := &rtx{r: r, next: next, want: want, added: map[string]liveReg{}}
	keys := make([]string, 0, len(want))
	for k := range want {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if _, ok := r.live[k]; ok {
			continue
		}
		w, combo := want[k], k
		cb := func(id int, epoch uint64) { r.dispatch(combo, id, epoch) }
		var id int
		var err error
		if hotkey.IsChord(w.hk) {
			if cr, ok := r.reg.(hotkey.ChordRegistry); ok {
				id, err = cr.RegisterChord(w.hk, cb)
			} else {
				err = hotkey.ErrChordUnsupported
			}
		} else {
			id, err = r.reg.Register(w.hk, cb)
		}
		if err != nil {
			if _, was := old[k]; strict && !was {
				tx.release(tx.added, want)
				r.republishLocked()
				return nil, &bridge.ReserveError{ScriptID: w.owner.scriptID, Field: w.owner.field, Err: err}
			}
			log.Printf("warning: hotkey %s unavailable: %v", bridge.DisplayHotkey(w.hk), err)
			continue
		}
		tx.added[k] = liveReg{id, w.hk}
	}
	return tx, nil
}

// release unregisters regs (each call bounded). A registration the OS would not release becomes an
// orphan: it is reported in hotkey_failures and retried before the next change.
func (t *rtx) release(regs map[string]liveReg, routes map[string]route) {
	for k, l := range regs {
		if err := t.r.reg.Unregister(l.id); err != nil {
			log.Printf("warning: could not release hotkey %s: %v", bridge.DisplayHotkey(l.hk), err)
			t.r.orphans[l.id] = orphan{reg: l, route: routes[k]}
		}
	}
}

func (r *hotkeyRouter) retryOrphansLocked() {
	for id := range r.orphans {
		if r.reg.Unregister(id) == nil {
			delete(r.orphans, id)
		}
	}
}

func (r *hotkeyRouter) commitLocked(t *rtx) {
	prev := *r.routes.Load()
	routes := make(map[string]route, len(t.want))
	live := make(map[string]liveReg, len(t.want))
	for k, w := range t.want {
		l, ok := t.added[k]
		if !ok {
			if l, ok = r.live[k]; !ok {
				continue
			}
		}
		live[k], w.id = l, l.id
		routes[k] = w
		if p, was := prev[k]; !was || p.id != w.id || p.owner != w.owner {
			r.bindPreview(w)
		}
	}
	dropped := map[string]liveReg{}
	for k, l := range r.live {
		if _, keep := live[k]; !keep {
			dropped[k] = l
		}
	}
	r.cur, r.live = t.next, live
	r.routes.Store(&routes)
	t.release(dropped, prev)
	r.publishLocked(t.want, live)
}

// bindPreview points a polled bare-modifier registration's key-down preview at its current owner.
func (r *hotkeyRouter) bindPreview(w route) {
	b, ok := r.reg.(previewBinder)
	if !ok {
		return
	}
	pv := hotkey.Preview{Begin: func(uint64) uint64 { return 0 }, Cancel: func(uint64) {}}
	if w.pv != nil {
		pv = *w.pv
	}
	b.SetPreview(w.id, pv)
}

func (r *hotkeyRouter) republishLocked() { r.publishLocked(r.wantOf(r.cur), r.live) }

// publishLocked reports the combos that are wanted but not registered, and the registrations the OS
// would not release; neither stays in the live table, so no stale id is ever kept.
func (r *hotkeyRouter) publishLocked(want map[string]route, live map[string]liveReg) {
	if r.report == nil {
		return
	}
	var app, scr []bridge.HotkeyFailure
	add := func(rt route) {
		f := newFailure(rt.owner.kind, rt.owner.scriptID, rt.name, rt.owner.field, rt.hk)
		if rt.owner.kind == "app" {
			app = append(app, f)
		} else {
			scr = append(scr, f)
		}
	}
	keys := make([]string, 0, len(want))
	for k := range want {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if _, ok := live[k]; !ok {
			add(want[k])
		}
	}
	ids := make([]int, 0, len(r.orphans))
	for id := range r.orphans {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		if rt := r.orphans[id].route; rt.owner.kind != "" {
			add(rt)
		}
	}
	for _, k := range keys {
		if _, ok := live[k]; !ok {
			continue
		}
		for _, o := range keys {
			if o == k {
				continue
			}
			if _, ok := live[o]; ok && hotkey.Overlap(want[k].hk, want[o].hk) {
				f := newFailure(want[k].owner.kind, want[k].owner.scriptID, want[k].name, want[k].owner.field, want[k].hk)
				f.Code, f.Reason = bridge.CodeHotkeyConflict, bridge.FailureReasonOverlap
				f.Also = &bridge.HotkeyRef{Kind: want[o].owner.kind, ScriptID: want[o].owner.scriptID, Name: want[o].name, Field: want[o].owner.field, Display: bridge.DisplayHotkey(want[o].hk)}
				if f.Kind == "app" {
					app = append(app, f)
				} else {
					scr = append(scr, f)
				}
			}
		}
	}
	r.report("app", app)
	r.report("script", scr)
}

// mutateLocked changes the desired state: applied now, or queued while a Reserve is open.
func (r *hotkeyRouter) mutateLocked(fn func(*state), scriptList bool) {
	if r.frozen {
		return
	}
	if r.tx != nil {
		r.queued = append(r.queued, queuedMut{fn, scriptList})
		return
	}
	r.retryOrphansLocked()
	next := r.cur.clone()
	fn(&next)
	tx, _ := r.beginLocked(next, false)
	r.commitLocked(tx)
}

type txHandle struct {
	r *hotkeyRouter
	t *rtx
}

type inertTx struct{}

func (inertTx) Commit() {}
func (inertTx) Abort()  {}

func (r *hotkeyRouter) reserveLocked(fn func(*state)) (bridge.HotkeyTx, error) {
	if r.frozen {
		return inertTx{}, nil
	}
	if r.tx != nil {
		return nil, bridge.ErrHotkeyBusy
	}
	r.retryOrphansLocked()
	next := r.cur.clone()
	fn(&next)
	t, err := r.beginLocked(next, true)
	if err != nil {
		return nil, err
	}
	r.tx = t
	return &txHandle{r, t}, nil
}

func (h *txHandle) finish(commit bool) {
	r := h.r
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tx != h.t {
		return
	}
	r.tx = nil
	if commit {
		r.commitLocked(h.t)
	} else {
		h.t.release(h.t.added, h.t.want)
		r.republishLocked()
	}
	q := r.queued
	r.queued = nil
	for _, m := range q {
		fn := m.fn
		if !commit && m.scriptList { // never let the failed save's edits through, whatever else the list carries
			fn = func(st *state) { m.fn(st); st.scripts = revertTxEdits(st.scripts, r.cur.scripts, h.t.next.scripts) }
		}
		r.mutateLocked(fn, m.scriptList)
	}
}

// revertTxEdits is list with every script the failed tx changed (by ID) put back to its committed
// version; a script the tx added is dropped, and a script absent from list stays absent.
func revertTxEdits(list, committed, attempted []model.Script) []model.Script {
	byID := func(l []model.Script) map[string]model.Script {
		m := make(map[string]model.Script, len(l))
		for _, sc := range l {
			m[sc.ID] = sc
		}
		return m
	}
	old, att := byID(committed), byID(attempted)
	changed := func(id string) bool {
		o, hadOld := old[id]
		a, hadAtt := att[id]
		return hadOld != hadAtt || (hadOld && !reflect.DeepEqual(o, a))
	}
	out := make([]model.Script, 0, len(list))
	for _, sc := range list {
		if !changed(sc.ID) {
			out = append(out, sc)
		} else if o, ok := old[sc.ID]; ok {
			out = append(out, o)
		}
	}
	return out
}

func (h *txHandle) Commit() { h.finish(true) }
func (h *txHandle) Abort()  { h.finish(false) }

func (r *hotkeyRouter) countOwners(kind string) int {
	n := 0
	for _, rt := range *r.routes.Load() {
		if rt.owner.kind == kind {
			n++
		}
	}
	return n
}

var _ hotkey.ChordRegistry = (*hotkey.Manager)(nil)
