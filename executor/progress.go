package executor

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/yanmad27/supcua-v2/model"
)

// Progress weights are nominal milliseconds. A pass is the sum of its actions' weights; the
// executor adds an action's weight when it completes (one atomic add), and a delay contributes as it
// elapses, so a script dominated by long waits advances smoothly instead of jumping at the end.
const (
	instantWeight  = 20  // click, move, key down/up, lock...
	imageWeight    = 100 // one image check (wait_for_image usually finds on the first poll)
	maxWeight      = int64(1) << 50
	minPassWeight  = 1
	delayMinWeight = 1
)

// Progress is the executor's published progress of the current pass. All fields are atomics: the
// executor only stores, the overlay reads on its own timer, nothing here takes a lock.
type Progress struct {
	total         atomic.Int64
	done          atomic.Int64
	waitStartNs   atomic.Int64
	waitWeight    atomic.Int64
	pass          atomic.Int64
	indeterminate atomic.Bool
	running       atomic.Bool
}

// ProgressView is a consistent-enough read of Progress for drawing.
type ProgressView struct {
	Running       bool
	Indeterminate bool
	Pass          int64
	Fraction      float64
}

// View reads the progress at now. The fraction counts the weight of completed actions plus the
// elapsed part of the current delay, clamped to 0..1.
func (p *Progress) View(now time.Time) ProgressView {
	if p == nil {
		return ProgressView{}
	}
	v := ProgressView{Running: p.running.Load(), Indeterminate: p.indeterminate.Load(), Pass: p.pass.Load()}
	total := p.total.Load()
	if total <= 0 {
		return v
	}
	done := p.done.Load()
	if start := p.waitStartNs.Load(); start != 0 {
		elapsed := (now.UnixNano() - start) / int64(time.Millisecond)
		done += min(max(elapsed, 0), p.waitWeight.Load())
	}
	v.Fraction = min(max(float64(done)/float64(total), 0), 1)
	return v
}

func (p *Progress) begin(total int64, indeterminate bool) {
	if p == nil {
		return
	}
	p.indeterminate.Store(indeterminate)
	p.restart(total)
	p.running.Store(true)
}

func (p *Progress) restart(total int64) {
	if p == nil {
		return
	}
	p.total.Store(max(total, minPassWeight))
	p.done.Store(0)
	p.waitStartNs.Store(0)
	p.pass.Add(1)
}

// end stops the pass. The pass and fraction stay readable (the controller keeps the running slot
// for a moment after Execute returns); success credits the whole pass so the last frame is 100%,
// a cancelled or failed pass keeps where it stopped.
func (p *Progress) end(success bool) {
	if p != nil {
		p.waitStartNs.Store(0)
		if success {
			p.done.Store(p.total.Load())
		}
		p.running.Store(false)
	}
}

func (p *Progress) add(w int64) {
	if p != nil && w > 0 {
		p.done.Add(w)
	}
}

func (p *Progress) beginWait(w int64) {
	if p != nil {
		p.waitWeight.Store(w)
		p.waitStartNs.Store(time.Now().UnixNano())
	}
}

// endWait clears the wait and returns how long it ran, so a cancelled delay can keep its elapsed credit.
// It clears before the caller adds any weight: a reader may briefly see neither (the
// overlay holds the value monotonic within a pass) but never both.
func (p *Progress) endWait() (elapsedMs int64) {
	if p == nil {
		return 0
	}
	if start := p.waitStartNs.Swap(0); start != 0 {
		elapsedMs = max((time.Now().UnixNano()-start)/int64(time.Millisecond), 0)
	}
	return elapsedMs
}

func satAdd(a, b int64) int64 { return min(a+b, maxWeight) }

func satMul(a int64, n int) int64 {
	if n <= 0 || a <= 0 {
		return 0
	}
	if a > maxWeight/int64(n) {
		return maxWeight
	}
	return a * int64(n)
}

// leafWeight is the weight of one non-container action.
func (scriptExecutor *Executor) leafWeight(a model.Action) int64 {
	switch a.Type {
	case model.ActionDelay:
		return max(int64(a.DelayMs), delayMinWeight)
	case model.ActionKeyPress:
		n := int64(len(a.Sequence()))
		if n == 0 {
			return instantWeight
		}
		hold := int64(scriptExecutor.keyPressDurationMs)
		gap := int64(min(max(a.KeyDelay(), 0), model.MaxKeyDelayMs))
		return max(n*hold+(n-1)*gap, instantWeight)
	case model.ActionWaitForImage:
		return imageWeight
	default:
		return instantWeight
	}
}

