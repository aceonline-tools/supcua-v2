package app

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeHold replaces waitHold: it records each requested hold in the sim event log, returns at once
// (or blocks on gate when set) and lets a test hook run per call.
type fakeHold struct {
	sim    *fakeSim
	mu     sync.Mutex
	holds  []time.Duration
	gate   chan struct{}
	onCall func(n int)
}

func installFakeHold(t *testing.T, sim *fakeSim) *fakeHold {
	t.Helper()
	f := &fakeHold{sim: sim}
	old := waitHold
	waitHold = func(d time.Duration, wake <-chan struct{}) bool {
		f.mu.Lock()
		f.holds = append(f.holds, d)
		n := len(f.holds)
		f.mu.Unlock()
		f.sim.rec("hold:" + d.String())
		if f.onCall != nil {
			f.onCall(n)
		}
		if f.gate != nil {
			select {
			case <-f.gate:
			case <-wake:
				return true
			}
		}
		return false
	}
	t.Cleanup(func() { waitHold = old })
	return f
}

func (f *fakeHold) calls() []time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]time.Duration(nil), f.holds...)
}

func setDelay(c *Controller, ms *atomic.Int64) {
	c.SetInterScriptDelay(func() time.Duration { return time.Duration(ms.Load()) * time.Millisecond })
}

func finishRunning(c *Controller) {
	c.stateMutex.Lock()
	cancel := c.cancelRunningScript
	c.stateMutex.Unlock()
	cancel()
}

func queueABC(t *testing.T, c *Controller, sim *fakeSim) {
	t.Helper()
	c.StartScript(blocking("a"))
	c.StartScript(quick("b"))
	c.StartScript(quick("c"))
	eventually(t, "a started", func() bool { return sim.count("run:a") == 1 })
}

func TestInterScriptDelay_SequentialWithGapBetweenAndNoneBeforeFirst(t *testing.T) {
	c, sim := newCtl(t)
	fh := installFakeHold(t, sim)
	var ms atomic.Int64
	ms.Store(250)
	setDelay(c, &ms)

	queueABC(t, c, sim)
	finishRunning(c)
	eventually(t, "drained", func() bool { return sim.count("run:c") == 1 && c.GetRunningScriptID() == "" })

	want := "[run:a unlockall hold:250ms run:b unlockall hold:250ms run:c unlockall hold:250ms]"
	if got := fmt.Sprint(sim.order()); got != want {
		t.Fatalf("order = %s, want %s", got, want)
	}
	if len(fh.calls()) != 3 {
		t.Fatalf("holds = %v", fh.calls())
	}
}

func TestInterScriptDelay_FirstScriptStartsWithoutHold(t *testing.T) {
	c, sim := newCtl(t)
	fh := installFakeHold(t, sim)
	fh.gate = make(chan struct{})
	var ms atomic.Int64
	ms.Store(60000)
	setDelay(c, &ms)

	c.StartScript(quick("a"))
	eventually(t, "a ran with no hold before it", func() bool { return sim.count("run:a") == 1 })
	if got := sim.order(); got[0] != "run:a" {
		t.Fatalf("something preceded the first script: %v", got)
	}
	close(fh.gate)
	eventually(t, "idle", idle(c))
}

func TestInterScriptDelay_ZeroMeansNoWait(t *testing.T) {
	c, sim := newCtl(t)
	fh := installFakeHold(t, sim)
	var ms atomic.Int64
	setDelay(c, &ms)

	queueABC(t, c, sim)
	finishRunning(c)
	eventually(t, "drained", func() bool { return sim.count("run:c") == 1 && c.GetRunningScriptID() == "" })
	if n := len(fh.calls()); n != 0 {
		t.Fatalf("delay 0 still waited: %v", fh.calls())
	}
}

func TestInterScriptDelay_MidQueueChangeAppliesToNextGap(t *testing.T) {
	c, sim := newCtl(t)
	fh := installFakeHold(t, sim)
	var ms atomic.Int64
	ms.Store(100)
	setDelay(c, &ms)
	fh.onCall = func(n int) {
		if n == 1 {
			ms.Store(7)
		}
	}

	queueABC(t, c, sim)
	finishRunning(c)
	eventually(t, "drained", func() bool { return sim.count("run:c") == 1 && c.GetRunningScriptID() == "" })
	want := []time.Duration{100 * time.Millisecond, 7 * time.Millisecond, 7 * time.Millisecond}
	if got := fh.calls(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("holds = %v, want %v", got, want)
	}
}

func TestInterScriptDelay_TriggerDuringHoldWithEmptyQueueRunsAfterIt(t *testing.T) {
	c, sim := newCtl(t)
	fh := installFakeHold(t, sim)
	fh.gate = make(chan struct{})
	var ms atomic.Int64
	ms.Store(500)
	setDelay(c, &ms)

	c.StartScript(quick("a"))
	eventually(t, "holding after a", func() bool { return len(fh.calls()) == 1 })
	c.StartScript(quick("b"))
	if c.GetQueueLength() != 1 || sim.count("run:b") != 0 {
		t.Fatalf("b must wait out the hold: queue=%d", c.GetQueueLength())
	}
	close(fh.gate)
	eventually(t, "b ran after the hold", func() bool { return sim.count("run:b") == 1 })
}

