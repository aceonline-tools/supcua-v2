package app

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/yanmad27/supcua-v2/executor"
	"github.com/yanmad27/supcua-v2/model"
)

// ctrlDriver is a ModifierDriver with the user holding Ctrl (left) while down is set.
type ctrlDriver struct {
	down    atomic.Bool
	sim     *fakeSim
	batches atomic.Int32
}

func (d *ctrlDriver) Held(mask executor.ModMask) (down []uint16) {
	if d.down.Load() && mask&executor.ModCtrl != 0 {
		down = []uint16{0xA2}
	}
	return
}

func (d *ctrlDriver) Physical(uint16) (held, known bool) { return false, false }
func (d *ctrlDriver) DownKeys() []uint16                 { return nil }
func (d *ctrlDriver) ArmRelease([]uint16)                {}
func (d *ctrlDriver) ClearRelease()                      {}

func (d *ctrlDriver) Send(ev []executor.RawEvent) error {
	d.batches.Add(1)
	for _, e := range ev {
		if e.Key != "" && !e.Up {
			d.sim.rec("run:" + e.Key)
		}
	}
	return nil
}

func comboCtl(t *testing.T) (*Controller, *fakeSim, *ctrlDriver) {
	c, sim := newCtl(t)
	d := &ctrlDriver{sim: sim}
	d.down.Store(true)
	c.scriptExecutor.SetModifierDriver(d)
	return c, sim, d
}

func combo(s model.Script, key string) model.Script {
	s.HotkeyMode = model.HotkeyModeToggle
	s.ToggleHotkey = &model.Hotkey{Modifiers: []string{"ctrl"}, Key: key}
	return s
}

func TestCombo_StartsAndInjectsWhileModifierHeld(t *testing.T) {
	c, sim, d := comboCtl(t)
	c.StartScriptFromHotkey(combo(quick("a"), "r"), c.HotkeyEpoch())
	eventually(t, "injected with Ctrl still held", func() bool { return sim.count("run:a") == 1 })
	if d.batches.Load() != 1 {
		t.Fatalf("batches=%d, want the input neutralised in one batch", d.batches.Load())
	}
	if !d.down.Load() {
		t.Fatal("test setup: Ctrl must still be held")
	}
	eventually(t, "idle", idle(c))
	if e := c.Snapshot(); e.LastErrorCode != "" {
		t.Fatalf("unexpected error %+v", e)
	}
}

func TestCombo_SeveralKeysInOneHoldEachFireOnce(t *testing.T) {
	c, sim, _ := comboCtl(t)
	for _, id := range []string{"r", "t", "y"} {
		c.StartScriptFromHotkey(combo(quick(id), id), c.HotkeyEpoch())
		eventually(t, "ran "+id, func() bool { return sim.count("run:"+id) == 1 })
		eventually(t, "idle after "+id, idle(c))
	}
	// R again under the same hold fires again (a new key-down).
	c.StartScriptFromHotkey(combo(quick("r"), "r"), c.HotkeyEpoch())
	eventually(t, "r fired again", func() bool { return sim.count("run:r") == 2 })
	for _, id := range []string{"t", "y"} {
		if sim.count("run:"+id) != 1 {
			t.Fatalf("%s ran %d times", id, sim.count("run:"+id))
		}
	}
}

func TestCombo_QueuedCombosEachRunOnceInOrder(t *testing.T) {
	c, sim, _ := comboCtl(t)
	first := combo(model.Script{ID: "first", Name: "first", Enabled: true, RunMode: model.RunModeOnce, Actions: []model.Action{
		marker("first"), {Type: model.ActionDelay, DelayMs: 60}}}, "r")
	c.StartScriptFromHotkey(first, c.HotkeyEpoch())
	eventually(t, "first running", func() bool { return sim.count("run:first") == 1 })
	c.StartScriptFromHotkey(combo(quick("t"), "t"), c.HotkeyEpoch())
	c.StartScriptFromHotkey(combo(quick("y"), "y"), c.HotkeyEpoch())
	if c.GetQueueLength() != 2 {
		t.Fatalf("queue=%d", c.GetQueueLength())
	}
	eventually(t, "queue drained", func() bool { return sim.count("run:y") == 1 && c.GetRunningScriptID() == "" })
	var got []string
	for _, e := range sim.order() {
		if e != "unlockall" {
			got = append(got, e)
		}
	}
	if len(got) != 3 || got[0] != "run:first" || got[1] != "run:t" || got[2] != "run:y" {
		t.Fatalf("order=%v", got)
	}
}

func TestCombo_StillHonoursStopAndGates(t *testing.T) {
	c, sim, _ := comboCtl(t)
	c.SetGlobalActive(false)
	c.StartScriptFromHotkey(combo(quick("a"), "r"), c.HotkeyEpoch())
	settle()
	if sim.count("run:a") != 0 {
		t.Fatal("ran with global off")
	}
	c.SetGlobalActive(true)
	// A queued combo whose epoch went stale (recording started) is dropped at launch.
	c.StartScript(blocking("first"))
	eventually(t, "first running", func() bool { return sim.count("run:first") == 1 })
	c.StartScriptFromHotkey(combo(quick("q"), "t"), c.HotkeyEpoch())
	c.SetHotkeyRecording(true)
	c.SetHotkeyRecording(false)
	c.StopRunningScript()
	eventually(t, "idle", idle(c))
	time.Sleep(20 * time.Millisecond)
	if sim.count("run:q") != 0 {
		t.Fatal("stale queued combo ran")
	}
}

func TestCombo_EmptyMaskInjectsPlain(t *testing.T) {
	c, sim, d := comboCtl(t)
	c.StartScript(quick("ui"))
	single := quick("single")
	single.HotkeyMode, single.ToggleHotkey = model.HotkeyModeToggle, &model.Hotkey{Key: "f9"}
	eventually(t, "ui ran", func() bool { return sim.count("run:ui") == 1 })
	eventually(t, "idle", idle(c))
	c.StartScriptFromHotkey(single, c.HotkeyEpoch())
	eventually(t, "single ran", func() bool { return sim.count("run:single") == 1 })
	if d.batches.Load() != 0 {
		t.Fatal("empty mask must not batch")
	}
}
