package main

import (
	"log"
	"sync"

	"github.com/yanmad27/supcua-v2/bridge"
	"github.com/yanmad27/supcua-v2/hotkey"
	"github.com/yanmad27/supcua-v2/model"
)

type hotkeyRegistry interface {
	Register(model.Hotkey, hotkey.HotkeyCallback) (int, error)
	Unregister(int) error
}

// fixedHotkeys owns the global and overlay hotkey registrations and re-binds them with
// restore-on-failure (bridge.Host.RebindHotkey).
//
// Startup is deferred: add only records the desired hotkey and callback; start (off the UI
// thread, after the pump runs) registers whatever is desired at that moment. A rebind that
// lands before start just updates the desired hotkey, so startup can never re-apply an older
// value. stop (shutdown) forbids any further registration.
type fixedHotkeys struct {
	mu      sync.Mutex
	mgr     hotkeyRegistry
	on      bool
	pending bool
	stopped bool
	order   []string
	ids     map[string]int
	cur     map[string]model.Hotkey
	cb      map[string]hotkey.HotkeyCallback
	pv      map[string]*hotkey.Preview
	fails   *hotkeyFailureLog
	failed  map[string]bool
}

var fixedFields = map[string]string{bridge.HotkeyGlobal: "global_hotkey", bridge.HotkeyOverlay: "overlay_hotkey", bridge.HotkeyCapture: "capture_hotkey"}

// reportLocked republishes which fixed hotkeys are currently refused by the OS.
func (f *fixedHotkeys) reportLocked(kind string, failed bool) {
	if f.fails == nil {
		return
	}
	if f.failed == nil {
		f.failed = map[string]bool{}
	}
	f.failed[kind] = failed
	var list []bridge.HotkeyFailure
	for _, k := range f.order {
		if f.failed[k] {
			list = append(list, newFailure("app", "", "", fixedFields[k], f.cur[k]))
		}
	}
	f.fails.set("app", list)
}

func newFixedHotkeys(mgr hotkeyRegistry, on bool) *fixedHotkeys {
	return &fixedHotkeys{mgr: mgr, on: on, pending: on, ids: map[string]int{}, cur: map[string]model.Hotkey{}, cb: map[string]hotkey.HotkeyCallback{}, pv: map[string]*hotkey.Preview{}}
}

func (f *fixedHotkeys) registerLocked(kind string) {
	hk := f.cur[kind]
	if !f.on || hk.Key == "" || f.ids[kind] != 0 {
		return
	}
	id, err := f.mgr.Register(hk, f.cb[kind])
	if err != nil {
		log.Printf("warning: failed to register %s hotkey: %v", kind, err)
		f.reportLocked(kind, true)
		return
	}
	f.ids[kind] = id
	f.reportLocked(kind, false)
	if pv := f.pv[kind]; pv != nil {
		if b, ok := f.mgr.(previewBinder); ok {
			b.SetPreview(id, *pv)
		}
	}
}

// setPreview attaches a key-down overlay preview to kind's hotkey (used when it is a bare modifier).
func (f *fixedHotkeys) setPreview(kind string, p hotkey.Preview) {
	f.mu.Lock()
	f.pv[kind] = &p
	f.mu.Unlock()
}

func (f *fixedHotkeys) add(kind string, hk model.Hotkey, cb hotkey.HotkeyCallback) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, known := f.cb[kind]; !known {
		f.order = append(f.order, kind)
	}
	f.cur[kind], f.cb[kind] = hk, cb
	if f.pending || f.stopped {
		return
	}
	f.registerLocked(kind)
}

// start registers the latest desired hotkeys and ends the deferred phase.
func (f *fixedHotkeys) start() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pending = false
	if f.stopped {
		return
	}
	for _, kind := range f.order {
		f.registerLocked(kind)
	}
}

// stop forbids further registrations; it waits for one in flight (bounded by hotkey.RegisterTimeout).
func (f *fixedHotkeys) stop() {
	f.mu.Lock()
	f.stopped = true
	f.mu.Unlock()
}

func (f *fixedHotkeys) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, id := range f.ids {
		if id != 0 {
			n++
		}
	}
	return n
}

func (f *fixedHotkeys) rebind(kind string, hk model.Hotkey) error {
	return f.rebindAll(map[string]model.Hotkey{kind: hk})
}

func (f *fixedHotkeys) boundFor(kind string) func(int) {
	return func(id int) {
		if pv := f.pv[kind]; pv != nil {
			if b, ok := f.mgr.(previewBinder); ok {
				b.SetPreview(id, *pv)
			}
		}
	}
}

// rebindAll applies several fixed-hotkey changes as one batch (a swap of two hotkeys included):
// every new combo is registered before the replaced ones are released, and on any refusal what
// was registered is released again and every previous binding is live again, so the full old set
// survives. Desired values change only on success.
func (f *fixedHotkeys) rebindAll(changes map[string]model.Hotkey) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	live := map[string]reg{}
	want := map[string]reg{}
	applied := map[string]model.Hotkey{}
	for kind, hk := range changes {
		applied[kind] = hk
	}
	for _, kind := range f.order {
		cb := f.cb[kind]
		if kind == bridge.HotkeyCapture || !f.on || cb == nil || f.pending || f.stopped {
			if hk, ok := applied[kind]; ok { // nothing registered for it: only the desired value moves
				f.cur[kind] = hk
				delete(applied, kind)
			}
			continue
		}
		if id := f.ids[kind]; id != 0 {
			live[kind] = reg{id: id, hk: f.cur[kind], cb: cb, bound: f.boundFor(kind), field: fixedFields[kind]}
		}
		hk := f.cur[kind]
		if next, ok := applied[kind]; ok {
			hk = next
		}
		if hk.Key != "" {
			want[kind] = reg{hk: hk, cb: cb, bound: f.boundFor(kind), field: fixedFields[kind]}
		}
	}
	tx, _, err := buildTx(f.mgr, live, want, func(kind string) bool { _, changed := applied[kind]; return changed })
	if err != nil {
		for kind, l := range live {
			f.ids[kind] = l.id // early-released bindings were re-registered under new ids
		}
		return err
	}
	tx.Commit()
	for kind := range live {
		f.ids[kind] = 0
	}
	for kind, n := range tx.next {
		f.ids[kind] = n.id
	}
	for kind, hk := range applied {
		f.cur[kind] = hk
		f.reportLocked(kind, tx.next[kind].id == 0 && hk.Key != "")
	}
	return nil
}
