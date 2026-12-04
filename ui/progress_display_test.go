package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const tick = 1000 * time.Millisecond / IndicatorFPS

type frame struct {
	f    float64
	show bool
}

func run(t *testing.T, d *progressDisplay, start time.Time, n int, in func(i int, now time.Time) progressInput) []frame {
	t.Helper()
	out := make([]frame, 0, n)
	for i := 0; i < n; i++ {
		now := start.Add(time.Duration(i) * tick)
		f, show := d.step(now, in(i, now))
		out = append(out, frame{f, show})
	}
	return out
}

func in(pass int64, f float64, ended bool) progressInput {
	return progressInput{Allowed: true, Slot: true, ID: "s", Pass: pass, Fraction: f, Ended: ended}
}

func TestFastJumpSweepsThroughIntermediateValues(t *testing.T) {
	var d progressDisplay
	t0 := time.Unix(100, 0)
	fr := run(t, &d, t0, 12, func(i int, _ time.Time) progressInput {
		switch {
		case i == 0:
			return in(1, 0.1, false)
		case i == 1:
			return in(1, 0.1, false)
		default:
			return in(1, 1, true)
		}
	})
	var mid int
	for i, x := range fr {
		if i > 0 && fr[i-1].show && x.show && x.f < fr[i-1].f {
			t.Fatalf("frame %d went backwards: %v", i, fr)
		}
		if x.f > 0.1+1e-9 && x.f < 1-1e-9 {
			mid++
		}
	}
	if mid < 3 {
		t.Fatalf("want >=3 intermediate frames, got %d: %v", mid, fr)
	}
	reach := -1
	for i, x := range fr {
		if x.f >= 1 {
			reach = i
			break
		}
	}
	if reach < 0 || time.Duration(reach-1)*tick > progressSweep+tick {
		t.Fatalf("reached 1.0 at frame %d, want within %v of the jump: %v", reach, progressSweep, fr)
	}
}

func TestDisplayedNeverExceedsReal(t *testing.T) {
	var d progressDisplay
	t0 := time.Unix(100, 0)
	real := func(i int) float64 { return min(float64(i)*0.07, 0.8) }
	fr := run(t, &d, t0, 30, func(i int, _ time.Time) progressInput { return in(1, real(i), false) })
	for i, x := range fr {
		if x.f > real(i)+1e-9 {
			t.Fatalf("frame %d shows %.3f > real %.3f", i, x.f, real(i))
		}
	}
}

func TestMonotonicWithinPassWhenRealDips(t *testing.T) {
	var d progressDisplay
	t0 := time.Unix(100, 0)
	seq := []float64{0.2, 0.5, 0.3, 0.1, 0.6, 0.55, 0.9}
	var prev float64
	for i, f := range seq {
		got, _ := d.step(t0.Add(time.Duration(i)*tick), in(1, f, false))
		if got+1e-9 < prev {
			t.Fatalf("step %d: %.3f < %.3f", i, got, prev)
		}
		prev = got
	}
}

func TestNewPassResetsWithoutSweepingDown(t *testing.T) {
	var d progressDisplay
	t0 := time.Unix(100, 0)
	for i := 0; i < 10; i++ {
		d.step(t0.Add(time.Duration(i)*tick), in(1, 0.9, false))
	}
	now := t0.Add(10 * tick)
	if got, _ := d.step(now, in(1, 0.9, false)); got < 0.5 {
		t.Fatalf("setup: %v", got)
	}
	got, show := d.step(now.Add(tick), in(2, 0.02, false))
	if !show || got > 0.02+1e-9 {
		t.Fatalf("new pass must start at its own value, got %.3f show=%v", got, show)
	}
	if got2, _ := d.step(now.Add(2*tick), in(2, 0.02, false)); got2 > 0.02+1e-9 {
		t.Fatalf("carried over: %.3f", got2)
	}
}

