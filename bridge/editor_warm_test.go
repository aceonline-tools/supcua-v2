package bridge

import (
	"testing"
	"time"
)

// warmRig has a ready, adoptable warm window (gen) and the gate closed.
func warmRig(t *testing.T) (*edRig, uint64) {
	t.Helper()
	e := newEdRig(t, edScript("a"), edScript("b"))
	e.b.WarmEditor()
	e.clk.Advance(warmFirstDelay)
	if e.h.countLog("createWarm") != 1 {
		t.Fatalf("warm window not created: %v", e.h.log)
	}
	g := e.b.win.warmGen
	e.mustCall(t, "editor.warmReady", `{"gen":`+itoa(int(g))+`}`)
	return e, g
}

func TestWarmWindowIsInvisibleToTheGateAndTheEditorState(t *testing.T) {
	e, _ := warmRig(t)
	if e.ctl.Snapshot().EditDialogOpen || e.b.EditorOpen() || e.b.win.State() != "none" || e.b.win.currentGen() != 0 {
		t.Fatal("a warm window must not raise the gate or count as an editor")
	}
	if !e.b.WarmEditorReady() {
		t.Fatal("ready")
	}
}

func TestOpenAdoptsTheWarmWindowAndRaisesTheGateOnce(t *testing.T) {
	e, g := warmRig(t)
	res := e.mustCall(t, "editor.openWindow", `{"id":"a"}`)
	if res["status"] != "opening" || uint64(res["gen"].(float64)) != g {
		t.Fatalf("must adopt the warm generation: %v", res)
	}
	if !e.h.order("enableMain=false,gate=open", "adopt") || e.h.countLog("create") != 0 {
		t.Fatalf("gate and main-disable come before adoption, no cold create: %v", e.h.log)
	}
	if !e.ctl.Snapshot().EditDialogOpen || e.b.win.State() != "loading" || e.h.count(evEditorAttach) != 1 {
		t.Fatal("adopted state")
	}
	if e.b.WarmEditorReady() {
		t.Fatal("the warm slot is consumed")
	}
	again := e.mustCall(t, "editor.openWindow", `{"id":"b"}`)
	if again["status"] != "focused" || e.h.countLog("adopt") != 1 || e.h.count(evEditorAttach) != 1 {
		t.Fatalf("a repeat focuses, never re-attaches: %v", again)
	}
	e.gen = g
	e.mustCall(t, "editor.windowReady", ``)
	if _, err := e.call(t, "editor.windowReady", ``); err == nil {
		t.Fatal("a duplicate attach round must be rejected")
	}
	if e.b.win.warmPageReady(g) == nil {
		t.Fatal("the adopted window is no longer a warm window")
	}
}

func TestAdoptedWindowCloseReleasesTheGateAndRewarms(t *testing.T) {
	e, g := warmRig(t)
	e.mustCall(t, "editor.openWindow", `{"id":"a"}`)
	e.gen = g
	e.mustCall(t, "editor.windowReady", ``)
	e.mustCall(t, "editor.open", `{"id":"a"}`)
	e.mustCall(t, "editor.measured", `{"token":1,"cssW":1000,"cssH":700,"dpr":1}`)
	e.b.win.teardown(g, tdFailed, "x", "x")
	e.waitDone(t)
	if e.ctl.Snapshot().EditDialogOpen || !e.h.isDestroyed(g) {
		t.Fatal("close releases the gate and destroys the used window")
	}
	e.clk.Advance(rewarmDelay)
	if e.h.countLog("createWarm") != 2 || e.ctl.Snapshot().EditDialogOpen {
		t.Fatalf("a fresh warm window follows, gate untouched: %v", e.h.log)
	}
}