func TestInterScriptDelay_UserStopSkipsConfiguredDelay(t *testing.T) {
	c, sim := newCtl(t)
	var ms atomic.Int64
	ms.Store(3600000)
	setDelay(c, &ms)

	c.StartScript(infinite("a", false))
	eventually(t, "a iterating", func() bool { return sim.count("run:a") >= 2 })
	c.StopRunningScript()
	eventually(t, "slot freed without waiting the configured hour", idle(c))
}

func TestInterScriptDelay_StopDuringHoldWakesTheHold(t *testing.T) {
	c, sim := newCtl(t)
	fh := installFakeHold(t, sim)
	fh.gate = make(chan struct{}) // never released: only the stop's wake can end the hold
	var ms atomic.Int64
	ms.Store(3600000)
	setDelay(c, &ms)

	c.StartScript(quick("a"))
	eventually(t, "hold entered", func() bool { return len(fh.calls()) == 1 })
	if c.GetRunningScriptID() != "a" {
		t.Fatal("slot not held during the delay")
	}
	c.StartScript(quick("b"))
	c.StopRunningScript()
	eventually(t, "slot freed by the stop waking the hold", idle(c))
	if sim.count("run:b") != 0 || c.GetQueueLength() != 0 {
		t.Fatalf("queued b must be dropped by the stop: queue=%d", c.GetQueueLength())
	}
}

// B queued, recording spans the end of A's hold, recording ends, C triggered: B must run before C.
func TestQueue_RecordingSpanningHoldKeepsFIFOAndResumesOnEnd(t *testing.T) {
	c, sim := newCtl(t)
	fh := installFakeHold(t, sim)
	fh.gate = make(chan struct{})
	var ms atomic.Int64
	ms.Store(500)
	setDelay(c, &ms)

	c.StartScript(quick("a"))
	eventually(t, "holding after a", func() bool { return len(fh.calls()) == 1 })
	c.StartScript(quick("b"))
	c.SetHotkeyRecording(true)
	close(fh.gate)
	eventually(t, "slot freed by hold end", idle(c))
	if sim.count("run:b") != 0 || c.GetQueueLength() != 1 {
		t.Fatalf("b must stay queued during recording: queue=%d", c.GetQueueLength())
	}
	c.SetHotkeyRecording(false)
	eventually(t, "b resumed when recording ended", func() bool { return sim.count("run:b") == 1 })

	c.StartScript(quick("c"))
	eventually(t, "c ran", func() bool { return sim.count("run:c") == 1 && c.GetRunningScriptID() == "" })
	var runs []string
	for _, e := range sim.order() {
		if e == "run:b" || e == "run:c" {
			runs = append(runs, e)
		}
	}
	if fmt.Sprint(runs) != "[run:b run:c]" {
		t.Fatalf("order = %v", runs)
	}
}

// Even without the resume hook firing first, a fresh trigger on an idle slot with a non-empty queue
// must queue behind it.
func TestQueue_FreshTriggerNeverJumpsQueuedScripts(t *testing.T) {
	c, sim := newCtl(t)
	c.SetHotkeyRecording(true)
	c.stateMutex.Lock()
	c.enqueueLocked(quick("b"))
	c.stateMutex.Unlock()
	c.SetHotkeyRecording(false)
	// the resume above already ran b; queue again while a gate is closed to hit the startScript path
	eventually(t, "b ran", func() bool { return sim.count("run:b") == 1 && c.GetRunningScriptID() == "" })
	c.stateMutex.Lock()
	c.hotkeyRecording = 0
	c.enqueueLocked(quick("x"))
	c.stateMutex.Unlock()
	c.StartScript(quick("y"))
	eventually(t, "both ran", func() bool { return sim.count("run:x") == 1 && sim.count("run:y") == 1 && c.GetRunningScriptID() == "" })
	var runs []string
	for _, e := range sim.order() {
		if e == "run:x" || e == "run:y" {
			runs = append(runs, e)
		}
	}
	if fmt.Sprint(runs) != "[run:x run:y]" {
		t.Fatalf("order = %v", runs)
	}
}

func TestInterScriptDelay_SameScriptWhileRunningIsQueuedOnce(t *testing.T) {
	c, _ := newCtl(t)
	c.StartScript(blocking("a"))
	c.StartScript(blocking("a"))
	c.StartScript(blocking("a"))
	if c.GetQueueLength() != 1 || c.GetRunningScriptID() != "a" {
		t.Fatalf("queue=%d running=%q", c.GetQueueLength(), c.GetRunningScriptID())
	}
	c.StopRunningScript()
	eventually(t, "idle", idle(c))
}

func TestInterScriptDelay_NilSourceFallsBackToDequeueDelay(t *testing.T) {
	c, _ := newCtl(t)
	if got := c.holdDuration(); got != dequeueDelay {
		t.Fatalf("holdDuration = %v, want %v", got, dequeueDelay)
	}
}

// Regression for the race CI caught: startScript logged runningScriptID without the lock while
// dequeueNext wrote it. Only synchronises through the sim, never the controller mutex, so the race
// detector sees the unlocked read if it comes back.
func TestStartScript_ReadsStateUnderLockWhileDequeueWrites(t *testing.T) {
	c, sim := newCtl(t)
	c.StartScript(quick("a"))
	eventually(t, "a ran", func() bool { return sim.count("unlockall") == 1 })
	time.Sleep(30 * time.Millisecond)
	c.StartScript(quick("b"))
	eventually(t, "b ran", func() bool { return sim.count("run:b") == 1 })
}
