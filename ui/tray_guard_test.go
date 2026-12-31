package ui

import (
	"testing"
	"time"
)

type guardRig struct {
	g       *trayGuard
	repairs int
	shows   int
	exiting bool
	okAfter int
	timers  []func()
	waits   []time.Duration
}

func newGuardRig(okAfter int) *guardRig {
	r := &guardRig{okAfter: okAfter}
	r.g = &trayGuard{
		repair:  func() bool { r.repairs++; return okAfter > 0 && r.repairs >= okAfter },
		show:    func() { r.shows++ },
		exiting: func() bool { return r.exiting },
		post:    func(f func()) { f() },
		after:   func(d time.Duration, f func()) { r.waits = append(r.waits, d); r.timers = append(r.timers, f) },
		delays:  trayRetryDelays,
	}
	return r
}

func (r *guardRig) fire() {
	t := r.timers
	r.timers = nil
	for _, f := range t {
		f()
	}
}

func TestGuardHealthyTrayDoesNothingElse(t *testing.T) {
	r := newGuardRig(1)
	r.g.Ensure()
	if r.repairs != 1 || r.shows != 0 || len(r.timers) != 0 {
		t.Fatalf("repairs=%d shows=%d timers=%d", r.repairs, r.shows, len(r.timers))
	}
}

func TestGuardRetriesOnTheScheduleThenRecovers(t *testing.T) {
	r := newGuardRig(3)
	r.g.Ensure()
	for len(r.timers) > 0 {
		r.fire()
	}
	if r.shows != 0 || r.repairs != 3 {
		t.Fatalf("repairs=%d shows=%d", r.repairs, r.shows)
	}
	if len(r.waits) != 2 || r.waits[0] != trayRetryDelays[0] || r.waits[1] != trayRetryDelays[1] {
		t.Fatalf("waits=%v", r.waits)
	}
}

func TestGuardShowsTheWindowOnceWhenTheIconCannotBeMade(t *testing.T) {
	r := newGuardRig(0)
	r.g.Ensure()
	for len(r.timers) > 0 {
		r.fire()
	}
	if r.shows != 1 || r.repairs != 1+len(trayRetryDelays) {
		t.Fatalf("repairs=%d shows=%d", r.repairs, r.shows)
	}
}

func TestGuardDoesNothingOnceExitBegan(t *testing.T) {
	r := newGuardRig(0)
	r.g.Ensure()
	r.exiting = true
	before := r.repairs
	r.fire()
	r.g.Ensure()
	if r.repairs != before || r.shows != 0 || len(r.timers) != 0 {
		t.Fatalf("repairs %d->%d shows=%d timers=%d", before, r.repairs, r.shows, len(r.timers))
	}
}

func TestGuardNewEnsureCancelsThePendingChain(t *testing.T) {
	r := newGuardRig(0)
	r.g.Ensure()
	stale := r.timers
	r.timers = nil
	r.okAfter = 1
	r.g.repair = func() bool { r.repairs++; return true }
	r.g.Ensure()
	n := r.repairs
	for _, f := range stale {
		f()
	}
	if r.repairs != n || r.shows != 0 {
		t.Fatalf("stale timer acted: repairs %d->%d shows=%d", n, r.repairs, r.shows)
	}
}
