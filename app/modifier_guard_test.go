package app

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yanmad27/supcua-v2/executor"
	"github.com/yanmad27/supcua-v2/model"
)

type modKeys struct{ down atomic.Uint32 }

func (k *modKeys) held(m executor.ModMask) executor.ModMask {
	return executor.ModMask(k.down.Load()) & m
}

func comboScript(s model.Script, mods ...string) model.Script {
	s.HotkeyMode = model.HotkeyModeToggle
	s.ToggleHotkey = &model.Hotkey{Modifiers: mods, Key: "f9"}
	return s
}

func guardedCtl(t *testing.T, keys *modKeys, cap time.Duration) (*Controller, *fakeSim) {
	c, sim := newCtl(t)
	c.modifierWait = executor.ModifierWait{Held: keys.held, Poll: time.Millisecond, Cap: cap}
	return c, sim
}

func settle() { time.Sleep(60 * time.Millisecond) }

func TestGuard_WaitsForReleaseThenRuns(t *testing.T) {
	var keys modKeys
	keys.down.Store(uint32(executor.ModCtrl | executor.ModShift))
	c, sim := guardedCtl(t, &keys, 5*time.Second)
	s := comboScript(quick("a"), "ctrl", "shift")
	c.StartScriptFromHotkey(s, c.HotkeyEpoch())
	settle()
	if sim.count("run:a") != 0 || c.GetRunningScriptID() != "a" {
		t.Fatalf("must hold the slot but inject nothing: run=%d id=%q", sim.count("run:a"), c.GetRunningScriptID())
	}
	keys.down.Store(0)
	eventually(t, "ran after release", func() bool { return sim.count("run:a") == 1 })
}

func TestGuard_LegacyAndBareModifierDoNotWait(t *testing.T) {
	var keys modKeys
	keys.down.Store(uint32(executor.ModCtrl))
	c, sim := guardedCtl(t, &keys, 5*time.Second)
	legacy := quick("legacy")
	legacy.HotkeyMode, legacy.ToggleHotkey = model.HotkeyModeToggle, &model.Hotkey{Key: "f9"}
	c.StartScriptFromHotkey(legacy, c.HotkeyEpoch())
	eventually(t, "legacy ran with ctrl down", func() bool { return sim.count("run:legacy") == 1 })
	eventually(t, "idle", idle(c))
	bare := quick("bare")
	bare.HotkeyMode, bare.ToggleHotkey = model.HotkeyModeToggle, &model.Hotkey{Modifiers: []string{}, Key: "rctrl"}
	c.StartScriptFromHotkey(bare, c.HotkeyEpoch())
	eventually(t, "bare-modifier ran with its own modifier down", func() bool { return sim.count("run:bare") == 1 })
}

func TestGuard_NonHotkeyStartNeverWaits(t *testing.T) {
	var keys modKeys
	keys.down.Store(uint32(executor.ModCtrl))
	c, sim := guardedCtl(t, &keys, 5*time.Second)
	c.StartScript(comboScript(quick("ui"), "ctrl"))
	eventually(t, "ui start ran", func() bool { return sim.count("run:ui") == 1 })
}

func TestGuard_CapAbortsVisiblyAndInjectsNothing(t *testing.T) {
	var keys modKeys
	keys.down.Store(uint32(executor.ModCtrl))
	c, sim := guardedCtl(t, &keys, 40*time.Millisecond)
	s := comboScript(quick("a"), "ctrl")
	c.StartScriptFromHotkey(s, c.HotkeyEpoch())
	eventually(t, "aborted and idle", idle(c))
	if sim.count("run:a") != 0 {
		t.Fatal("injected after cap")
	}
	if e := c.Snapshot(); e.LastErrorCode != executor.ErrCodeModifiersHeld || e.LastErrorScript != "a" {
		t.Fatalf("cap abort must be visible: %+v", e)
	}
}

