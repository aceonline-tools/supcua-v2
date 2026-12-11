package main

import (
	"errors"
	"sort"
	"sync"
	"sync/atomic"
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
	cbs       map[int]hotkey.HotkeyCallback
	otherApp  map[string]bool
	failUnreg map[string]bool
	calls     []string // "reg:<combo>" / "unreg:<combo>"
	gate      chan struct{}
}

func newOSSim() *osSim {
	return &osSim{live: map[int]model.Hotkey{}, cbs: map[int]hotkey.HotkeyCallback{}, otherApp: map[string]bool{}, failUnreg: map[string]bool{}}
}

func (o *osSim) Register(hk model.Hotkey, cb hotkey.HotkeyCallback) (int, error) {
	if o.gate != nil {
		<-o.gate
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	k := comboKey(hk)
	o.calls = append(o.calls, "reg:"+k)
	if o.otherApp[k] {
		return 0, errors.New("held by another app")
	}
	for _, l := range o.live {
		if comboKey(l) == k {
			return 0, errors.New("already registered")
		}
	}
	o.next++
	o.live[o.next], o.cbs[o.next] = hk, cb
	return o.next, nil
}

func (o *osSim) Unregister(id int) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	k := comboKey(o.live[id])
	o.calls = append(o.calls, "unreg:"+k)
	if o.failUnreg[k] {
		return errors.New("unregister failed")
	}
	delete(o.live, id)
	delete(o.cbs, id)
	return nil
}

func (o *osSim) combos() map[string]bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	m := map[string]bool{}
	for _, h := range o.live {
		m[comboKey(h)] = true
	}
	return m
}

func (o *osSim) callLog() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.calls...)
}

func (o *osSim) clearLog() { o.mu.Lock(); o.calls = nil; o.mu.Unlock() }

// press delivers a key press to whichever registration holds combo, as the OS would.
func (o *osSim) press(combo string) {
	o.mu.Lock()
	var cb hotkey.HotkeyCallback
	var id int
	for i, h := range o.live {
		if comboKey(h) == combo {
			cb, id = o.cbs[i], i
		}
	}
	o.mu.Unlock()
	if cb != nil {
		cb(id, 1)
	}
}

func hkc(key string, mods ...string) *model.Hotkey { return &model.Hotkey{Modifiers: mods, Key: key} }

func tScript(id string, enabled bool, hk *model.Hotkey) model.Script {
	return model.Script{ID: id, Name: id, Enabled: enabled, HotkeyMode: "toggle", ToggleHotkey: hk}
}

type rig struct {
	os    *osSim
	run   *fakeRunner
	r     *hotkeyRouter
	set   *scriptHotkeySet
	fixed *fixedHotkeys
	sink  *failureSink
	state *atomic.Bool
}

func newRouterRig(active bool) *rig {
	g := &rig{os: newOSSim(), run: &fakeRunner{}, sink: &failureSink{}, state: &atomic.Bool{}}
	g.state.Store(active)
	fl := newHotkeyFailureLog(g.sink.put)
	g.r = newHotkeyRouter(g.os, g.run, fl.set)
	g.set = newScriptHotkeySet(g.state.Load, g.r)
	g.fixed = newFixedHotkeysOn(g.r, true)
	return g
}

func (g *rig) startFixed(global, overlay model.Hotkey) {
	g.fixed.add(bridge.HotkeyGlobal, global, func(int, uint64) {})
	g.fixed.add(bridge.HotkeyOverlay, overlay, func(int, uint64) {})
	g.fixed.start()
}

func reserveErr(t *testing.T, s *scriptHotkeySet, next []model.Script) *bridge.ReserveError {
	t.Helper()
	tx, err := s.Reserve(next)
	if err == nil {
		tx.Abort()
		t.Fatal("reservation should have been refused")
	}
	var re *bridge.ReserveError
	if !errors.As(err, &re) {
		t.Fatalf("error type %T: %v", err, err)
	}
	return re
}

func sameSet(got map[string]bool, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	for _, w := range want {
		if !got[w] {
			return false
		}
	}
	return true
}

