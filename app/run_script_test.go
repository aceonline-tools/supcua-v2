package app

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yanmad27/supcua-v2/app/status"
	"github.com/yanmad27/supcua-v2/model"
)

func runRef(id string) model.Action { return model.Action{Type: model.ActionRunScript, ScriptID: id} }

func chainScript(id string, actions ...model.Action) model.Script {
	return model.Script{ID: id, Name: id, Enabled: true, RunMode: model.RunModeOnce, Actions: actions}
}

func TestRunScript_OneRunOneQueueEntry(t *testing.T) {
	c, sim := newCtl(t)
	child := chainScript("child", marker("x"), marker("y"))
	parent := chainScript("parent", marker("a"), runRef("child"), marker("z"))
	c.SetScriptSource(func() []model.Script { return []model.Script{parent, child} })
	c.StartScript(parent)
	eventually(t, "chain ran", func() bool { return sim.count("run:z") == 1 })
	eventually(t, "idle", idle(c))
	var got []string
	for _, e := range sim.order() {
		if strings.HasPrefix(e, "run:") {
			got = append(got, e[4:])
		}
	}
	if strings.Join(got, ",") != "a,x,y,z" {
		t.Fatalf("order=%v", got)
	}
	if sim.count("unlockall") != 1 {
		t.Fatalf("unlockall=%d: nested run must not be a separate run", sim.count("unlockall"))
	}
}

func TestRunScript_StopDuringNestedEndsCleanly(t *testing.T) {
	c, sim := newCtl(t)
	child := blocking("child")
	parent := chainScript("parent", marker("a"), runRef("child"), marker("z"))
	c.SetScriptSource(func() []model.Script { return []model.Script{parent, child} })
	c.StartScript(parent)
	eventually(t, "nested running", func() bool { return sim.count("run:child") == 1 })
	if c.Snapshot().RunningScriptID != "parent" {
		t.Fatalf("snapshot=%+v", c.Snapshot())
	}
	start := time.Now()
	c.StopRunningScript()
	eventually(t, "idle", idle(c))
	if time.Since(start) > 2*time.Second || sim.count("run:z") != 0 {
		t.Fatalf("stop took %v, z ran %d", time.Since(start), sim.count("run:z"))
	}
	c.StartScript(quick("after"))
	eventually(t, "next run works", func() bool { return sim.count("run:after") == 1 })
}

func TestRunScript_MissingAndCycleEndRunWithoutHang(t *testing.T) {
	c, sim := newCtl(t)
	a := chainScript("a", marker("a"), runRef("b"))
	b := chainScript("b", marker("b"), runRef("a"))
	bad := chainScript("bad", marker("m"), runRef("ghost"), marker("n"))
	c.SetScriptSource(func() []model.Script { return []model.Script{a, b, bad} })
	c.StartScript(a)
	eventually(t, "cycle run ended", idle(c))
	c.StartScript(bad)
	eventually(t, "missing run ended", func() bool { return sim.count("run:m") == 1 })
	eventually(t, "idle", idle(c))
	if sim.count("run:n") != 0 || sim.count("run:a") != 1 || sim.count("run:b") != 1 {
		t.Fatalf("order=%v", sim.order())
	}
}

func lastErrors(c *Controller) func() status.Snapshot {
	var mu sync.Mutex
	var last status.Snapshot
	c.Subscribe(func(s status.Snapshot) { mu.Lock(); last = s; mu.Unlock() })
	return func() status.Snapshot { mu.Lock(); defer mu.Unlock(); return last }
}

func TestRunScript_FailurePublishedThenClearedByNextRun(t *testing.T) {
	c, sim := newCtl(t)
	last := lastErrors(c)
	a := chainScript("a", marker("a"), runRef("b"))
	b := chainScript("b", marker("b"), runRef("a"))
	bad := chainScript("bad", marker("m"), runRef("ghost"))
	c.SetScriptSource(func() []model.Script { return []model.Script{a, b, bad} })

	c.StartScript(bad)
	eventually(t, "missing-target error published", func() bool { return last().LastErrorCode == "missing_script" })
	if s := last(); s.LastErrorScript != "bad" || s.LastErrorDetail != "ghost" {
		t.Fatalf("snapshot=%+v", s)
	}
	eventually(t, "idle", idle(c))
	c.StartScript(a)
	eventually(t, "cycle error published", func() bool { return last().LastErrorCode == "script_cycle" })
	if s := last(); s.LastErrorDetail != "a → b → a" {
		t.Fatalf("detail=%q", s.LastErrorDetail)
	}
	eventually(t, "idle", idle(c))
	c.StartScript(quick("ok"))
	eventually(t, "next run cleared the error", func() bool { return sim.count("run:ok") == 1 && last().LastErrorCode == "" })
}

func TestRunScript_StopDoesNotPublishAnError(t *testing.T) {
	c, sim := newCtl(t)
	last := lastErrors(c)
	child := blocking("child")
	parent := chainScript("parent", runRef("child"))
	c.SetScriptSource(func() []model.Script { return []model.Script{parent, child} })
	c.StartScript(parent)
	eventually(t, "nested running", func() bool { return sim.count("run:child") == 1 })
	c.StopRunningScript()
	eventually(t, "idle", idle(c))
	time.Sleep(20 * time.Millisecond)
	if s := last(); s.LastErrorCode != "" || s.LastErrorScript != "" {
		t.Fatalf("a stop must not look like a failure: %+v", s)
	}
}