func TestStalePreviousPassAtRunStartIsInvisible(t *testing.T) {
	var d progressDisplay
	t0 := time.Unix(100, 0)
	for i := 0; i < 3; i++ { // earlier run finished: pass 4 at 100%, ended
		d.step(t0.Add(time.Duration(i)*tick), progressInput{Allowed: true, Slot: true, ID: "old", Pass: 4, Fraction: 1, Ended: true})
	}
	idle := t0.Add(3 * time.Second)
	d.step(idle, progressInput{Allowed: true, Pass: 4, Fraction: 1, Ended: true})
	start := idle.Add(time.Second)
	var prev float64
	for i := 0; i < 4; i++ { // new identity, executor has not reset its counters yet
		got, show := d.step(start.Add(time.Duration(i)*tick), progressInput{Allowed: true, Slot: true, ID: "new", Pass: 4, Fraction: 1, Ended: true})
		if !show || got != 0 {
			t.Fatalf("stale sample leaked: %.3f show=%v", got, show)
		}
	}
	for i := 4; i < 12; i++ {
		got, show := d.step(start.Add(time.Duration(i)*tick), in2("new", 5, 0.3, false))
		if !show || got+1e-9 < prev || got > 0.3+1e-9 {
			t.Fatalf("step %d got %.3f prev %.3f", i, got, prev)
		}
		prev = got
	}
	if prev < 0.29 {
		t.Fatalf("new pass never shown: %.3f", prev)
	}
}

func in2(id string, pass int64, f float64, ended bool) progressInput {
	return progressInput{Allowed: true, Slot: true, ID: id, Pass: pass, Fraction: f, Ended: ended}
}

func TestCompletionSweepsHoldsThenIdles(t *testing.T) {
	var d progressDisplay
	t0 := time.Unix(100, 0)
	d.step(t0, in(1, 0.1, false))
	d.step(t0.Add(tick), in(1, 0.1, false))
	end := t0.Add(2 * tick)
	var reached, idleAt time.Time
	for i := 0; i < 40; i++ {
		now := end.Add(time.Duration(i) * tick)
		// the controller drops the slot ~100 ms after the executor ends: the hold must survive that
		slot := now.Sub(end) < 100*time.Millisecond
		got, show := d.step(now, progressInput{Allowed: true, Slot: slot, ID: "s", Pass: 1, Fraction: 1, Ended: true})
		if got >= 1 && reached.IsZero() {
			reached = now
		}
		if !show {
			idleAt = now
			break
		}
	}
	if reached.IsZero() || idleAt.IsZero() {
		t.Fatalf("reached=%v idle=%v", reached, idleAt)
	}
	if idleAt.Sub(reached) < progressHold {
		t.Fatalf("held %v < %v", idleAt.Sub(reached), progressHold)
	}
}

func TestStopGoesIdleImmediatelyAndStaysIdle(t *testing.T) {
	var d progressDisplay
	t0 := time.Unix(100, 0)
	for i := 0; i < 5; i++ {
		d.step(t0.Add(time.Duration(i)*tick), in(1, 0.4, false))
	}
	for i := 5; i < 9; i++ { // cancelled at 0.4; slot lingers
		got, show := d.step(t0.Add(time.Duration(i)*tick), in(1, 0.4, true))
		if show || got != 0 {
			t.Fatalf("step %d: stop must idle at once, got %.3f show=%v", i, got, show)
		}
	}
	if _, show := d.step(t0.Add(9*tick), progressInput{Allowed: true, Pass: 1, Fraction: 0.4, Ended: true}); show {
		t.Fatal("slot released: must stay idle")
	}
	if got, show := d.step(t0.Add(10*tick), in(2, 0.05, false)); !show || got > 0.05+1e-9 {
		t.Fatalf("next run must start fresh: %.3f %v", got, show)
	}
}

func TestDisabledOverlayDropsHoldAtOnce(t *testing.T) {
	var d progressDisplay
	t0 := time.Unix(100, 0)
	for i := 0; i < 3; i++ {
		d.step(t0.Add(time.Duration(i)*tick), in(1, 1, true))
	}
	if _, show := d.step(t0.Add(3*tick), progressInput{Allowed: false, Pass: 1, Fraction: 1, Ended: true}); show {
		t.Fatal("disabled overlay must idle at once")
	}
}