type failureSink struct {
	mu   sync.Mutex
	last []bridge.HotkeyFailure
}

func (s *failureSink) put(l []bridge.HotkeyFailure) { s.mu.Lock(); s.last = l; s.mu.Unlock() }

func (s *failureSink) wait(t *testing.T, want int) []bridge.HotkeyFailure {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		l := s.last
		s.mu.Unlock()
		if len(l) == want {
			return l
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("failures never reached %d", want)
	return nil
}

func combo(key string, mods ...string) model.Hotkey { return model.Hotkey{Modifiers: mods, Key: key} }

// registerScriptHotkeys registers scripts on a throwaway router and returns the OS ids (wiring tests).
func registerScriptHotkeys(run scriptRunner, reg hotkeyRegistrar, scripts []model.Script) []int {
	rt := newHotkeyRouter(registryOf(reg), run, nil)
	set := newScriptHotkeySet(func() bool { return true }, rt)
	set.SetScripts(scripts)
	var ids []int
	for _, l := range rt.live {
		ids = append(ids, l.id)
	}
	sort.Ints(ids)
	return ids
}

type registerOnly struct{ hotkeyRegistrar }

func (registerOnly) Unregister(int) error { return nil }

func registryOf(r hotkeyRegistrar) hotkeyRegistry {
	if full, ok := r.(hotkeyRegistry); ok {
		return full
	}
	return registerOnly{r}
}

// ---- the transaction model ----

func TestReEnablingScriptWithForeignComboIsRefusedBeforePersist(t *testing.T) {
	g := newRouterRig(true)
	g.os.otherApp["ctrl+f9"] = true
	g.set.SetScripts([]model.Script{tScript("a", false, hkc("f9", "ctrl"))})
	if re := reserveErr(t, g.set, []model.Script{tScript("a", true, hkc("f9", "ctrl"))}); re.ScriptID != "a" || re.Field != "toggle_hotkey" {
		t.Fatalf("%+v", re)
	}
	if len(g.os.combos()) != 0 {
		t.Fatalf("nothing may stay registered: %v", g.os.combos())
	}
}

func TestResavingUnchangedFailedBindingIsNotBlockedAndHeldOnesAreKept(t *testing.T) {
	g := newRouterRig(true)
	g.os.otherApp["win+f9"] = true
	a, b := tScript("a", true, hkc("f9", "win")), tScript("b", true, hkc("f8", "ctrl"))
	g.set.SetScripts([]model.Script{a, b})
	got := g.sink.wait(t, 1)
	if got[0].Name != "a" {
		t.Fatalf("%+v", got)
	}
	a.Name = "renamed"
	next := []model.Script{a, b}
	tx, err := g.set.Reserve(next)
	if err != nil {
		t.Fatalf("an unchanged, already-known refusal must not block the save: %v", err)
	}
	g.set.SetScripts(next)
	tx.Commit()
	if !sameSet(g.os.combos(), "ctrl+f8") {
		t.Fatalf("held binding disturbed: %v", g.os.combos())
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if l := g.sink.wait(t, 1); l[0].Name == "renamed" {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the failure report keeps a stale name")
}

func TestReplacementRefusalKeepsOldBindingAndSuccessReleasesIt(t *testing.T) {
	g := newRouterRig(true)
	old, other := tScript("a", true, hkc("f8", "ctrl")), tScript("b", true, hkc("f7", "alt"))
	g.set.SetScripts([]model.Script{old, other})
	g.os.otherApp["win+f9"] = true
	reserveErr(t, g.set, []model.Script{tScript("a", true, hkc("f9", "win")), tScript("b", true, hkc("f6", "alt"))})
	if !sameSet(g.os.combos(), "ctrl+f8", "alt+f7") {
		t.Fatalf("old bindings must survive a refused replacement: %v", g.os.combos())
	}
	next := []model.Script{tScript("a", true, hkc("f10", "win")), other}
	tx, err := g.set.Reserve(next)
	if err != nil {
		t.Fatal(err)
	}
	if !sameSet(g.os.combos(), "ctrl+f8", "win+f10", "alt+f7") {
		t.Fatalf("old and reserved combos coexist until commit: %v", g.os.combos())
	}
	tx.Commit()
	if !sameSet(g.os.combos(), "win+f10", "alt+f7") {
		t.Fatalf("after commit: %v", g.os.combos())
	}
}

// Finding 1: list sync arrives from the save's own queueing, then the flush fails and the tx aborts.
func TestAbortAfterSyncOfTheFailedListKeepsTheCommittedState(t *testing.T) {
	g := newRouterRig(true)
	old := tScript("a", true, hkc("f8", "ctrl"))
	old.Name = "old"
	g.set.SetScripts([]model.Script{old})
	failedList := []model.Script{tScript("a", true, hkc("f9", "ctrl"))}
	tx, err := g.set.Reserve(failedList)
	if err != nil {
		t.Fatal(err)
	}
	g.set.SetScripts(failedList) // queueFor's sync of the new list
	tx.Abort()                   // the flush failed
	if !sameSet(g.os.combos(), "ctrl+f8") {
		t.Fatalf("the rejected combo must not be registered and the old one must stay: %v", g.os.combos())
	}
	g.os.press("ctrl+f8")
	if len(g.run.starts) != 1 {
		t.Fatalf("old callback must still run: %v", g.run.starts)
	}
}

// Hole 1: an unrelated sync recorded during the tx is a real change and survives an abort.
func TestAbortStillAppliesAnUnrelatedSyncRecordedDuringTheTx(t *testing.T) {
	g := newRouterRig(true)
	a, b := tScript("a", true, hkc("f8", "ctrl")), tScript("b", true, hkc("f7", "alt"))
	g.set.SetScripts([]model.Script{a, b})
	tx, err := g.set.Reserve([]model.Script{tScript("a", true, hkc("f9", "ctrl")), b})
	if err != nil {
		t.Fatal(err)
	}
	g.set.SetScripts([]model.Script{a}) // another path deleted b meanwhile
	tx.Abort()
	if !sameSet(g.os.combos(), "ctrl+f8") {
		t.Fatalf("b's combo must be released, a's old one kept: %v", g.os.combos())
	}
}

// Moves and swaps are pure reroutes: the moved combo never touches the OS.
func TestMovedComboBetweenScriptsDoesNotTouchTheOS(t *testing.T) {
	g := newRouterRig(true)
	g.set.SetScripts([]model.Script{tScript("a", true, hkc("f8", "ctrl")), tScript("b", true, nil)})
	g.os.clearLog()
	next := []model.Script{tScript("a", true, nil), tScript("b", true, hkc("f8", "ctrl"))}
	tx, err := g.set.Reserve(next)
	if err != nil {
		t.Fatal(err)
	}
	g.set.SetScripts(next)
	tx.Commit()
	if log := g.os.callLog(); len(log) != 0 {
		t.Fatalf("a moved combo must not be unregistered or registered: %v", log)
	}
	g.os.press("ctrl+f8")
	if len(g.run.starts) != 1 || g.run.starts[0] != "b" {
		t.Fatalf("the combo must now run b: %v", g.run.starts)
	}
}

func TestSwapOfTwoFixedHotkeysIsAPureReroute(t *testing.T) {
	g := newRouterRig(true)
	g.startFixed(combo("rctrl"), combo("o", "ctrl"))
	g.os.clearLog()
	tx, err := g.fixed.reserve(map[string]model.Hotkey{bridge.HotkeyGlobal: combo("o", "ctrl"), bridge.HotkeyOverlay: combo("rctrl")})
	if err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	if log := g.os.callLog(); len(log) != 0 {
		t.Fatalf("a swap must not touch the OS: %v", log)
	}
	if g.fixed.desired(bridge.HotkeyGlobal).Key != "o" || g.fixed.desired(bridge.HotkeyOverlay).Key != "rctrl" || g.fixed.count() != 2 {
		t.Fatal("desired values not swapped")
	}
}

func TestMoveCombinedWithLaterRefusalLeavesOldRoutingIntact(t *testing.T) {
	g := newRouterRig(true)
	g.set.SetScripts([]model.Script{tScript("a", true, hkc("f8", "ctrl")), tScript("b", true, nil)})
	g.os.otherApp["win+f9"] = true
	g.os.clearLog()
	reserveErr(t, g.set, []model.Script{tScript("a", true, nil), tScript("b", true, hkc("f8", "ctrl")), tScript("c", true, hkc("f9", "win"))})
	for _, c := range g.os.callLog() {
		if c == "unreg:ctrl+f8" || c == "reg:ctrl+f8" {
			t.Fatalf("the moved combo was touched: %v", g.os.callLog())
		}
	}
	g.os.press("ctrl+f8")
	if len(g.run.starts) != 1 || g.run.starts[0] != "a" {
		t.Fatalf("old routing must still run a: %v", g.run.starts)
	}
}

func TestFixedReserveAbortKeepsOldKeysAndDesiredValues(t *testing.T) {
	g := newRouterRig(true)
	g.startFixed(combo("f1"), combo("o", "ctrl"))
	tx, err := g.fixed.reserve(map[string]model.Hotkey{bridge.HotkeyGlobal: combo("f9", "win")})
	if err != nil {
		t.Fatal(err)
	}
	tx.Abort() // the config write failed
	g.os.otherApp["win+f9"] = true
	if !sameSet(g.os.combos(), "f1", "ctrl+o") || g.fixed.desired(bridge.HotkeyGlobal).Key != "f1" || g.fixed.count() != 2 {
		t.Fatalf("combos %v desired %+v", g.os.combos(), g.fixed.desired(bridge.HotkeyGlobal))
	}
}

func TestFixedRefusalLeavesEveryDesiredValueUnchanged(t *testing.T) {
	g := newRouterRig(true)
	g.startFixed(combo("f1"), combo("o", "ctrl"))
	g.fixed.add(bridge.HotkeyCapture, combo("p"), nil)
	g.os.otherApp["win+f9"] = true
	_, err := g.fixed.reserve(map[string]model.Hotkey{bridge.HotkeyCapture: combo("q"), bridge.HotkeyOverlay: combo("f9", "win")})
	if err == nil {
		t.Fatal("must be refused")
	}
	if g.fixed.desired(bridge.HotkeyCapture).Key != "p" || g.fixed.desired(bridge.HotkeyOverlay).Key != "o" {
		t.Fatalf("a failed batch changed desired values: %+v %+v", g.fixed.desired(bridge.HotkeyCapture), g.fixed.desired(bridge.HotkeyOverlay))
	}
	if !sameSet(g.os.combos(), "f1", "ctrl+o") {
		t.Fatalf("%v", g.os.combos())
	}
}

func TestOverlappingReservationsAreBusyNotSilentlySuccessful(t *testing.T) {
	g := newRouterRig(true)
	g.set.SetScripts([]model.Script{tScript("a", true, hkc("f8", "ctrl"))})
	first, err := g.set.Reserve([]model.Script{tScript("a", true, hkc("f9", "ctrl"))})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.set.Reserve([]model.Script{tScript("a", true, hkc("f10", "ctrl"))}); !errors.Is(err, bridge.ErrHotkeyBusy) {
		t.Fatalf("second reserve: %v", err)
	}
	if _, err := g.fixed.reserve(map[string]model.Hotkey{bridge.HotkeyGlobal: combo("f2")}); !errors.Is(err, bridge.ErrHotkeyBusy) {
		t.Fatalf("fixed reserve: %v", err)
	}
	first.Commit()
	if !sameSet(g.os.combos(), "ctrl+f9") {
		t.Fatalf("%v", g.os.combos())
	}
}

func TestInactiveStateReservesNothing(t *testing.T) {
	g := newRouterRig(false)
	g.os.otherApp["win+f9"] = true
	g.set.SetScripts([]model.Script{tScript("a", true, nil)})
	tx, err := g.set.Reserve([]model.Script{tScript("a", true, hkc("f9", "win"))})
	if err != nil {
		t.Fatalf("with hotkeys suspended there is nothing to reserve: %v", err)
	}
	tx.Commit()
	if len(g.os.combos()) != 0 {
		t.Fatal("registered while inactive")
	}
}

func TestDisabledScriptAndStaleRegistrationDoNotDispatch(t *testing.T) {
	g := newRouterRig(true)
	a := tScript("a", true, hkc("f8", "ctrl"))
	g.set.SetScripts([]model.Script{a})
	g.os.mu.Lock()
	var staleID int
	for id := range g.os.live {
		staleID = id
	}
	g.os.mu.Unlock()
	a.Enabled = false
	g.set.SetScripts([]model.Script{a}) // unregisters
	g.r.dispatch("ctrl+f8", staleID, 1)
	a.Enabled = true
	g.set.SetScripts([]model.Script{a}) // registers again under a new id
	g.r.dispatch("ctrl+f8", staleID, 1)
	if len(g.run.starts) != 0 {
		t.Fatalf("a disabled script or a stale id must never dispatch: %v", g.run.starts)
	}
	g.os.press("ctrl+f8")
	if len(g.run.starts) != 1 {
		t.Fatalf("the live registration must dispatch: %v", g.run.starts)
	}
}

func TestCallbackRunsTheCurrentScriptAfterAnEdit(t *testing.T) {
	g := newRouterRig(true)
	a := tScript("a", true, hkc("f8", "ctrl"))
	g.set.SetScripts([]model.Script{a})
	a.Name = "v2"
	g.os.clearLog()
	g.set.SetScripts([]model.Script{a})
	g.os.press("ctrl+f8")
	if len(g.run.starts) != 1 || len(g.os.callLog()) != 0 {
		t.Fatalf("starts %v os calls %v", g.run.starts, g.os.callLog())
	}
}

func TestUnregisterFailureLeavesNoStaleIDAndIsReported(t *testing.T) {
	g := newRouterRig(true)
	g.set.SetScripts([]model.Script{tScript("a", true, hkc("f8", "ctrl"))})
	g.os.failUnreg["ctrl+f8"] = true
	g.set.SetScripts([]model.Script{tScript("a", true, nil)})
	if len(g.r.live) != 0 || g.set.Count() != 0 {
		t.Fatalf("stale live entries: %v", g.r.live)
	}
	g.sink.wait(t, 1)
}

// Hole 2: legacy single-key and bare-modifier bindings pass through the router unchanged.
func TestLegacyBindingsSurviveReserveCommitAbortUnchanged(t *testing.T) {
	g := newRouterRig(true)
	var got []model.Hotkey
	rec := &recordingOS{osSim: g.os, seen: &got}
	g.r.reg = rec
	legacy := []model.Script{tScript("single", true, &model.Hotkey{Key: "F5"}), tScript("bare", true, &model.Hotkey{Modifiers: []string{}, Key: "rctrl"})}
	g.set.SetScripts(legacy)
	if len(got) != 2 {
		t.Fatalf("registered %+v", got)
	}
	for _, h := range got {
		if len(h.Modifiers) != 0 && h.Key != "rctrl" {
			t.Fatalf("the router must hand the OS layer the stored hotkey untouched: %+v", h)
		}
	}
	ids := map[string]int{}
	for k, l := range g.r.live {
		ids[k] = l.id
	}
	g.os.clearLog()
	extra := append(append([]model.Script{}, legacy...), tScript("combo", true, hkc("f9", "ctrl", "shift")))
	tx, _ := g.set.Reserve(extra)
	tx.Abort()
	tx, _ = g.set.Reserve(extra)
	g.set.SetScripts(extra)
	tx.Commit()
	for _, c := range g.os.callLog() {
		if c == "unreg:f5" || c == "unreg:rctrl" || c == "reg:f5" || c == "reg:rctrl" {
			t.Fatalf("legacy binding touched: %v", g.os.callLog())
		}
	}
	for k, id := range ids {
		if g.r.live[k].id != id {
			t.Fatalf("legacy registration %s changed id", k)
		}
	}
}

type recordingOS struct {
	*osSim
	seen *[]model.Hotkey
}

func (r *recordingOS) Register(hk model.Hotkey, cb hotkey.HotkeyCallback) (int, error) {
	*r.seen = append(*r.seen, hk)
	return r.osSim.Register(hk, cb)
}

// Hole 3: dispatch never takes the router mutex, so a Reserve blocked on the listener cannot stall it.
func TestDispatchDoesNotHangWhileReserveWaitsOnTheListener(t *testing.T) {
	g := newRouterRig(true)
	g.set.SetScripts([]model.Script{tScript("a", true, hkc("f8", "ctrl"))})
	g.os.gate = make(chan struct{})
	done := make(chan struct{})
	go func() {
		tx, err := g.set.Reserve([]model.Script{tScript("a", true, hkc("f8", "ctrl")), tScript("b", true, hkc("f9", "ctrl"))})
		if err == nil {
			tx.Abort()
		}
		close(done)
	}()
	time.Sleep(50 * time.Millisecond) // Reserve now holds the mutex, parked inside Register
	fired := make(chan struct{})
	go func() {
		g.os.mu.Lock()
		var id int
		for i := range g.os.live {
			id = i
		}
		cb := g.os.cbs[id]
		g.os.mu.Unlock()
		cb(id, 1)
		close(fired)
	}()
	select {
	case <-fired:
	case <-time.After(2 * time.Second):
		t.Fatal("dispatch blocked behind a Reserve waiting on the listener")
	}
	close(g.os.gate)
	<-done
}

func TestConcurrentSyncsLeaveNoOrphans(t *testing.T) {
	g := newRouterRig(true)
	scripts := []model.Script{tScript("a", true, hkc("f1")), tScript("b", true, hkc("f2")), tScript("c", true, hkc("f3"))}
	g.set.SetScripts(scripts)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				g.state.Store((i+j)%2 == 0)
				g.set.Reconcile()
			}
		}(i)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				g.set.SetScripts(scripts[:1+j%3])
			}
		}()
	}
	wg.Wait()
	g.state.Store(true)
	g.set.Reconcile()
	g.set.SetScripts(scripts)
	if len(g.os.combos()) != 3 || g.set.Count() != 3 || len(g.r.live) != 3 {
		t.Fatalf("os %v tracked %d routes %d", g.os.combos(), len(g.r.live), g.set.Count())
	}
}