// planWeight is the weight of actionList for one pass, loops expanded; it mirrors executeActions
// (nested loops, the flat loop/loop_end form, an infinite inner loop counted once and flagged
// indeterminate, if_image reserving its heavier branch).
func (scriptExecutor *Executor) planWeight(actionList []model.Action) (total int64, indeterminate bool) {
	for i := 0; i < len(actionList); {
		a := actionList[i]
		switch {
		case a.Type == "loop_end":
			i++
		case a.Type == model.ActionLoop && len(a.Actions) > 0:
			body, ind := scriptExecutor.planWeight(a.Actions)
			total, indeterminate = satAdd(total, satMul(body, max(a.LoopCount, 1))), indeterminate || ind || a.LoopCount == 0
			i++
		case a.Type == model.ActionLoop:
			depth, j := 1, i+1
			for j < len(actionList) && depth > 0 {
				if actionList[j].Type == model.ActionLoop {
					depth++
				} else if actionList[j].Type == "loop_end" {
					depth--
				}
				j++
			}
			bodyEnd := j - 1
			if depth > 0 {
				bodyEnd = j
			}
			body, ind := scriptExecutor.planWeight(actionList[i+1 : bodyEnd])
			total, indeterminate = satAdd(total, satMul(body, max(a.LoopCount, 1))), indeterminate || ind || a.LoopCount == 0
			i = j
		case a.Type == model.ActionIfImage:
			th, i1 := scriptExecutor.planWeight(a.ThenActions)
			el, i2 := scriptExecutor.planWeight(a.ElseActions)
			w := satAdd(imageWeight, max(th, el))
			if scriptExecutor.ifWeights != nil {
				scriptExecutor.ifWeights[&actionList[i]] = w
			}
			total, indeterminate = satAdd(total, w), indeterminate || i1 || i2
			i++
		case a.Type == model.ActionRunScript:
			w, ind := scriptExecutor.runScriptWeight(a.ScriptID)
			total, indeterminate = satAdd(total, w), indeterminate || ind
			i++
		default:
			total = satAdd(total, scriptExecutor.leafWeight(a))
			i++
		}
	}
	return total, indeterminate
}

// runScriptWeight is the weight of one nested pass of the referenced script, memoised per script ID for
// the run so planning is linear in scripts plus actions however often a script is referenced. A target
// that cannot be resolved or is already being planned (a cycle) weighs one instant step: the run fails
// there anyway. Weights saturate (satAdd/satMul), so they cannot overflow.
func (scriptExecutor *Executor) runScriptWeight(id string) (int64, bool) {
	if m, ok := scriptExecutor.weights[id]; ok {
		return m.weight, m.indeterminate
	}
	target, ok := model.Script{}, false
	if scriptExecutor.resolveScript != nil {
		target, ok = scriptExecutor.resolveScript(id)
	}
	if !ok || scriptExecutor.planning[id] {
		return instantWeight, false
	}
	if scriptExecutor.planning == nil {
		scriptExecutor.planning = map[string]bool{}
	}
	if scriptExecutor.weights == nil {
		scriptExecutor.weights = map[string]weightMemo{}
	}
	scriptExecutor.planning[id] = true
	w, ind := scriptExecutor.planWeight(target.Actions)
	delete(scriptExecutor.planning, id)
	w = max(w, instantWeight)
	scriptExecutor.weights[id] = weightMemo{w, ind}
	return w, ind
}

type weightMemo struct {
	weight        int64
	indeterminate bool
}

// ifWeight returns the reserved weight of the if_image action at a (cached by planWeight).
func (scriptExecutor *Executor) ifWeight(a *model.Action) int64 {
	if w, ok := scriptExecutor.ifWeights[a]; ok {
		return w
	}
	th, _ := scriptExecutor.planWeight(a.ThenActions)
	el, _ := scriptExecutor.planWeight(a.ElseActions)
	w := satAdd(imageWeight, max(th, el))
	if scriptExecutor.ifWeights != nil {
		scriptExecutor.ifWeights[a] = w
	}
	return w
}

// SetProgress attaches the counters the overlay reads; nil (the default) disables publishing.
func (scriptExecutor *Executor) SetProgress(p *Progress) { scriptExecutor.progress = p }

// Progress returns the attached counters (nil when none).
func (scriptExecutor *Executor) Progress() *Progress { return scriptExecutor.progress }

// runLeaf executes one non-loop action and publishes its progress. The only added work per action
// is one atomic add (plus two atomic stores around a delay).
func (scriptExecutor *Executor) runLeaf(ctx context.Context, a model.Action, at *model.Action) error {
	p := scriptExecutor.progress
	if p == nil {
		return scriptExecutor.executeOneAction(ctx, a)
	}
	if a.Type == model.ActionRunScript {
		// The parent row owns the nested script's whole weight: nested leaves add their own as they
		// run, and the remainder (or nothing) is reconciled once the row finishes.
		w, _ := scriptExecutor.runScriptWeight(a.ScriptID)
		before := p.done.Load()
		err := scriptExecutor.executeOneAction(ctx, a)
		if err == nil {
			p.add(w - (p.done.Load() - before))
		}
		return err
	}
	if a.Type == model.ActionIfImage {
		before := p.done.Load()
		err := scriptExecutor.executeOneAction(ctx, a)
		if err == nil {
			p.add(scriptExecutor.ifWeight(at) - (p.done.Load() - before))
		}
		return err
	}
	w := scriptExecutor.leafWeight(a)
	if a.Type == model.ActionDelay {
		p.beginWait(w)
		err := scriptExecutor.executeOneAction(ctx, a)
		elapsed := p.endWait()
		if err == nil {
			p.add(w)
		} else {
			p.add(min(elapsed, w)) // freeze what the interrupted delay had already contributed
		}
		return err
	}
	err := scriptExecutor.executeOneAction(ctx, a)
	if err == nil {
		p.add(w)
	}
	return err
}
