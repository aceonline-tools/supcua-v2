package executor

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/yanmad27/supcua-v2/model"
)

func mk(id string) model.Action { return model.Action{Type: model.ActionKeyDown, Key: id} }
func runS(id string) model.Action {
	return model.Action{Type: model.ActionRunScript, ScriptID: id}
}
func sc(id string, actions ...model.Action) model.Script {
	return model.Script{ID: id, Name: strings.ToUpper(id), Enabled: true, RunMode: model.RunModeOnce, Actions: actions}
}

func resolverOf(scripts ...model.Script) ScriptResolver {
	m := map[string]model.Script{}
	for _, s := range scripts {
		m[s.ID] = s
	}
	return func(id string) (model.Script, bool) { s, ok := m[id]; return s, ok }
}

func kds(f *fakeSim) string {
	var out []string
	for _, e := range f.log() {
		if strings.HasPrefix(e, "kd:") {
			out = append(out, e[3:])
		}
	}
	return strings.Join(out, ",")
}

func runWith(t *testing.T, root model.Script, others ...model.Script) (*fakeSim, error) {
	t.Helper()
	sim := &fakeSim{}
	ex := NewExecutor(sim, nil, 1)
	return sim, ex.ExecuteWith(context.Background(), root, resolverOf(append(others, root)...))
}

func TestRunScript_InPlaceOrder(t *testing.T) {
	sim, err := runWith(t, sc("p", mk("a"), runS("c"), mk("z")), sc("c", mk("x"), mk("y")))
	if err != nil || kds(sim) != "a,x,y,z" {
		t.Fatalf("err=%v order=%s", err, kds(sim))
	}
	t.Logf("fake input log: %v", sim.log())
}

func TestRunScript_IgnoresTargetRunModeOnce(t *testing.T) {
	child := sc("c", mk("x"))
	child.RunMode, child.Enabled = model.RunModeInfinite, false
	sim, err := runWith(t, sc("p", runS("c"), mk("z")), child)
	if err != nil || kds(sim) != "x,z" {
		t.Fatalf("err=%v order=%s", err, kds(sim))
	}
}

func TestRunScript_InsideLoopAndIfImage(t *testing.T) {
	loop := model.Action{Type: model.ActionLoop, LoopCount: 3, Actions: []model.Action{mk("a"), runS("c")}}
	sim, err := runWith(t, sc("p", loop), sc("c", mk("x")))
	if err != nil || kds(sim) != "a,x,a,x,a,x" {
		t.Fatalf("loop: err=%v order=%s", err, kds(sim))
	}

	sim = &fakeSim{}
	det := &fakeDetector{foundAfter: 0}
	ex := NewExecutor(sim, det, 1)
	ifa := model.Action{Type: model.ActionIfImage, ThenActions: []model.Action{runS("c")}, ElseActions: []model.Action{mk("e")}}
	root := sc("p", ifa, mk("z"))
	if err := ex.ExecuteWith(context.Background(), root, resolverOf(root, sc("c", mk("x")))); err != nil || kds(sim) != "x,z" {
		t.Fatalf("then: err=%v order=%s", err, kds(sim))
	}
	sim2 := &fakeSim{}
	det2 := &fakeDetector{foundAfter: -1}
	ex2 := NewExecutor(sim2, det2, 1)
	if err := ex2.ExecuteWith(context.Background(), root, resolverOf(root, sc("c", mk("x")))); err != nil || kds(sim2) != "e,z" {
		t.Fatalf("else: err=%v order=%s", err, kds(sim2))
	}
}

func TestRunScript_MultiLevel(t *testing.T) {
	sim, err := runWith(t, sc("a", mk("1"), runS("b"), mk("5")), sc("b", mk("2"), runS("c"), mk("4")), sc("c", mk("3")))
	if err != nil || kds(sim) != "1,2,3,4,5" {
		t.Fatalf("err=%v order=%s", err, kds(sim))
	}
}

func TestRunScript_SameTargetTwiceIsNotACycle(t *testing.T) {
	sim, err := runWith(t, sc("p", runS("c"), runS("c")), sc("c", mk("x")))
	if err != nil || kds(sim) != "x,x" {
		t.Fatalf("err=%v order=%s", err, kds(sim))
	}
}

func TestRunScript_CancelMidNested(t *testing.T) {
	sim := &fakeSim{}
	ex := NewExecutor(sim, nil, 1)
	root := sc("p", mk("a"), runS("c"), mk("z"))
	child := sc("c", mk("x"), model.Action{Type: model.ActionDelay, DelayMs: 3600000}, mk("y"))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- ex.ExecuteWith(ctx, root, resolverOf(root, child)) }()
	deadline := time.Now().Add(5 * time.Second)
	for sim.count("kd:x") == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	start := time.Now()
	cancel()
	select {
	case err := <-done:
		if err != context.Canceled || time.Since(start) > time.Second {
			t.Fatalf("err=%v after %v", err, time.Since(start))
		}
	case <-time.After(5 * time.Second):
		t.Fatal("did not return after cancel")
	}
	if got := kds(sim); got != "a,x" {
		t.Fatalf("order=%s", got)
	}
	t.Logf("fake input log after stop mid-nested: %v", sim.log())
	if sim.count("unlockall") != 1 {
		t.Fatal("inputs not released")
	}
}