// TestPrintFrames writes the real-vs-displayed table used as before/after evidence.
func TestPrintFrames(t *testing.T) {
	var d progressDisplay
	t0 := time.Unix(100, 0)
	var b strings.Builder
	b.WriteString("tick  t_ms  real   displayed  state\n")
	for i := 0; i < 14; i++ {
		now := t0.Add(time.Duration(i) * tick)
		real, ended := 0.1, false
		if i >= 2 {
			real, ended = 1.0, i >= 3
		}
		f, show := d.step(now, progressInput{Allowed: true, Slot: i < 8, ID: "s", Pass: 1, Fraction: real, Ended: ended})
		state := "ring"
		if !show {
			state = "idle"
		}
		fmt.Fprintf(&b, "%3d  %4d  %.2f   %.3f      %s\n", i, now.Sub(t0).Milliseconds(), real, f, state)
	}
	t.Log("\n" + b.String())
}

func TestReEnablingMidRunResumesTheLivePass(t *testing.T) {
	var d progressDisplay
	t0 := time.Unix(100, 0)
	at := func(i int) time.Time { return t0.Add(time.Duration(i) * tick) }
	d.step(at(0), in(1, 0.3, false))
	if _, show := d.step(at(1), progressInput{Allowed: false, Slot: true, ID: "s", Pass: 1, Fraction: 0.4}); show {
		t.Fatal("disabled must not show")
	}
	d.step(at(2), progressInput{Allowed: false, Slot: true, ID: "s", Pass: 1, Fraction: 0.45})
	var prev float64
	for i := 3; i < 6; i++ {
		got, show := d.step(at(i), in(1, 0.5, false))
		if !show || got+1e-9 < prev || got > 0.5+1e-9 {
			t.Fatalf("resume step %d: %.3f show=%v prev=%.3f", i, got, show, prev)
		}
		prev = got
	}
	var reached, idleAt time.Time
	for i := 6; i < 40; i++ {
		got, show := d.step(at(i), in(1, 1, true))
		if got >= 1 && reached.IsZero() {
			reached = at(i)
		}
		if !show {
			idleAt = at(i)
			break
		}
	}
	if reached.IsZero() || idleAt.Sub(reached) < progressHold {
		t.Fatalf("after re-enable the run must complete and hold: reached=%v idle=%v", reached, idleAt)
	}
}

func TestDisabledThenIdleThenNewRunStillIgnoresStalePass(t *testing.T) {
	var d progressDisplay
	t0 := time.Unix(100, 0)
	d.step(t0, in(4, 1, true))
	d.step(t0.Add(tick), progressInput{Allowed: false, Slot: true, ID: "s", Pass: 4, Fraction: 1, Ended: true})
	d.step(t0.Add(2*tick), progressInput{Allowed: false, Pass: 4, Fraction: 1, Ended: true})
	d.step(t0.Add(3*tick), progressInput{Allowed: true, Pass: 4, Fraction: 1, Ended: true})
	if got, show := d.step(t0.Add(4*tick), progressInput{Allowed: true, Slot: true, ID: "n", Pass: 4, Fraction: 1, Ended: true}); !show || got != 0 {
		t.Fatalf("stale pass leaked: %.3f %v", got, show)
	}
}

func TestLargeTimeGapStillSweeps(t *testing.T) {
	var d progressDisplay
	t0 := time.Unix(100, 0)
	d.step(t0, in(1, 0.1, false))
	got, show := d.step(t0.Add(5*time.Second), in(1, 1, false))
	if !show || got > 0.1+float64(100*time.Millisecond)/float64(progressSweep)+1e-9 || got >= 1 {
		t.Fatalf("a stalled frame must advance by at most one capped step, got %.3f", got)
	}
}
