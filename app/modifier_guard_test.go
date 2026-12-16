package app

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/yanmad27/supcua-v2/executor"
	"github.com/yanmad27/supcua-v2/model"
)

type fakeGuard struct {
	mu    sync.Mutex
	masks []executor.ModMask
	err   error
	sim   *fakeSim
}

func (g *fakeGuard) Engage(m executor.ModMask) error {
	g.mu.Lock()
	g.masks = append(g.masks, m)
	g.mu.Unlock()
	g.sim.rec("guard")
	return g.err
}

func (g *fakeGuard) calls() []executor.ModMask {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]executor.ModMask(nil), g.masks...)
}

func comboScript(s model.Script, mods ...string) model.Script {
	s.HotkeyMode = model.HotkeyModeToggle
	s.ToggleHotkey = &model.Hotkey{Modifiers: mods, Key: "f9"}
	return s
}

func guardedCtl(t *testing.T) (*Controller, *fakeSim, *fakeGuard) {
	c, sim := newCtl(t)
	g := &fakeGuard{sim: sim}
	c.SetModifierGuard(g)
	return c, sim, g
}

func TestGuard_HotkeyRunStartsAtOnceAfterEngagingTheGuard(t *testing.T) {
	c, sim, g := guardedCtl(t)
	c.StartScriptFromHotkey(comboScript(quick("a"), "ctrl", "shift"), c.HotkeyEpoch())
	eventually(t, "ran", func() bool { return sim.count("run:a") == 1 })
	if got := g.calls(); len(got) != 1 || got[0] != executor.ModCtrl|executor.ModShift {
		t.Fatalf("guard calls = %v", got)
	}
	ev := sim.order()
	if ev[0] != "guard" {
		t.Fatalf("guard must engage before the first script event: %v", ev)
	}
}

func TestGuard_NoGuardForLegacyBareModifierOrNonHotkeyStart(t *testing.T) {
	c, sim, g := guardedCtl(t)
	legacy := quick("legacy")
	legacy.HotkeyMode, legacy.ToggleHotkey = model.HotkeyModeToggle, &model.Hotkey{Key: "f9"}
	c.StartScriptFromHotkey(legacy, c.HotkeyEpoch())
	eventually(t, "legacy ran", func() bool { return sim.count("run:legacy") == 1 })
	eventually(t, "idle", idle(c))
	bare := quick("bare")
	bare.HotkeyMode, bare.ToggleHotkey = model.HotkeyModeToggle, &model.Hotkey{Modifiers: []string{}, Key: "rctrl"}
	c.StartScriptFromHotkey(bare, c.HotkeyEpoch())
	eventually(t, "bare ran", func() bool { return sim.count("run:bare") == 1 })
	eventually(t, "idle", idle(c))
	c.StartScript(comboScript(quick("ui"), "ctrl"))
	eventually(t, "ui ran", func() bool { return sim.count("run:ui") == 1 })
	if got := g.calls(); len(got) != 0 {
		t.Fatalf("guard engaged for %v", got)
	}
}

func TestGuard_FailureAbortsVisiblyAndInjectsNothing(t *testing.T) {
	for _, code := range []string{executor.ErrCodeGuardUnavailable, executor.ErrCodeGuardRelease} {
		c, sim, g := guardedCtl(t)
		g.err = &executor.RunError{Code: code, Detail: "boom", Message: "boom"}
		c.StartScriptFromHotkey(comboScript(quick("a"), "ctrl"), c.HotkeyEpoch())
		eventually(t, "aborted and idle", idle(c))
		if sim.count("run:a") != 0 {
			t.Fatalf("%s: injected after guard failure", code)
		}
		if e := c.Snapshot(); e.LastErrorCode != code || e.LastErrorScript != "a" {
			t.Fatalf("%s: failure must be visible: %+v", code, e)
		}
	}
}

