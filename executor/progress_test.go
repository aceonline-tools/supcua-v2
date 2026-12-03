package executor

import (
	"context"
	"testing"
	"time"

	"github.com/yanmad27/supcua-v2/model"
)

func TestPlanWeightExpandsLoops(t *testing.T) {
	ex := NewExecutor(&fakeSim{}, nil, 10)
	click := act(model.ActionMouseLeftClick)
	delay := model.Action{Type: model.ActionDelay, DelayMs: 500}
	cases := []struct {
		name  string
		list  []model.Action
		want  int64
		indet bool
	}{
		{"empty", nil, 0, false},
		{"leaves", []model.Action{click, click}, 2 * instantWeight, false},
		{"delay weighs its milliseconds", []model.Action{click, delay}, instantWeight + 500, false},
		{"zero delay still weighs", []model.Action{{Type: model.ActionDelay}}, delayMinWeight, false},
		{"nested loop body x count", []model.Action{{Type: model.ActionLoop, LoopCount: 3, Actions: []model.Action{click, delay}}}, 3 * (instantWeight + 500), false},
		{"loop in loop", []model.Action{{Type: model.ActionLoop, LoopCount: 2, Actions: []model.Action{{Type: model.ActionLoop, LoopCount: 5, Actions: []model.Action{click}}}}}, 10 * instantWeight, false},
		{"flat loop/loop_end", []model.Action{click, {Type: model.ActionLoop, LoopCount: 4}, click, {Type: "loop_end"}, click}, 2*instantWeight + 4*instantWeight, false},
		{"flat nested", []model.Action{{Type: model.ActionLoop, LoopCount: 2}, {Type: model.ActionLoop, LoopCount: 3}, click, {Type: "loop_end"}, {Type: "loop_end"}}, 6 * instantWeight, false},
		{"inner infinite loop counts once and is indeterminate", []model.Action{click, {Type: model.ActionLoop, LoopCount: 0, Actions: []model.Action{click}}}, 2 * instantWeight, true},
		{"if_image reserves the heavier branch", []model.Action{{Type: model.ActionIfImage, ThenActions: []model.Action{click}, ElseActions: []model.Action{click, click, click}}}, imageWeight + 3*instantWeight, false},
		{"key_press = holds plus gaps", []model.Action{{Type: model.ActionKeyPress, Keys: []model.KeyStroke{{Key: "a"}, {Key: "b"}}}}, 2*10 + int64(model.DefaultKeyDelayMs), false},
		{"huge nesting saturates instead of overflowing", []model.Action{{Type: model.ActionLoop, LoopCount: 1 << 30, Actions: []model.Action{{Type: model.ActionLoop, LoopCount: 1 << 30, Actions: []model.Action{{Type: model.ActionLoop, LoopCount: 1 << 30, Actions: []model.Action{click}}}}}}}, maxWeight, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, indet := ex.planWeight(c.list)
			if got != c.want || indet != c.indet {
				t.Fatalf("planWeight = %d,%v want %d,%v", got, indet, c.want, c.indet)
			}
		})
	}
}

func TestProgressReachesOneOnce(t *testing.T) {
	ex := NewExecutor(&fakeSim{}, nil, 10)
	p := &Progress{}
	ex.SetProgress(p)
	if v := p.View(time.Now()); v.Running {
		t.Fatal("idle executor reports running")
	}
	loop := model.Action{Type: model.ActionLoop, LoopCount: 4, Actions: []model.Action{act(model.ActionMouseLeftClick), act(model.ActionMouseLeftClick)}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = ex.Execute(context.Background(), once(act(model.ActionMouseMove), loop))
	}()
	<-done
	if v := p.View(time.Now()); v.Running || v.Fraction != 1 || v.Pass == 0 {
		t.Fatalf("a finished script must report not running with its completed pass at 100%%: %+v", v)
	}
	if got, want := p.done.Load(), p.total.Load(); got != want || want != 9*instantWeight {
		t.Fatalf("done=%d total=%d, want both %d (1 move + 4x2 clicks)", got, want, 9*instantWeight)
	}
}

func TestProgressNeverExceedsTotalAndIsMonotonic(t *testing.T) {
	ex := NewExecutor(&fakeSim{}, nil, 10)
	p := &Progress{}
	ex.SetProgress(p)
	var list []model.Action
	for i := 0; i < 50; i++ {
		list = append(list, act(model.ActionMouseLeftClick), model.Action{Type: model.ActionDelay, DelayMs: 1})
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan struct{})
	go func() { defer close(finished); _ = ex.Execute(ctx, once(list...)) }()
	prev := 0.0
	for {
		v := p.View(time.Now())
		if !v.Running {
			select {
			case <-finished:
				return
			default:
				continue
			}
		}
		if v.Fraction < 0 || v.Fraction > 1 {
			t.Fatalf("fraction out of range: %v", v.Fraction)
		}
		if v.Fraction+0.05 < prev { // a reader may briefly miss a wait that just completed; never a real step back
			t.Fatalf("progress stepped back %v -> %v", prev, v.Fraction)
		}
		prev = max(prev, v.Fraction)
		select {
		case <-finished:
			return
		default:
		}
	}
}

