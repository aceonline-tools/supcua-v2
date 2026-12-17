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
