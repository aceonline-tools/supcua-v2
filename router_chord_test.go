package main

import (
	"testing"

	"github.com/yanmad27/supcua-v2/bridge"
	"github.com/yanmad27/supcua-v2/hotkey"
	"github.com/yanmad27/supcua-v2/model"
)

// chordOS is an osSim that also implements the chord seam; it fails the test if a chord ever
// reaches Register (RegisterHotKey / VK 0).
type chordOS struct {
	*osSim
	t      *testing.T
	chords map[int]model.Hotkey
	cbs    map[int]hotkey.HotkeyCallback
	log    []string
}

func newChordOS(t *testing.T) *chordOS {
	return &chordOS{osSim: newOSSim(), t: t, chords: map[int]model.Hotkey{}, cbs: map[int]hotkey.HotkeyCallback{}}
}

func (c *chordOS) Register(hk model.Hotkey, cb hotkey.HotkeyCallback) (int, error) {
	if hotkey.IsChord(hk) {
		c.t.Fatalf("a modifier-only binding reached Register: %+v", hk)
	}
	return c.osSim.Register(hk, cb)
}

func (c *chordOS) RegisterChord(hk model.Hotkey, cb hotkey.HotkeyCallback) (int, error) {
	id := 1000 + len(c.log)
	c.chords[id], c.cbs[id] = hk, cb
	c.log = append(c.log, "regchord:"+comboKey(hk))
	return id, nil
}

func (c *chordOS) Unregister(id int) error {
	if hk, ok := c.chords[id]; ok {
		c.log = append(c.log, "unreg:"+comboKey(hk))
		delete(c.chords, id)
		return nil
	}
	return c.osSim.Unregister(id)
}

func chordRig(t *testing.T) (*rig, *chordOS) {
	g := newRouterRig(true)
	co := newChordOS(t)
	g.r.reg = co
	return g, co
}

func TestChordFlowsThroughReserveCommitAbort(t *testing.T) {
	g, co := chordRig(t)
	base := []model.Script{tScript("a", true, hkc("f8", "ctrl"))}
	g.set.SetScripts(base)
	chord := tScript("c", true, hkc("", "lctrl", "lshift"))
	next := append(append([]model.Script{}, base...), chord)

	tx, err := g.set.Reserve(next)
	if err != nil {
		t.Fatal(err)
	}
	if len(co.chords) != 1 {
		t.Fatalf("Reserve must register the chord with the seam: %v", co.log)
	}
	tx.Abort()
	if len(co.chords) != 0 {
		t.Fatalf("Abort must release the chord: %v", co.log)
	}

	tx, err = g.set.Reserve(next)
	if err != nil {
		t.Fatal(err)
	}
	g.set.SetScripts(next)
	tx.Commit()
	if len(co.chords) != 1 {
		t.Fatalf("Commit keeps the chord: %v", co.log)
	}
	for id, cb := range co.cbs {
		if _, live := co.chords[id]; live {
			cb(id, 1)
		}
	}
	if len(g.run.starts) != 1 || g.run.starts[0] != "c" {
		t.Fatalf("chord callback must run script c: %v", g.run.starts)
	}
}

func TestChordMoveAndSwapArePureReroutes(t *testing.T) {
	g, co := chordRig(t)
	g.set.SetScripts([]model.Script{tScript("a", true, hkc("", "lctrl", "lshift")), tScript("b", true, nil)})
	n := len(co.log)
	next := []model.Script{tScript("a", true, nil), tScript("b", true, hkc("", "lshift", "lctrl"))}
	tx, err := g.set.Reserve(next)
	if err != nil {
		t.Fatal(err)
	}
	g.set.SetScripts(next)
	tx.Commit()
	if len(co.log) != n {
		t.Fatalf("moved chord must not touch the seam: %v", co.log[n:])
	}

	g2, co2 := chordRig(t)
	g2.startFixed(combo("", "lctrl", "lshift"), combo("o", "ctrl"))
	n = len(co2.log)
	osn := len(g2.os.callLog())
	ftx, err := g2.fixed.reserve(map[string]model.Hotkey{bridge.HotkeyGlobal: combo("o", "ctrl"), bridge.HotkeyOverlay: combo("", "lctrl", "lshift")})
	if err != nil {
		t.Fatal(err)
	}
	ftx.Commit()
	if len(co2.log) != n || len(g2.os.callLog()) != osn {
		t.Fatalf("swap must be a pure reroute: %v %v", co2.log[n:], g2.os.callLog())
	}
	if !hotkey.IsChord(g2.fixed.desired(bridge.HotkeyOverlay)) {
		t.Fatal("overlay should hold the chord")
	}
}

func TestChordRefusedWithoutSeamIsReportedNotFatal(t *testing.T) {
	g := newRouterRig(true) // osSim has no RegisterChord
	g.set.SetScripts([]model.Script{tScript("c", true, hkc("", "lctrl", "lshift")), tScript("a", true, hkc("f8", "ctrl"))})
	if !sameSet(g.os.combos(), "ctrl+f8") {
		t.Fatalf("only the combo may be live: %v", g.os.combos())
	}
	got := g.sink.wait(t, 1)
	if got[0].ScriptID != "c" || got[0].Display != "lctrl + lshift" {
		t.Fatalf("failure: %+v", got)
	}
}

func TestLoadTimeOverlapRegistersBothAndReportsAdvisory(t *testing.T) {
	g, co := chordRig(t)
	g.set.SetScripts([]model.Script{
		tScript("g", true, hkc("", "ctrl", "shift")),
		tScript("s", true, hkc("", "lctrl", "lshift")),
		tScript("b", true, hkc("lctrl")),
		tScript("ok", true, hkc("", "ralt", "rshift")),
	})
	if len(co.chords) != 3 || !co.osSim.combos()["lctrl"] {
		t.Fatalf("all must register: chords=%d %v", len(co.chords), co.osSim.combos())
	}
	got := g.sink.wait(t, 6)
	n := 0
	for _, f := range got {
		if f.Reason != bridge.FailureReasonOverlap || f.Code != bridge.CodeHotkeyConflict || f.Also == nil {
			t.Fatalf("not an overlap advisory: %+v", f)
		}
		if f.ScriptID == "ok" || f.Also.ScriptID == "ok" {
			t.Fatalf("disjoint binding reported: %+v", f)
		}
		n++
	}
	if n != 6 { // g<->s, g<->b, s<->b, each reported on both sides
		t.Fatalf("got %d advisories: %+v", n, got)
	}
}