func TestRunScript_Cycles(t *testing.T) {
	_, err := runWith(t, sc("a", mk("1"), runS("a")))
	if err == nil || err.Error() != "script cycle: A → A" {
		t.Fatalf("self: %v", err)
	}
	sim, err := runWith(t, sc("a", mk("1"), runS("b")), sc("b", mk("2"), runS("a")))
	if err == nil || err.Error() != "script cycle: A → B → A" || kds(sim) != "1,2" {
		t.Fatalf("a-b-a: %v order=%s", err, kds(sim))
	}
}

func TestRunScript_CycleThroughLoopNoHang(t *testing.T) {
	loop := model.Action{Type: model.ActionLoop, LoopCount: 0, Actions: []model.Action{runS("b")}}
	_, err := runWith(t, sc("a", loop), sc("b", mk("x"), runS("a")))
	if err == nil || !strings.Contains(err.Error(), "script cycle: A → B → A") {
		t.Fatalf("err=%v", err)
	}
}

func TestRunScript_DepthLimit(t *testing.T) {
	var all []model.Script
	for i := 0; i <= model.MaxScriptDepth+2; i++ {
		id := "s" + string(rune('a'+i))
		next := "s" + string(rune('a'+i+1))
		all = append(all, sc(id, mk(id), runS(next)))
	}
	sim, err := runWith(t, all[0], all[1:]...)
	if err == nil || !strings.Contains(err.Error(), "nesting too deep") {
		t.Fatalf("err=%v", err)
	}
	if n := len(strings.Split(kds(sim), ",")); n != model.MaxScriptDepth {
		t.Fatalf("ran %d levels, want %d", n, model.MaxScriptDepth)
	}
}

func TestRunScript_MissingTarget(t *testing.T) {
	sim, err := runWith(t, sc("p", mk("a"), runS("ghost"), mk("z")))
	if err == nil || err.Error() != `referenced script "ghost" not found` || kds(sim) != "a" {
		t.Fatalf("err=%v order=%s", err, kds(sim))
	}
	sim = &fakeSim{}
	err = NewExecutor(sim, nil, 1).Execute(context.Background(), sc("p", runS("x")))
	if err == nil {
		t.Fatal("no resolver must fail, not panic")
	}
}

func TestRunScript_ProgressStaysOneRun(t *testing.T) {
	sim := &fakeSim{}
	ex := NewExecutor(sim, nil, 1)
	p := &Progress{}
	ex.SetProgress(p)
	root := sc("p", mk("a"), runS("c"), mk("z"))
	if err := ex.ExecuteWith(context.Background(), root, resolverOf(root, sc("c", mk("x"), mk("y")))); err != nil {
		t.Fatal(err)
	}
	if v := p.View(time.Now()); v.Running || v.Fraction != 1 {
		t.Fatalf("view=%+v", v)
	}
	if p.done.Load() > p.total.Load() {
		t.Fatalf("done %d exceeds total %d", p.done.Load(), p.total.Load())
	}
}

func repeatedDAG(depth, fanout int) []model.Script {
	var all []model.Script
	for i := 0; i < depth; i++ {
		id := fmt.Sprintf("n%d", i)
		var acts []model.Action
		for k := 0; k < fanout && i+1 < depth; k++ {
			acts = append(acts, runS(fmt.Sprintf("n%d", i+1)))
		}
		if i+1 == depth {
			acts = []model.Action{mk("leaf")}
		}
		all = append(all, sc(id, acts...))
	}
	return all
}

func TestRunScript_ProgressPlanningIsLinearOnARepeatedReferenceDAG(t *testing.T) {
	all := repeatedDAG(12, 10) // 10^11 expansions if every reference were re-planned
	sim := &fakeSim{}
	ex := NewExecutor(sim, nil, 1)
	p := &Progress{}
	ex.SetProgress(p)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Stop issued at the very start
	done := make(chan error, 1)
	start := time.Now()
	go func() { done <- ex.ExecuteWith(ctx, all[0], resolverOf(all...)) }()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("err=%v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("planning did not finish: progress weights are not memoised")
	}
	if time.Since(start) > time.Second || sim.count("unlockall") != 1 {
		t.Fatalf("took %v, unlockall=%d", time.Since(start), sim.count("unlockall"))
	}
}

func TestRunScript_PlanningMemoKeepsCycleFiniteAndErrorAtRuntime(t *testing.T) {
	sim := &fakeSim{}
	ex := NewExecutor(sim, nil, 1)
	ex.SetProgress(&Progress{})
	root := sc("a", mk("1"), runS("b"))
	err := ex.ExecuteWith(context.Background(), root, resolverOf(root, sc("b", runS("c"), runS("c")), sc("c", runS("b"))))
	if err == nil || !strings.Contains(err.Error(), "script cycle") {
		t.Fatalf("err=%v", err)
	}
}
