package main

import (
	"sync"
	"testing"
	"time"

	"github.com/yanmad27/supcua-v2/bridge"
	"github.com/yanmad27/supcua-v2/model"
)

func combo(key string, mods ...string) model.Hotkey { return model.Hotkey{Modifiers: mods, Key: key} }

type failureSink struct {
	mu   sync.Mutex
	last []bridge.HotkeyFailure
	n    int
}

func (s *failureSink) put(l []bridge.HotkeyFailure) {
	s.mu.Lock()
	s.last, s.n = l, s.n+1
	s.mu.Unlock()
}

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

func TestScriptRegistrationRefusalIsReportedNotOnlyLogged(t *testing.T) {
	reg := newRegistrar()
	reg.failKey = "f9"
	sc := model.Script{ID: "a", Name: "A", Enabled: true, HotkeyMode: "toggle", ToggleHotkey: &model.Hotkey{Modifiers: []string{"win"}, Key: "f9"}}
	ids, fails := registerScriptHotkeysReport(&fakeRunner{}, reg, []model.Script{sc})
	if len(ids) != 0 || len(fails) != 1 {
		t.Fatalf("ids %v fails %+v", ids, fails)
	}
	f := fails[0]
	if f.Kind != "script" || f.ScriptID != "a" || f.Field != "toggle_hotkey" || f.Display != "win + f9" || f.Code != bridge.CodeHotkeyRegisterFail {
		t.Fatalf("failure %+v", f)
	}
}

func TestStartupAndReactivationFailuresReachTheNotifier(t *testing.T) {
	var sink failureSink
	fl := newHotkeyFailureLog(sink.put)
	reg := newRegistrar()
	reg.failKey = "f9"
	active := true
	scripts := []model.Script{{ID: "a", Name: "A", Enabled: true, HotkeyMode: "toggle", ToggleHotkey: &model.Hotkey{Modifiers: []string{"win"}, Key: "f9"}}}
	set := newScriptHotkeySet(func() bool { return active }, func(s []model.Script) []int {
		ids, f := registerScriptHotkeysReport(&fakeRunner{}, reg, s)
		fl.set("script", f)
		return ids
	}, func(int) error { return nil })
	set.cleared = func() { fl.set("script", nil) }
	set.SetScripts(scripts)
	sink.wait(t, 1)
	active = false
	set.Reconcile()
	sink.wait(t, 0) // deliberately inactive: the refusal no longer applies
	active = true
	set.Reconcile()
	sink.wait(t, 1)
}

func TestFixedStartupRefusalIsReportedAndClearedByAGoodRebind(t *testing.T) {
	var sink failureSink
	reg := &failingRegistry{fakeRegistry: newFakeRegistry(), failKey: "f9"}
	f := newFixedHotkeys(reg, true)
	f.fails = newHotkeyFailureLog(sink.put)
	f.add(bridge.HotkeyGlobal, combo("f9", "win"), func(int, uint64) {})
	f.start()
	got := sink.wait(t, 1)
	if got[0].Kind != "app" || got[0].Field != "global_hotkey" || got[0].Display != "win + f9" {
		t.Fatalf("got %+v", got)
	}
	if err := f.rebind(bridge.HotkeyGlobal, combo("f8", "ctrl", "shift")); err != nil {
		t.Fatal(err)
	}
	sink.wait(t, 0)
}

func TestFailedComboRebindKeepsPreviousBinding(t *testing.T) {
	reg := &failingRegistry{fakeRegistry: newFakeRegistry(), failKey: "f9"}
	f := newFixedHotkeys(reg, true)
	f.add(bridge.HotkeyOverlay, combo("o", "ctrl"), func(int, uint64) {})
	f.start()
	if err := f.rebind(bridge.HotkeyOverlay, combo("f9", "win")); err == nil {
		t.Fatal("rebind onto a refused combo must fail")
	}
	if keys := reg.keys(); len(keys) != 1 || keys[0] != "o" || len(reg.unregistered) != 0 {
		t.Fatalf("live %v unregistered %v", keys, reg.unregistered)
	}
	if f.cur[bridge.HotkeyOverlay].Key != "o" {
		t.Fatalf("desired hotkey changed: %+v", f.cur[bridge.HotkeyOverlay])
	}
}

func TestProbeHotkeyReleasesWhatItRegisters(t *testing.T) {
	reg := &failingRegistry{fakeRegistry: newFakeRegistry(), failKey: "f9"}
	if err := probeHotkey(reg)(combo("f8", "alt")); err != nil || len(reg.keys()) != 0 {
		t.Fatalf("free probe: %v live %v", err, reg.keys())
	}
	if err := probeHotkey(reg)(combo("f9", "win")); err == nil {
		t.Fatal("a refused combo must report an error")
	}
	if (&scriptHotkeySet{}).Probe(combo("f9")) != nil {
		t.Fatal("without a probe every hotkey is free")
	}
}