func TestStartupAndReactivationFailuresReachTheNotifier(t *testing.T) {
	g := newRouterRig(true)
	g.os.otherApp["win+f9"] = true
	g.set.SetScripts([]model.Script{tScript("a", true, hkc("f9", "win"))})
	got := g.sink.wait(t, 1)
	if got[0].Kind != "script" || got[0].ScriptID != "a" || got[0].Field != "toggle_hotkey" || got[0].Display != "win + f9" || got[0].Code != bridge.CodeHotkeyRegisterFail {
		t.Fatalf("%+v", got)
	}
	g.state.Store(false)
	g.set.Reconcile()
	g.sink.wait(t, 0) // deliberately inactive: the refusal no longer applies
	g.state.Store(true)
	g.set.Reconcile()
	g.sink.wait(t, 1)
}

func TestFixedStartupRefusalIsReportedAndClearedByAGoodChange(t *testing.T) {
	g := newRouterRig(true)
	g.os.otherApp["win+f9"] = true
	g.fixed.add(bridge.HotkeyGlobal, combo("f9", "win"), func(int, uint64) {})
	g.fixed.start()
	got := g.sink.wait(t, 1)
	if got[0].Kind != "app" || got[0].Field != "global_hotkey" || got[0].Display != "win + f9" {
		t.Fatalf("%+v", got)
	}
	if err := g.fixed.rebind(bridge.HotkeyGlobal, combo("f8", "ctrl", "shift")); err != nil {
		t.Fatal(err)
	}
	g.sink.wait(t, 0)
}

