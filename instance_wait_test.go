package main

import (
	"testing"
	"time"
)

func TestAwaitFirstInstanceAcknowledged(t *testing.T) {
	calls := 0
	got := awaitFirstInstance(time.Now().Add(time.Minute),
		func() bool { calls++; return calls == 3 },
		func() bool { return false },
		func(time.Duration) {})
	if got != instanceShown || calls != 3 {
		t.Fatalf("got %v after %d signals", got, calls)
	}
}

func TestAwaitFirstInstanceExitingThenGoneStartsNormally(t *testing.T) {
	polls := 0
	got := awaitFirstInstance(time.Now().Add(time.Minute),
		func() bool { return false },
		func() bool { polls++; return polls == 4 },
		func(time.Duration) {})
	if got != instanceGone || polls != 4 {
		t.Fatalf("got %v after %d polls", got, polls)
	}
}

func TestAwaitFirstInstanceSignalsBeforeCheckingTheMutex(t *testing.T) {
	var order []string
	awaitFirstInstance(time.Now().Add(time.Minute),
		func() bool { order = append(order, "signal"); return false },
		func() bool { order = append(order, "gone"); return true },
		func(time.Duration) {})
	if len(order) != 2 || order[0] != "signal" || order[1] != "gone" {
		t.Fatalf("order %v", order)
	}
}

func TestAwaitFirstInstanceTimesOutAtTheBound(t *testing.T) {
	now := time.Now()
	deadline := now.Add(50 * time.Millisecond)
	slept := time.Duration(0)
	got := awaitFirstInstance(deadline,
		func() bool { return false },
		func() bool { return false },
		func(d time.Duration) { slept += d; time.Sleep(d) })
	if got != instanceTimeout || slept == 0 || time.Since(now) > 2*time.Second {
		t.Fatalf("got %v slept %v in %v", got, slept, time.Since(now))
	}
}
