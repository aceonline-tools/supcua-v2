package main

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/yanmad27/supcua-v2/bridge"
	"github.com/yanmad27/supcua-v2/hotkey"
	"github.com/yanmad27/supcua-v2/model"
)

// osSim behaves like RegisterHotKey: a combo held by another app or by this process is refused.
type osSim struct {
	mu        sync.Mutex
	next      int
	live      map[int]model.Hotkey
	otherApp  map[string]bool
	unregs    int
	failAfter map[string]bool // refuse these combos only when asked to register them a second time (the replacement step)
}

func newOSSim() *osSim { return &osSim{live: map[int]model.Hotkey{}, otherApp: map[string]bool{}} }

func (o *osSim) Register(hk model.Hotkey, _ hotkey.HotkeyCallback) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	d := bridge.DisplayHotkey(hk)
	if o.otherApp[d] {
		return 0, errors.New("held by another app")
	}
	for _, l := range o.live {
		if bindingChecker.HotkeysEqual(l, hk) {
			return 0, errors.New("already registered")
		}
	}
	o.next++
	o.live[o.next] = hk
	return o.next, nil
}

func (o *osSim) Unregister(id int) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.unregs++
	delete(o.live, id)
	return nil
}

func (o *osSim) combos() map[string]bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	m := map[string]bool{}
	for _, h := range o.live {
		m[bridge.DisplayHotkey(h)] = true
	}
	return m
}

func prodSet(os *osSim, active bool) (*scriptHotkeySet, *failureSink) {
	var sink failureSink
	fl := newHotkeyFailureLog(sink.put)
	s := newScriptHotkeySet(func() bool { return active }, nil, os.Unregister)
	s.reg = os
	s.plan = func(sc []model.Script) map[string]reg {
		return planScriptBindings(&fakeRunner{}, os, sc, s.scriptByID)
	}
	s.report = func(l []bridge.HotkeyFailure) { fl.set("script", l) }
	return s, &sink
}

func tScript(id string, enabled bool, hk *model.Hotkey) model.Script {
	return model.Script{ID: id, Name: id, Enabled: enabled, HotkeyMode: "toggle", ToggleHotkey: hk}
}

func hkc(key string, mods ...string) *model.Hotkey { return &model.Hotkey{Modifiers: mods, Key: key} }

func reserveErr(t *testing.T, s *scriptHotkeySet, next []model.Script) *bridge.ReserveError {
	t.Helper()
	tx, err := s.Reserve(next)
	if err == nil {
		tx.Abort()
		t.Fatal("reservation should have been refused")
	}
	var re *bridge.ReserveError
	if !errors.As(err, &re) {
		t.Fatalf("error type %T", err)
	}
	return re
}

// Regression (item 1): re-enabling a disabled script whose combo another app owns must be refused
// at save time, not persisted and then fail.
func TestReEnablingScriptWithForeignComboIsRefusedBeforePersist(t *testing.T) {
	os := newOSSim()
	os.otherApp["ctrl + f9"] = true
	s, _ := prodSet(os, true)
	s.SetScripts([]model.Script{tScript("a", false, hkc("f9", "ctrl"))})
	re := reserveErr(t, s, []model.Script{tScript("a", true, hkc("f9", "ctrl"))})
	if re.ScriptID != "a" || re.Field != "toggle_hotkey" {
		t.Fatalf("%+v", re)
	}
	if len(os.combos()) != 0 {
		t.Fatalf("nothing may stay registered: %v", os.combos())
	}
}

