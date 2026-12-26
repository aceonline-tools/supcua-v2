package app

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

// pauseCtl runs "a" once and leaves the controller inside its post-run pause (the fake hold blocks
// until fh.gate closes), so a toggle press can be tried exactly there.
func pauseCtl(t *testing.T) (*Controller, *fakeSim, *fakeHold) {
	c, sim := newCtl(t)
	fh := installFakeHold(t, sim)
	fh.gate = make(chan struct{})
	var ms atomic.Int64
	ms.Store(1000)
	setDelay(c, &ms)
	c.ToggleScriptFromHotkey(quick("a"), c.HotkeyEpoch())
	eventually(t, "a ran and its pause began", func() bool { return len(fh.calls()) == 1 })
	return c, sim, fh
}

func TestTogglePause_PressInPauseQueuesAndKeepsTheQueue(t *testing.T) {
	c, sim, fh := pauseCtl(t)
	c.StartScriptFromHotkey(quick("b"), c.HotkeyEpoch())
	c.ToggleScriptFromHotkey(quick("a"), c.HotkeyEpoch()) // used to stop: clear b and cut the pause short
	if c.GetQueueLength() != 2 || c.GetRunningScriptID() != "a" {
		t.Fatalf("queue=%d running=%q, want b then a queued behind the pause", c.GetQueueLength(), c.GetRunningScriptID())
	}
	if n := len(fh.calls()); n != 1 || sim.count("run:b") != 0 {
		t.Fatalf("the pause must run its full time: holds=%d, b ran=%d", n, sim.count("run:b"))
	}
	close(fh.gate)
	eventually(t, "drained", func() bool { return sim.count("run:a") == 2 && c.GetRunningScriptID() == "" })
	want := "[run:a unlockall hold:1s run:b unlockall hold:1s run:a unlockall hold:1s]"
	if got := fmt.Sprint(sim.order()); got != want {
		t.Fatalf("order = %s, want %s: queued in press order, a configured pause before each", got, want)
	}
}

func TestTogglePause_DuplicateInPauseIsDeduplicated(t *testing.T) {
	c, _, fh := pauseCtl(t)
	c.ToggleScriptFromHotkey(quick("a"), c.HotkeyEpoch())
	c.ToggleScriptFromHotkey(quick("a"), c.HotkeyEpoch())
	if c.GetQueueLength() != 1 {
		t.Fatalf("queue=%d, want the existing duplicate rule (one entry)", c.GetQueueLength())
	}
	close(fh.gate)
}

func TestTogglePause_PressWhileRunningStopsAndClearsTheQueue(t *testing.T) {
	c, sim := newCtl(t)
	fh := installFakeHold(t, sim)
	_ = fh
	c.ToggleScriptFromHotkey(blocking("a"), c.HotkeyEpoch())
	eventually(t, "a running", func() bool { return sim.count("run:a") == 1 })
	c.StartScriptFromHotkey(quick("b"), c.HotkeyEpoch())
	if c.GetQueueLength() != 1 {
		t.Fatalf("queue=%d", c.GetQueueLength())
	}
	c.ToggleScriptFromHotkey(blocking("a"), c.HotkeyEpoch())
	eventually(t, "stopped and idle", func() bool { return c.GetRunningScriptID() == "" })
	if c.GetQueueLength() != 0 || sim.count("run:b") != 0 {
		t.Fatalf("a toggle press on the RUNNING script must stop it and clear the queue: queue=%d b=%d", c.GetQueueLength(), sim.count("run:b"))
	}
}

func TestTogglePause_StaleEpochDoesNothing(t *testing.T) {
	c, sim := newCtl(t)
	installFakeHold(t, sim)
	c.ToggleScriptFromHotkey(blocking("a"), c.HotkeyEpoch())
	eventually(t, "a running", func() bool { return sim.count("run:a") == 1 })
	stale := c.HotkeyEpoch()
	c.SetHotkeyRecording(true)
	c.SetHotkeyRecording(false)
	c.ToggleScriptFromHotkey(blocking("a"), stale)
	if c.GetRunningScriptID() != "a" {
		t.Fatal("a stale hotkey epoch must not stop the run")
	}
}

// The pause is published before the delay lookup: a press while that lookup blocks queues too.
func TestTogglePause_PressWhileTheDelayLookupBlocks(t *testing.T) {
	c, sim := newCtl(t)
	installFakeHold(t, sim)
	gate, entered := make(chan struct{}), make(chan struct{}, 1)
	c.SetInterScriptDelay(func() time.Duration {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-gate
		return time.Second
	})
	c.ToggleScriptFromHotkey(quick("a"), c.HotkeyEpoch())
	<-entered // the run ended; dequeueNext is inside the delay lookup
	c.ToggleScriptFromHotkey(quick("a"), c.HotkeyEpoch())
	if c.GetQueueLength() != 1 || c.GetRunningScriptID() != "a" {
		t.Fatalf("queue=%d running=%q: the press must queue, not stop", c.GetQueueLength(), c.GetRunningScriptID())
	}
	close(gate)
	eventually(t, "queued press ran after the pause", func() bool { return sim.count("run:a") == 2 && c.GetRunningScriptID() == "" })
}
