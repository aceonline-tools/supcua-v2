package main

import (
	"github.com/yanmad27/supcua-v2/bridge"
	"github.com/yanmad27/supcua-v2/hotkey"
	"github.com/yanmad27/supcua-v2/model"
)

// A registry that also implements hotkey.ChordRegistry handles modifier-only bindings; the Windows
// Manager does (M2 supplies the hook), and a registry without it refuses them.
type hotkeyRegistry interface {
	Register(model.Hotkey, hotkey.HotkeyCallback) (int, error)
	Unregister(int) error
}

// fixedHotkeys is the fixed-app-hotkey side of the hotkey router.
//
// Startup is deferred: add only records the desired hotkey and callback; start (off the UI
// thread, after the pump runs) registers whatever is desired at that moment. A change that lands
// before start just updates the desired hotkey, so startup can never re-apply an older value.
type fixedHotkeys struct {
	r       *hotkeyRouter
	on      bool
	pending bool
}

func newFixedHotkeys(mgr hotkeyRegistry, on bool) *fixedHotkeys {
	return newFixedHotkeysOn(newHotkeyRouter(mgr, nil, nil), on)
}

func newFixedHotkeysOn(r *hotkeyRouter, on bool) *fixedHotkeys {
	return &fixedHotkeys{r: r, on: on, pending: on}
}

func (f *fixedHotkeys) liveLocked() bool { return f.on && !f.pending }

func (f *fixedHotkeys) setPreview(kind string, p hotkey.Preview) {
	f.r.mu.Lock()
	defer f.r.mu.Unlock()
	f.r.mutateLocked(func(st *state) { d := st.fixed[kind]; d.pv = &p; st.fixed[kind] = d }, false)
}

func (f *fixedHotkeys) add(kind string, hk model.Hotkey, cb hotkey.HotkeyCallback) {
	f.r.mu.Lock()
	defer f.r.mu.Unlock()
	live := f.liveLocked()
	f.r.mutateLocked(func(st *state) {
		d := st.fixed[kind]
		d.hk, d.cb = hk, cb
		st.fixed[kind], st.fixedLive = d, live
	}, false)
}

// start registers the latest desired hotkeys and ends the deferred phase.
func (f *fixedHotkeys) start() {
	f.r.mu.Lock()
	defer f.r.mu.Unlock()
	f.pending = false
	live := f.liveLocked()
	f.r.mutateLocked(func(st *state) { st.fixedLive = live }, false)
}

// stop forbids further registration (shutdown).
func (f *fixedHotkeys) stop() {
	f.r.mu.Lock()
	f.r.frozen = true
	f.r.mu.Unlock()
}

func (f *fixedHotkeys) count() int { return f.r.countOwners("app") }

// desired is the committed value of a fixed hotkey.
func (f *fixedHotkeys) desired(kind string) model.Hotkey {
	f.r.mu.Lock()
	defer f.r.mu.Unlock()
	return f.r.cur.fixed[kind].hk
}

// reserve stages new values for fixed hotkeys (several at once: a swap included). They are
// published, and the old combos released, only on Commit.
func (f *fixedHotkeys) reserve(changes map[string]model.Hotkey) (bridge.HotkeyTx, error) {
	f.r.mu.Lock()
	defer f.r.mu.Unlock()
	live := f.liveLocked()
	return f.r.reserveLocked(func(st *state) {
		for kind, hk := range changes {
			d := st.fixed[kind]
			d.hk = hk
			st.fixed[kind] = d
		}
		st.fixedLive = live
	})
}

// rebind changes one fixed hotkey at once (reserve + commit).
func (f *fixedHotkeys) rebind(kind string, hk model.Hotkey) error {
	tx, err := f.reserve(map[string]model.Hotkey{kind: hk})
	if err != nil {
		return err
	}
	tx.Commit()
	return nil
}