// Regression (item 1): re-saving an unchanged binding that failed at startup is not blocked by the
// refusal that was already known, and a binding the app really holds is not probed against itself.
func TestResavingUnchangedFailedBindingIsNotBlockedAndHeldOnesAreKept(t *testing.T) {
	os := newOSSim()
	os.otherApp["win + f9"] = true
	s, sink := prodSet(os, true)
	a := tScript("a", true, hkc("f9", "win"))
	b := tScript("b", true, hkc("f8", "ctrl"))
	s.SetScripts([]model.Script{a, b})
	sink.wait(t, 1) // a failed at startup, b is live
	renamed := a
	renamed.Name = "renamed"
	next := []model.Script{renamed, b}
	tx, err := s.Reserve(next)
	if err != nil {
		t.Fatalf("an unchanged, already-known refusal must not block the save: %v", err)
	}
	s.SetScripts(next) // the bridge syncs the list while it queues the save
	tx.Commit()
	if c := os.combos(); !c["ctrl + f8"] || len(c) != 1 {
		t.Fatalf("held binding disturbed: %v", c)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if got := sink.wait(t, 1); got[0].Name == "renamed" {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("failure report keeps a stale name: %+v", sink.wait(t, 1)[0])
}

// Regression (item 2): a refusal at the replacement step keeps the old live binding and releases
// anything partly registered; commit then releases the old one.
func TestReplacementRefusalKeepsOldBindingAndSuccessReleasesIt(t *testing.T) {
	os := newOSSim()
	s, _ := prodSet(os, true)
	old := tScript("a", true, hkc("f8", "ctrl"))
	other := tScript("b", true, hkc("f7", "alt"))
	s.SetScripts([]model.Script{old, other})
	os.otherApp["win + f9"] = true

	reserveErr(t, s, []model.Script{tScript("a", true, hkc("f9", "win")), tScript("b", true, hkc("f6", "alt"))})
	if c := os.combos(); !c["ctrl + f8"] || !c["alt + f7"] || len(c) != 2 {
		t.Fatalf("old bindings must survive a refused replacement untouched: %v", c)
	}

	next := []model.Script{tScript("a", true, hkc("f10", "win")), other}
	tx, err := s.Reserve(next)
	if err != nil {
		t.Fatal(err)
	}
	if c := os.combos(); !c["ctrl + f8"] || !c["win + f10"] {
		t.Fatalf("reserved new combo and old one must coexist until commit: %v", c)
	}
	s.SetScripts(next)
	tx.Commit()
	if c := os.combos(); c["ctrl + f8"] || !c["win + f10"] || !c["alt + f7"] || len(c) != 2 {
		t.Fatalf("after commit: %v", c)
	}

	tx, err = s.Reserve([]model.Script{tScript("a", true, hkc("f11", "win")), other})
	if err != nil {
		t.Fatal(err)
	}
	tx.Abort() // reservation dropped before the list was synced
	if c := os.combos(); !c["win + f10"] || c["win + f11"] || len(c) != 2 {
		t.Fatalf("abort must release the reservation only: %v", c)
	}
}

// Reusing a combo that another binding is giving up needs an early release; a refusal later in
// the batch must put the old binding back.
func TestMovedComboIsRestoredWhenALaterReplacementIsRefused(t *testing.T) {
	os := newOSSim()
	s, _ := prodSet(os, true)
	a := tScript("a", true, hkc("f8", "ctrl"))
	s.SetScripts([]model.Script{a, tScript("b", true, nil)})
	os.otherApp["win + f9"] = true
	re := reserveErr(t, s, []model.Script{tScript("a", true, nil), tScript("b", true, hkc("f8", "ctrl")), tScript("c", true, hkc("f9", "win"))})
	_ = re
	if c := os.combos(); !c["ctrl + f8"] || len(c) != 1 {
		t.Fatalf("a's binding must be live again: %v", c)
	}
	// and it is still functional: a later normal replacement works
	next := []model.Script{tScript("a", true, nil), tScript("b", true, hkc("f8", "ctrl"))}
	tx, err := s.Reserve(next)
	if err != nil {
		t.Fatal(err)
	}
	s.SetScripts(next)
	tx.Commit()
	if c := os.combos(); !c["ctrl + f8"] || len(c) != 1 {
		t.Fatalf("%v", c)
	}
}

func TestInactiveStateReservesNothing(t *testing.T) {
	os := newOSSim()
	os.otherApp["win + f9"] = true
	s, _ := prodSet(os, false)
	s.SetScripts([]model.Script{tScript("a", true, nil)})
	tx, err := s.Reserve([]model.Script{tScript("a", true, hkc("f9", "win"))})
	if err != nil {
		t.Fatalf("with hotkeys suspended there is nothing to reserve: %v", err)
	}
	tx.Commit()
}

// While a reservation is open, the save's own list sync must not re-register its combos.
func TestSyncDuringOpenReservationDoesNotDoubleRegister(t *testing.T) {
	os := newOSSim()
	s, sink := prodSet(os, true)
	s.SetScripts([]model.Script{tScript("a", true, hkc("f8", "ctrl"))})
	next := []model.Script{tScript("a", true, hkc("f9", "ctrl"))}
	tx, err := s.Reserve(next)
	if err != nil {
		t.Fatal(err)
	}
	s.SetScripts(next) // what the bridge does while queueing the save
	tx.Commit()
	if c := os.combos(); !c["ctrl + f9"] || c["ctrl + f8"] || len(c) != 1 {
		t.Fatalf("%v", c)
	}
	sink.wait(t, 0)
}

func TestScriptCallbackRunsTheCurrentScriptAfterAnEdit(t *testing.T) {
	os := newOSSim()
	var started []string
	run := &startRecorder{ids: &started}
	s := newScriptHotkeySet(func() bool { return true }, nil, os.Unregister)
	s.reg = os
	s.plan = func(sc []model.Script) map[string]reg { return planScriptBindings(run, os, sc, s.scriptByID) }
	a := tScript("a", true, hkc("f8", "ctrl"))
	a.Name = "v1"
	s.SetScripts([]model.Script{a})
	a.Name = "v2" // same combo: the binding stays registered
	s.SetScripts([]model.Script{a})
	for _, l := range s.live {
		l.cb(0, 0)
	}
	if len(started) != 1 || started[0] != "v2" {
		t.Fatalf("started %v", started)
	}
}

type startRecorder struct{ ids *[]string }

func (r *startRecorder) GetRunningScriptID() string { return "" }
func (r *startRecorder) StartScriptFromHotkey(s model.Script, _ uint64) {
	*r.ids = append(*r.ids, s.Name)
}
func (r *startRecorder) StopRunningScriptFromHotkey(uint64) {}

// Item 4: swapping two fixed hotkeys is one batch; a refusal rolls back to the full old set.
func TestFixedSwapSucceedsAsOneBatch(t *testing.T) {
	os := newOSSim()
	f := newFixedHotkeys(os, true)
	f.add(bridge.HotkeyGlobal, model.Hotkey{Key: "rctrl"}, func(int, uint64) {})
	f.add(bridge.HotkeyOverlay, combo("o", "ctrl"), func(int, uint64) {})
	f.start()
	err := f.rebindAll(map[string]model.Hotkey{bridge.HotkeyGlobal: combo("o", "ctrl"), bridge.HotkeyOverlay: {Key: "rctrl"}})
	if err != nil {
		t.Fatalf("swap: %v", err)
	}
	if f.cur[bridge.HotkeyGlobal].Key != "o" || f.cur[bridge.HotkeyOverlay].Key != "rctrl" || f.count() != 2 {
		t.Fatalf("cur %+v count %d", f.cur, f.count())
	}
	if c := os.combos(); !c["ctrl + o"] || !c["rctrl"] || len(c) != 2 {
		t.Fatalf("%v", c)
	}
}

func TestFixedBatchRefusalRestoresTheWholeOldSet(t *testing.T) {
	os := newOSSim()
	os.otherApp["win + f9"] = true
	f := newFixedHotkeys(os, true)
	f.add(bridge.HotkeyGlobal, combo("f1"), func(int, uint64) {})
	f.add(bridge.HotkeyOverlay, combo("o", "ctrl"), func(int, uint64) {})
	f.start()
	// global takes overlay's combo (needs overlay's early release); overlay's new combo is refused.
	err := f.rebindAll(map[string]model.Hotkey{bridge.HotkeyGlobal: combo("o", "ctrl"), bridge.HotkeyOverlay: combo("f9", "win")})
	if err == nil {
		t.Fatal("must be refused")
	}
	if c := os.combos(); !c["f1"] || !c["ctrl + o"] || len(c) != 2 {
		t.Fatalf("old set must be live: %v", c)
	}
	if f.cur[bridge.HotkeyGlobal].Key != "f1" || f.cur[bridge.HotkeyOverlay].Key != "o" || f.count() != 2 {
		t.Fatalf("desired values changed: %+v", f.cur)
	}
	// the restored bindings are tracked: a later rebind releases them properly
	if err := f.rebindAll(map[string]model.Hotkey{bridge.HotkeyGlobal: combo("f2")}); err != nil {
		t.Fatal(err)
	}
	if c := os.combos(); !c["f2"] || c["f1"] || !c["ctrl + o"] || len(c) != 2 {
		t.Fatalf("%v", c)
	}
}