// The bridge's in-memory list already carries the failed edit when an unrelated change lands.
func TestAbortNeverLetsTheFailedEditThroughAMixedDeferredList(t *testing.T) {
	for name, mutateB := range map[string]func(b model.Script) []model.Script{
		"delete": func(model.Script) []model.Script { return nil },
		"disable": func(b model.Script) []model.Script {
			b.Enabled = false
			return []model.Script{b}
		},
	} {
		g := newRouterRig(true)
		a, b := tScript("a", true, hkc("f8", "ctrl")), tScript("b", true, hkc("f7", "alt"))
		g.set.SetScripts([]model.Script{a, b})
		editedA := tScript("a", true, hkc("f9", "ctrl"))
		tx, err := g.set.Reserve([]model.Script{editedA, b})
		if err != nil {
			t.Fatal(err)
		}
		g.set.SetScripts(append([]model.Script{editedA}, mutateB(b)...)) // A's failed edit + the unrelated change
		tx.Abort()
		if !sameSet(g.os.combos(), "ctrl+f8") {
			t.Fatalf("%s: want A on F8, B released, F9 never registered; got %v", name, g.os.combos())
		}
		g.os.press("ctrl+f8")
		if len(g.run.starts) != 1 || g.run.starts[0] != "a" {
			t.Fatalf("%s: %v", name, g.run.starts)
		}
	}
}

