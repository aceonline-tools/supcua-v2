package hotkey_test

// The keyboard hook does not see events (another program's hook in front, an elevated window, a removed
// hook) during a run started by Ctrl+W. Model and limits: comboclaim_test.go.

import (
	"fmt"
	"testing"

	"github.com/yanmad27/supcua-v2/executor"
	"github.com/yanmad27/supcua-v2/model"
)

// wAlone checks that Ctrl is up and that W alone starts nothing, then that a new Ctrl+W starts once.
func (k *wkbd) wAlone(what string) {
	k.t.Helper()
	if m := k.downMods(); len(m) != 0 {
		k.t.Errorf("%s: %v left down", what, m)
	}
	k.listen()
	before := len(k.fires)
	k.user(w, -w)
	k.listen()
	if n := len(k.fires) - before; n != 0 {
		k.t.Errorf("%s: W alone started the script", what)
	}
	before = len(k.fires)
	k.user(ctrl, w, -w)
	k.listen()
	k.user(-ctrl)
	if n := len(k.fires) - before; n != 1 {
		k.t.Errorf("%s: a new Ctrl+W fired %d times", what, n)
	}
}

// The field report: the press came through WM_HOTKEY, and the release falls at any point of the run.
func TestBlindHook_ReleasedAtEveryPointThenWAlone(t *testing.T) {
	for name, actions := range stuckScripts {
		for _, stop := range []bool{false, true} {
			for _, back := range []bool{false, true} { // the hook sees again after the run
				t.Run(fmt.Sprintf("%s/stop=%v/back=%v", name, stop, back), func(t *testing.T) {
					for at, n := 0, 1; at < n; at++ {
						k, points := runWOn(t, true, executor.ModCtrl, actions, func(k *wkbd, i int, cancel func()) {
							if i == at {
								k.user(-ctrl, -w)
								if stop {
									cancel()
								}
							}
						})
						if n = points; at >= points {
							break
						}
						k.blind = !back
						k.wAlone(fmt.Sprintf("released at point %d of %d", at, points))
					}
				})
			}
		}
	}
}

// The hook is blind from one point to another, for every such span with the release inside it. Left out: a
// span in which none of our events was hidden. The hook then saw everything except the user's release,
// which nothing can tell from a user who still holds the key.
func TestBlindHook_MidRunAndBack(t *testing.T) {
	for name, actions := range stuckScripts {
		t.Run(name, func(t *testing.T) {
			tried, left := 0, 0
			for from, n := 0, 1; from < n; from++ {
				for up := from; up < n; up++ {
					for _, span := range []int{1, 2, 3, 5, 8, 1000} {
						to, hidden := up+span, 0
						k, points := runW(t, actions, func(k *wkbd, i int, _ func()) {
							if i == from {
								k.blind, k.hidden = true, 0
							}
							if i == up {
								k.user(-ctrl, -w)
							}
							if i == to {
								k.blind, hidden = false, k.hidden
							}
						})
						n = points
						if up >= points {
							break
						}
						if to >= points {
							hidden = k.hidden
							k.blind = false
						}
						if hidden == 0 && to < points {
							left++
							continue
						}
						tried++
						k.wAlone(fmt.Sprintf("blind %d-%d, released at %d of %d", from, to, up, points))
						if t.Failed() {
							return
						}
					}
				}
			}
			t.Logf("%d spans, %d left out", tried, left)
		})
	}
}

// Ctrl is down only because the script pressed it; the user taps W, at every point, with a listener that
// reads at once or only at the end. Also in a run with no trigger modifiers.
func TestBlindHook_ScriptsOwnCtrlIsNotTheUsers(t *testing.T) {
	actions := []model.Action{{Type: model.ActionMouseLeftClick}, {Type: model.ActionKeyDown, Key: "ctrl"}, press("a"), {Type: model.ActionKeyUp, Key: "ctrl"}, press("b", "ctrl"), {Type: model.ActionKeyDown, Key: "ctrl"}}
	for _, mask := range []executor.ModMask{0, executor.ModCtrl} {
		for _, late := range []bool{false, true} {
			posted := 0
			for at, n := 0, 1; at < n; at++ {
				k, points := runWOn(t, true, mask, actions, func(k *wkbd, i int, _ func()) {
					if i == 0 {
						k.user(-ctrl, -w)
					}
					if i == at {
						k.user(w, -w)
						posted += len(k.wm)
						if !late {
							k.listen()
						}
					}
				})
				n = points
				k.want(fmt.Sprintf("mask %d, late=%v, W at %d of %d", mask, late, at, points), 1)
				k.wAlone(fmt.Sprintf("mask %d, W at %d of %d", mask, at, points))
			}
			if posted == 0 {
				t.Fatal("no W met the script's Ctrl: this proves nothing")
			}
		}
	}
}

// Still held at the end of a blind run: Ctrl is up, so the next combo needs a new Ctrl press, and works.
func TestBlindHook_EveryFreshPressFiresOnce(t *testing.T) {
	for name, actions := range stuckScripts {
		k, _ := runWOn(t, true, executor.ModCtrl, actions, func(*wkbd, int, func()) {})
		if k.isDown(ctrl) {
			t.Fatalf("%s: Ctrl was put back without proof", name)
		}
		k.user(-w, -ctrl)
		for i := 0; i < 3; i++ {
			k.wAlone(name)
		}
	}
}

// A removed hook is replaced by the press it missed, before the run: then nothing is lost.
func TestBlindHook_ReplacedHookKeepsTheHold(t *testing.T) {
	k := newWkbd(t, wcombo{1, kW, []string{"ctrl"}})
	k.dead = true
	k.user(ctrl, w)
	k.want("backup", 1)
	k.script(-ctrl, 0x41)
	if held, known := k.m.ModifierHeldSince(ctrl, k.m.InjectedSeen()); !held || !known {
		t.Fatal("the new hook reports our events, and Ctrl was read down after it went in")
	}
}