func TestWarmGenerationRPCsAndStaleAttachAreRejected(t *testing.T) {
	e := newEdRig(t, edScript("a"))
	e.b.WarmEditor()
	e.clk.Advance(warmFirstDelay)
	g := e.b.win.warmGen
	if _, err := e.call(t, "editor.warmReady", `{"gen":`+itoa(int(g)+7)+`}`); err == nil {
		t.Fatal("warmReady for another generation")
	}
	if _, err := e.call(t, "editor.windowReady", ``); err == nil {
		t.Fatal("windowReady before adoption")
	}
	e.mustCall(t, "editor.warmReady", `{"gen":`+itoa(int(g))+`}`)
	if _, err := e.call(t, "editor.warmReady", `{"gen":`+itoa(int(g))+`}`); err == nil {
		t.Fatal("duplicate warmReady")
	}
	if e.b.win.State() != "none" || e.ctl.Snapshot().EditDialogOpen {
		t.Fatal("warm RPCs never move state or the gate")
	}
}

func TestOpenFallsBackToColdWhenWarmIsMissingNotReadyOrCrashed(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		e := newEdRig(t, edScript("a"))
		e.mustCall(t, "editor.openWindow", `{"id":"a"}`)
		if e.h.countLog("create") != 1 || e.h.countLog("adopt") != 0 {
			t.Fatal(e.h.log)
		}
	})
	t.Run("not ready", func(t *testing.T) {
		e := newEdRig(t, edScript("a"))
		e.b.WarmEditor()
		e.clk.Advance(warmFirstDelay)
		g := e.b.win.warmGen
		e.mustCall(t, "editor.openWindow", `{"id":"a"}`)
		if e.h.countLog("create") != 1 || !e.h.isDestroyed(g) || e.h.countLog("adopt") != 0 {
			t.Fatal(e.h.log)
		}
	})
	t.Run("crashed", func(t *testing.T) {
		e, g := warmRig(t)
		e.b.win.ProcessFailed(g, 0)
		if !e.h.isDestroyed(g) || e.b.WarmEditorReady() || e.ctl.Snapshot().EditDialogOpen || e.b.win.State() != "none" {
			t.Fatal("a crashed warm window is discarded silently")
		}
		e.mustCall(t, "editor.openWindow", `{"id":"a"}`)
		if e.h.countLog("create") != 1 {
			t.Fatal(e.h.log)
		}
	})
	t.Run("adopt refused", func(t *testing.T) {
		e, g := warmRig(t)
		e.h.adoptFails = true
		e.mustCall(t, "editor.openWindow", `{"id":"a"}`)
		if e.h.countLog("create") != 1 || !e.h.isDestroyed(g) {
			t.Fatal(e.h.log)
		}
	})
	t.Run("rapid reopen while rewarming", func(t *testing.T) {
		e, g := warmRig(t)
		e.mustCall(t, "editor.openWindow", `{"id":"a"}`)
		e.gen = g
		e.b.win.teardown(g, tdFailed, "x", "x")
		e.waitDone(t)
		e.mustCall(t, "editor.openWindow", `{"id":"b"}`)
		if e.h.countLog("create") != 1 || e.h.countLog("adopt") != 1 {
			t.Fatalf("rewarm not ready yet: cold: %v", e.h.log)
		}
		e.clk.Advance(rewarmDelay)
		if e.h.countLog("createWarm") != 1 {
			t.Fatalf("no warm window while an editor is active: %v", e.h.log)
		}
	})
}

func TestShutdownDestroysTheWarmWindowAndCancelsRewarm(t *testing.T) {
	e, g := warmRig(t)
	e.b.win.beginShutdown(time.Time{})
	if !e.h.isDestroyed(g) || e.b.WarmEditorReady() {
		t.Fatal("shutdown destroys the warm window")
	}
	e.clk.Advance(time.Minute)
	if e.h.countLog("createWarm") != 1 {
		t.Fatal("no rewarm after shutdown began")
	}
	e2 := newEdRig(t, edScript("a"))
	e2.b.WarmEditor() // pending creation
	e2.b.win.beginShutdown(time.Time{})
	e2.clk.Advance(time.Minute)
	if e2.h.countLog("createWarm") != 0 {
		t.Fatal("a pending creation is cancelled")
	}
}