func TestOwnReleaseFailureOnAbortIsReportedAndRetriedBeforeTheNextChange(t *testing.T) {
	g := newRouterRig(true)
	g.set.SetScripts([]model.Script{tScript("a", true, hkc("f8", "ctrl"))})
	next := []model.Script{tScript("a", true, hkc("f9", "ctrl"))}
	tx, err := g.set.Reserve(next)
	if err != nil {
		t.Fatal(err)
	}
	g.os.failUnreg["ctrl+f9"] = true
	tx.Abort()
	got := g.sink.wait(t, 1)
	if got[0].Display != "ctrl + f9" || len(g.r.orphans) != 1 {
		t.Fatalf("failures %+v orphans %d", got, len(g.r.orphans))
	}
	delete(g.os.failUnreg, "ctrl+f9")
	tx, err = g.set.Reserve(next) // would be refused as "already registered" without the retry
	if err != nil {
		t.Fatalf("an orphan must not cause a false refusal: %v", err)
	}
	tx.Commit()
	g.sink.wait(t, 0)
	if len(g.r.orphans) != 0 || !sameSet(g.os.combos(), "ctrl+f9") {
		t.Fatalf("orphans %d combos %v", len(g.r.orphans), g.os.combos())
	}
}

func TestOwnReleaseFailureInPartialReserveRollbackIsReportedAndRetried(t *testing.T) {
	g := newRouterRig(true)
	g.set.SetScripts([]model.Script{tScript("a", true, hkc("f8", "ctrl"))})
	g.os.otherApp["win+f10"] = true
	g.os.failUnreg["ctrl+f9"] = true
	bad := []model.Script{tScript("a", true, hkc("f8", "ctrl")), tScript("b", true, hkc("f9", "ctrl")), tScript("c", true, hkc("f10", "win"))}
	reserveErr(t, g.set, bad) // ctrl+f9 registered, then win+f10 refused; rolling ctrl+f9 back fails
	if got := g.sink.wait(t, 1); got[0].Display != "ctrl + f9" || len(g.r.orphans) != 1 {
		t.Fatalf("failures %+v orphans %d", got, len(g.r.orphans))
	}
	delete(g.os.failUnreg, "ctrl+f9")
	good := []model.Script{tScript("a", true, hkc("f8", "ctrl")), tScript("b", true, hkc("f9", "ctrl"))}
	tx, err := g.set.Reserve(good)
	if err != nil {
		t.Fatalf("false refusal from an orphan: %v", err)
	}
	tx.Commit()
	g.sink.wait(t, 0)
}