func TestProgressAdvancesDuringADelay(t *testing.T) {
	ex := NewExecutor(&fakeSim{}, nil, 10)
	p := &Progress{}
	ex.SetProgress(p)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_ = ex.Execute(context.Background(), once(model.Action{Type: model.ActionDelay, DelayMs: 400}))
	}()
	time.Sleep(200 * time.Millisecond)
	f := p.View(time.Now()).Fraction
	<-finished
	if f < 0.2 || f > 0.9 {
		t.Fatalf("fraction mid-delay = %.2f, want roughly 0.5 (waits contribute as they elapse)", f)
	}
}

func TestInfiniteRunModeRestartsEachPass(t *testing.T) {
	ex := NewExecutor(&fakeSim{}, nil, 10)
	p := &Progress{}
	ex.SetProgress(p)
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_ = ex.Execute(ctx, model.Script{RunMode: model.RunModeInfinite, Actions: []model.Action{act(model.ActionMouseLeftClick), {Type: model.ActionDelay, DelayMs: 20}}})
	}()
	start := p.pass.Load()
	deadline := time.After(3 * time.Second)
	for p.pass.Load() < start+3 {
		select {
		case <-deadline:
			cancel()
			t.Fatal("pass counter did not advance")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	if p.done.Load() > p.total.Load() {
		t.Fatalf("done %d exceeds one pass total %d", p.done.Load(), p.total.Load())
	}
	cancel()
	<-finished
}

func TestNilProgressIsANoOp(t *testing.T) {
	ex := NewExecutor(&fakeSim{}, nil, 10)
	if err := ex.Execute(context.Background(), once(act(model.ActionMouseLeftClick), model.Action{Type: model.ActionDelay, DelayMs: 1})); err != nil {
		t.Fatal(err)
	}
	var p *Progress
	if p.View(time.Now()).Running {
		t.Fatal("nil progress running")
	}
}

func BenchmarkRunLeafWithProgress(b *testing.B) {
	for _, withProgress := range []bool{false, true} {
		name := "off"
		if withProgress {
			name = "on"
		}
		b.Run(name, func(b *testing.B) {
			ex := NewExecutor(&fakeSim{}, nil, 10)
			if withProgress {
				ex.SetProgress(&Progress{})
				ex.progress.begin(1<<40, false)
			}
			a := act(model.ActionMouseStorePos)
			ctx := context.Background()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = ex.runLeaf(ctx, a, &a)
			}
		})
	}
}

func TestCancelledPassKeepsItsFraction(t *testing.T) {
	ex := NewExecutor(&fakeSim{}, nil, 10)
	p := &Progress{}
	ex.SetProgress(p)
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		_ = ex.Execute(ctx, once(act(model.ActionMouseLeftClick), model.Action{Type: model.ActionDelay, DelayMs: 5000}))
	}()
	time.Sleep(100 * time.Millisecond)
	cancel()
	<-finished
	v := p.View(time.Now())
	if v.Running || v.Fraction >= 1 || v.Pass == 0 {
		t.Fatalf("a cancelled pass must not claim 100%%: %+v", v)
	}
	// the interrupted 5 s delay had run ~100 ms; View itself must keep that credit, not fall back to the click
	if floor := float64(instantWeight+60) / float64(instantWeight+5000); v.Fraction < floor {
		t.Fatalf("View lost the interrupted delay's elapsed credit: %.4f < %.4f", v.Fraction, floor)
	}
	if v2 := p.View(time.Now().Add(time.Second)); v2.Fraction != v.Fraction {
		t.Fatalf("a finished pass must be frozen: %.4f then %.4f", v.Fraction, v2.Fraction)
	}
}

func ifScript(n int) model.Script {
	branch := []model.Action{act(model.ActionMouseLeftClick), act(model.ActionMouseLeftClick), act(model.ActionMouseLeftClick)}
	var acts []model.Action
	for i := 0; i < n; i++ {
		acts = append(acts, model.Action{Type: model.ActionIfImage, Image: "x", ThenActions: branch, ElseActions: branch})
	}
	return once(acts...)
}

func TestIfImageWeightsAreComputedOncePerRun(t *testing.T) {
	ex := NewExecutor(&fakeSim{}, &fakeDetector{foundAfter: -1}, 10)
	p := &Progress{}
	ex.SetProgress(p)
	if err := ex.Execute(context.Background(), ifScript(5)); err != nil {
		t.Fatal(err)
	}
	if len(ex.ifWeights) != 5 {
		t.Fatalf("cached %d if weights, want 5", len(ex.ifWeights))
	}
	if p.done.Load() != p.total.Load() {
		t.Fatalf("done %d total %d", p.done.Load(), p.total.Load())
	}
}

func BenchmarkConditionalHeavyScript(b *testing.B) {
	for _, withProgress := range []bool{false, true} {
		name := "off"
		if withProgress {
			name = "on"
		}
		b.Run(name, func(b *testing.B) {
			ex := NewExecutor(&fakeSim{}, &fakeDetector{foundAfter: -1}, 0)
			if withProgress {
				ex.SetProgress(&Progress{})
			}
			sc := ifScript(200)
			ctx := context.Background()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = ex.Execute(ctx, sc)
			}
		})
	}
}
