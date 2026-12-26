package hotkey

import "testing"

func TestPressGate(t *testing.T) {
	down := false
	isDown := func(uint32) bool { return down }
	g := newPressGate()
	g.add(1, 0x5A)

	down = true
	if !g.accept(1, isDown) {
		t.Fatal("first press must pass")
	}
	for i := 0; i < 3; i++ {
		if g.accept(1, isDown) {
			t.Fatal("repeat while held must be dropped")
		}
	}
	down = false
	g.tick(isDown)
	down = true
	if !g.accept(1, isDown) {
		t.Fatal("press after the tick observed the release must pass")
	}
	if g.accept(1, isDown) {
		t.Fatal("repeat after the second press must be dropped")
	}
	down = false
	g.tick(isDown)
	if !g.accept(1, isDown) {
		t.Fatal("a tap already released at handling must pass")
	}
	if len(g.held) != 0 {
		t.Fatal("a tap released before handling must leave no held state")
	}
	down = true
	if !g.accept(1, isDown) {
		t.Fatal("press after a tap must pass")
	}
}

func TestPressGateReleaseWithoutTickDropsNextPress(t *testing.T) {
	down := true
	isDown := func(uint32) bool { return down }
	g := newPressGate()
	g.add(1, 1)
	g.accept(1, isDown)
	down = false
	down = true
	if g.accept(1, isDown) {
		t.Fatal("release and repress inside one tick is indistinguishable from a repeat: documented drop")
	}
}

func TestPressGateUngatedAndRemoved(t *testing.T) {
	g := newPressGate()
	always := func(uint32) bool { return true }
	if !g.accept(7, always) || !g.accept(7, always) {
		t.Fatal("ids without a gate (combos) always pass")
	}
	g.add(2, 1)
	g.accept(2, always)
	g.remove(2)
	if !g.accept(2, always) {
		t.Fatal("a removed id is ungated")
	}
}

// Combos share the gate: Ctrl+R and Alt+R are separate registrations on one key, and under a held
// modifier a release plus re-press of R fires again while its auto-repeat does not.
func TestPressGateCombosOnOneKey(t *testing.T) {
	down := true
	isDown := func(uint32) bool { return down }
	g := newPressGate()
	g.add(1, 0x52)
	g.add(2, 0x52)
	if !g.accept(1, isDown) || g.accept(1, isDown) {
		t.Fatal("ctrl+r: one press fires once")
	}
	if !g.accept(2, isDown) {
		t.Fatal("alt+r is its own registration")
	}
	down = false
	g.tick(isDown)
	down = true
	if !g.accept(1, isDown) {
		t.Fatal("re-press under the same hold must fire")
	}
}

// A script's lock_keyboard starts with the trigger key still down. If the lock swallowed R's
// release, R would stay logically down and the next real Ctrl+R would be taken for a repeat; the
// lock passes that first release, so the next press is accepted once.
func TestPressGateAfterLockPassedTriggerRelease(t *testing.T) {
	down := true
	isDown := func(uint32) bool { return down }
	g := newPressGate()
	g.add(1, 0x52)
	if !g.accept(1, isDown) {
		t.Fatal("first Ctrl+R fires")
	}
	// Swallowed release: R stays logically down, the gate never clears, the next press is dropped.
	g.tick(isDown)
	if g.accept(1, isDown) {
		t.Fatal("model check: a swallowed release looks like a repeat")
	}
	// Passed release: logically up, the tick clears the gate, the next real press is accepted once.
	down = false
	g.tick(isDown)
	down = true
	if !g.accept(1, isDown) || g.accept(1, isDown) {
		t.Fatal("next Ctrl+R after a passed release must fire exactly once")
	}
}
