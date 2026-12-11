//go:build windows && supcua_integration

package modonly

import (
	"testing"
)

func requireNone(t *testing.T, g *rig, names ...string) {
	t.Helper()
	settle()
	for _, n := range names {
		if c := g.count(n); c != 0 {
			t.Errorf("%s fired %d times, want 0", n, c)
		}
	}
}

// (a)
func TestModOnlyTapFiresWhileReceiverHasFocus(t *testing.T) {
	g := newRig(t)
	g.chord("lctrl+lshift", "lctrl", "lshift")
	g.send(dn(vkLCtrl), dn(vkLShift), up(vkLShift), up(vkLCtrl))
	if !g.waitCount("lctrl+lshift", 1) {
		t.Fatal("LCtrl+LShift tap did not fire")
	}
	settle()
	if c := g.count("lctrl+lshift"); c != 1 {
		t.Fatalf("fired %d times, want exactly 1", c)
	}
	if n := g.rcv.chars.Load(); n != 0 {
		t.Fatalf("receiver got %d characters from a modifier-only tap", n)
	}
	g.send(dn(vkLShift), dn(vkLCtrl), up(vkLCtrl), up(vkLShift)) // other press and release order
	if !g.waitCount("lctrl+lshift", 2) {
		t.Fatal("LShift-first / LCtrl-released-first tap did not fire")
	}
}

// (b)
func TestModOnlyChordNotFiredWithMainKeyAndComboStillFires(t *testing.T) {
	g := newRig(t)
	g.registerControl()
	g.chord("chord", "lctrl", "lshift")
	g.legacy("combo", []string{"ctrl", "shift"}, "f9")
	g.send(dn(vkLCtrl), dn(vkLShift), dn(vkF9), up(vkF9), up(vkLShift), up(vkLCtrl))
	if !g.waitCount("combo", 1) {
		t.Fatal("Ctrl+Shift+F9 combo did not fire")
	}
	requireNone(t, g, "chord")
	g.control()
}

// (c)
func TestModOnlyChordNotFiredWithArrowKey(t *testing.T) {
	g := newRig(t)
	g.registerControl()
	g.chord("chord", "lctrl", "lshift")
	g.send(dn(vkLCtrl), dn(vkLShift), dn(vkRight), up(vkRight), up(vkLShift), up(vkLCtrl))
	requireNone(t, g, "chord")
	g.control()
}

// (d)
func TestModOnlyThirdModifierDoesNotFireTwoModifierBinding(t *testing.T) {
	g := newRig(t)
	g.registerControl()
	g.chord("two", "lctrl", "lshift")
	g.chord("three", "lctrl", "lalt", "lshift")
	g.send(dn(vkLCtrl), dn(vkLAlt), dn(vkLShift), up(vkLShift), up(vkLAlt), up(vkLCtrl))
	if !g.waitCount("three", 1) {
		t.Fatal("LCtrl+LAlt+LShift binding did not fire")
	}
	requireNone(t, g, "two")
	g.control()
}

// (e)
func TestModOnlyFiresWithAlreadyHeldWASD(t *testing.T) {
	g := newRig(t)
	g.chord("chord", "lctrl", "lshift")
	g.send(dn(vkW))
	g.send(dn(vkLCtrl), dn(vkLShift), dn(vkW), up(vkLShift), up(vkLCtrl)) // W auto-repeat during the gesture
	if !g.waitCount("chord", 1) {
		t.Fatal("tap with W already held did not fire")
	}
	g.send(up(vkW))
}

// (e2) a fresh press of W during the gesture cancels it
func TestModOnlyFreshKeyDuringGestureCancels(t *testing.T) {
	g := newRig(t)
	g.registerControl()
	g.chord("chord", "lctrl", "lshift")
	g.send(dn(vkLCtrl), dn(vkLShift), dn(vkW), up(vkW), up(vkLShift), up(vkLCtrl))
	requireNone(t, g, "chord")
	g.control()
}

// (g)
func TestModOnlyLegacyHotkeysUnaffectedWithChordsRegistered(t *testing.T) {
	g := newRig(t)
	g.chord("chord", "lctrl", "lshift")
	g.legacy("rctrl", nil, "rctrl")
	g.legacy("combo", []string{"ctrl", "shift"}, "f8")
	g.send(dn(vkRCtrl), up(vkRCtrl))
	if !g.waitCount("rctrl", 1) {
		t.Fatal("bare RCtrl hotkey did not fire")
	}
	g.send(dn(vkLCtrl), dn(vkLShift), dn(vkF8), up(vkF8), up(vkLShift), up(vkLCtrl))
	if !g.waitCount("combo", 1) {
		t.Fatal("Ctrl+Shift+F8 combo did not fire")
	}
	requireNone(t, g, "chord")
	if c := g.count("rctrl"); c != 1 {
		t.Fatalf("bare RCtrl fired %d times", c)
	}
	g.send(dn(vkLCtrl), dn(vkLShift), up(vkLShift), up(vkLCtrl)) // and the chord still works afterwards
	if !g.waitCount("chord", 1) {
		t.Fatal("chord did not fire after the legacy hotkeys")
	}
}

// (i) an unregistered binding is silent while the hooks are still live for another one
func TestModOnlyUnregisterSilencesBinding(t *testing.T) {
	g := newRig(t)
	g.registerControl()
	id, err := g.m.RegisterChord(modHK("lctrl", "lshift"), g.bump("chord"))
	if err != nil {
		t.Fatal(err)
	}
	if err := g.m.Unregister(id); err != nil {
		t.Fatal(err)
	}
	g.send(dn(vkLCtrl), dn(vkLShift), up(vkLShift), up(vkLCtrl))
	requireNone(t, g, "chord")
	g.control()
}