func TestGuard_CancelledBy(t *testing.T) {
	events := map[string]func(c *Controller, s model.Script, set func([]model.Script)){
		"stop": func(c *Controller, _ model.Script, _ func([]model.Script)) { c.StopRunningScript() },
		"stop hotkey": func(c *Controller, _ model.Script, _ func([]model.Script)) {
			c.StopRunningScriptFromHotkey(c.HotkeyEpoch())
		},
		"global disable": func(c *Controller, _ model.Script, _ func([]model.Script)) { c.SetGlobalActive(false) },
		"edit dialog":    func(c *Controller, _ model.Script, _ func([]model.Script)) { c.SetEditDialogOpen(true) },
		"recording":      func(c *Controller, _ model.Script, _ func([]model.Script)) { c.SetHotkeyRecording(true) },
		"script deleted": func(_ *Controller, _ model.Script, set func([]model.Script)) { set(nil) },
		"script disabled": func(_ *Controller, s model.Script, set func([]model.Script)) {
			s.Enabled = false
			set([]model.Script{s})
		},
	}
	for name, fire := range events {
		t.Run(name, func(t *testing.T) {
			var keys modKeys
			keys.down.Store(uint32(executor.ModCtrl))
			c, sim := guardedCtl(t, &keys, 10*time.Second)
			s := comboScript(quick("a"), "ctrl")
			var mu sync.Mutex
			cur := []model.Script{s}
			set := func(l []model.Script) { mu.Lock(); cur = l; mu.Unlock() }
			c.SetScriptSource(func() []model.Script { mu.Lock(); defer mu.Unlock(); return append([]model.Script(nil), cur...) })
			c.StartScriptFromHotkey(s, c.HotkeyEpoch())
			settle()
			start := time.Now()
			fire(c, s, set)
			eventually(t, "wait ended", idle(c))
			if time.Since(start) > 2*time.Second {
				t.Fatalf("cancel took %v", time.Since(start))
			}
			keys.down.Store(0) // releasing afterwards must not start a delayed run
			settle()
			if sim.count("run:a") != 0 || c.GetRunningScriptID() != "" {
				t.Fatalf("delayed start after %s: run=%d", name, sim.count("run:a"))
			}
			if e := c.Snapshot(); e.LastErrorCode != "" {
				t.Fatalf("cancellation must be silent: %+v", e)
			}
		})
	}
}

func TestGuard_QueuedHotkeyRunKeepsItsGuard(t *testing.T) {
	var keys modKeys
	keys.down.Store(uint32(executor.ModAlt))
	c, sim := guardedCtl(t, &keys, 5*time.Second)
	first := model.Script{ID: "first", Name: "first", Enabled: true, RunMode: model.RunModeOnce, Actions: []model.Action{
		marker("first"), {Type: model.ActionDelay, DelayMs: 80}}}
	c.StartScript(first)
	eventually(t, "first running", func() bool { return sim.count("run:first") == 1 })
	c.StartScriptFromHotkey(comboScript(quick("q"), "alt"), c.HotkeyEpoch())
	if c.GetQueueLength() != 1 {
		t.Fatalf("queue=%d", c.GetQueueLength())
	}
	eventually(t, "queued launched", func() bool { return c.GetRunningScriptID() == "q" })
	settle()
	if sim.count("run:q") != 0 {
		t.Fatal("queued hotkey run skipped its modifier wait")
	}
	keys.down.Store(0)
	eventually(t, "ran after release", func() bool { return sim.count("run:q") == 1 })
}

func TestGuard_StopClearsQueuedGuards(t *testing.T) {
	var keys modKeys
	c, sim := guardedCtl(t, &keys, 5*time.Second)
	c.StartScript(blocking("first"))
	eventually(t, "first running", func() bool { return sim.count("run:first") == 1 })
	c.StartScriptFromHotkey(comboScript(quick("q"), "alt"), c.HotkeyEpoch())
	c.StopRunningScript()
	eventually(t, "idle", idle(c))
	c.stateMutex.RLock()
	n := len(c.queuedGuards)
	c.stateMutex.RUnlock()
	if n != 0 || sim.count("run:q") != 0 {
		t.Fatalf("stale guard=%d ran=%d", n, sim.count("run:q"))
	}
}