func TestGuard_RealGuardInstallFailureSurfacesAsRunError(t *testing.T) {
	c, sim := newCtl(t)
	c.SetModifierGuard(executor.NewModifierGuardWith(executor.GuardPlatform{Install: func() error { return errors.New("hook denied") }}))
	c.StartScriptFromHotkey(comboScript(quick("a"), "ctrl"), c.HotkeyEpoch())
	eventually(t, "idle", idle(c))
	if e := c.Snapshot(); e.LastErrorCode != executor.ErrCodeGuardUnavailable || sim.count("run:a") != 0 {
		t.Fatalf("code=%q injected=%d", e.LastErrorCode, sim.count("run:a"))
	}
}

func TestGuard_RunChecksPreservedBeforeEngaging(t *testing.T) {
	s := comboScript(quick("a"), "ctrl")
	cases := map[string]func(c *Controller, ctx context.CancelFunc) []model.Script{
		"ctx cancelled": func(c *Controller, cancel context.CancelFunc) []model.Script { cancel(); return []model.Script{s} },
		"recording": func(c *Controller, _ context.CancelFunc) []model.Script {
			c.SetHotkeyRecording(true)
			return []model.Script{s}
		},
		"stale epoch": func(c *Controller, _ context.CancelFunc) []model.Script {
			c.SetHotkeyRecording(true)
			c.SetHotkeyRecording(false)
			return []model.Script{s}
		},
		"script deleted": func(*Controller, context.CancelFunc) []model.Script { return nil },
		"script disabled": func(*Controller, context.CancelFunc) []model.Script {
			d := s
			d.Enabled = false
			return []model.Script{d}
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			c, _, g := guardedCtl(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			epoch := c.HotkeyEpoch()
			list := setup(c, cancel)
			err := c.engageTriggerGuard(ctx, s, launchGuard{mask: executor.ModCtrl, epoch: epoch}, func() []model.Script { return list }, g)
			if err == nil || len(g.calls()) != 0 {
				t.Fatalf("err=%v guard calls=%v: must cancel before engaging", err, g.calls())
			}
		})
	}
	t.Run("all clear engages once", func(t *testing.T) {
		c, _, g := guardedCtl(t)
		err := c.engageTriggerGuard(context.Background(), s, launchGuard{mask: executor.ModCtrl, epoch: c.HotkeyEpoch()}, func() []model.Script { return []model.Script{s} }, g)
		if err != nil || len(g.calls()) != 1 {
			t.Fatalf("err=%v calls=%v", err, g.calls())
		}
	})
}

func TestGuard_StopWhileQueuedOrDisabledEndsSilently(t *testing.T) {
	c, sim, _ := guardedCtl(t)
	s := comboScript(quick("a"), "ctrl")
	c.SetScriptSource(func() []model.Script { d := s; d.Enabled = false; return []model.Script{d} })
	c.StartScriptFromHotkey(s, c.HotkeyEpoch())
	eventually(t, "idle", idle(c))
	if sim.count("run:a") != 0 || c.Snapshot().LastErrorCode != "" {
		t.Fatalf("disabled script must end silently without injecting: run=%d err=%q", sim.count("run:a"), c.Snapshot().LastErrorCode)
	}
}

func TestGuard_QueuedHotkeyRunKeepsItsMask(t *testing.T) {
	c, sim, g := guardedCtl(t)
	first := model.Script{ID: "first", Name: "first", Enabled: true, RunMode: model.RunModeOnce, Actions: []model.Action{
		marker("first"), {Type: model.ActionDelay, DelayMs: 80}}}
	c.StartScript(first)
	eventually(t, "first running", func() bool { return sim.count("run:first") == 1 })
	c.StartScriptFromHotkey(comboScript(quick("q"), "alt"), c.HotkeyEpoch())
	if c.GetQueueLength() != 1 {
		t.Fatalf("queue=%d", c.GetQueueLength())
	}
	eventually(t, "queued ran", func() bool { return sim.count("run:q") == 1 })
	if got := g.calls(); len(got) != 1 || got[0] != executor.ModAlt {
		t.Fatalf("queued run lost its guard: %v", got)
	}
}

func TestGuard_StopClearsQueuedGuards(t *testing.T) {
	c, sim, _ := guardedCtl(t)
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
