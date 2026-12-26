//go:build windows

package hotkeycombo

import (
	"runtime"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/yanmad27/supcua-v2/executor"
	"github.com/yanmad27/supcua-v2/model"
)

// One trigger per physical press for modifier+key hotkeys in toggle mode (the router's mapping:
// ToggleScriptFromHotkey). The test keys are injected without the app's marker, so the hook counts
// them as the user's; scripts type through the real simulator, whose events carry the marker.
// Limit: the typematic repeat is simulated by injected key-downs sent after the script's key-up.

const vkS = 0x53

type toggleRig struct {
	*rig
	calls map[string]*atomic.Int32
	// onFire runs before the script starts, after the engine replaced a hook that missed the press.
	onFire func()
}

func newToggleRig(t *testing.T, rcv *receiver, scripts ...model.Script) *toggleRig {
	t.Helper()
	g := &toggleRig{rig: newRig(t, rcv), calls: map[string]*atomic.Int32{}}
	g.scripts = scripts
	for _, s := range scripts {
		s := s
		n := &atomic.Int32{}
		g.calls[s.ID] = n
		if _, err := g.m.Register(*s.ToggleHotkey, func(_ int, epoch uint64) {
			n.Add(1)
			if g.onFire != nil {
				g.onFire()
			}
			g.c.ToggleScriptFromHotkey(s, epoch)
		}); err != nil {
			t.Fatalf("Register toggle %+v: %v", *s.ToggleHotkey, err)
		}
	}
	return g
}

func toggleScript(id, trigger string, typed ...string) model.Script {
	s := model.Script{ID: id, Name: id, Enabled: true, RunMode: model.RunModeOnce, HotkeyMode: model.HotkeyModeToggle,
		ToggleHotkey: &model.Hotkey{Modifiers: []string{"ctrl"}, Key: trigger}}
	for _, k := range typed {
		s.Actions = append(s.Actions, model.Action{Type: model.ActionKeyPress, Key: k})
	}
	return s
}

func charCount(r *receiver, c rune) int {
	n := 0
	for _, got := range r.chars() {
		if got == uintptr(c) {
			n++
		}
	}
	return n
}

// Ctrl+R's script types `r` itself while the user keeps R down with realistic typematic repeats,
// starting inside the keyboard repeat delay and continuing for 2 s. The hook sees only a down while
// down: one trigger. Then a real up and a new down fires again.
func TestOwnTriggerKeyHeldWithRepeatsFiresOnce(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	g := newToggleRig(t, rcv, toggleScript("r", "r", "r"))
	sendKeys(dn(vkLCtrl), dn(vkR))
	eventually(t, "the script typed its r while R is held", 3*time.Second, func() bool { return charCount(rcv, 'r') >= 1 })
	time.Sleep(400 * time.Millisecond)
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(18 * time.Millisecond) {
		sendKeys(dn(vkR)) // repeats, one every ~33 ms (15 ms inside sendKeys)
	}
	always(t, "no second trigger from the held key", 400*time.Millisecond, func() bool {
		return g.calls["r"].Load() == 1 && charCount(rcv, 'r') == 1
	})
	sendKeys(up(vkR))
	sendKeys(dn(vkR))
	eventually(t, "a new press after the release triggers again", 3*time.Second, func() bool { return g.calls["r"].Load() == 2 })
	sendKeys(up(vkR), up(vkLCtrl))
	assertNoModifierStuck(t)
}

// Ctrl+R and Ctrl+Shift+R both bound: one press fires exactly one of them, and Shift added later
// does not fire the held R.
func TestCtrlRAndCtrlShiftRFireOneEach(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	b := toggleScript("b", "r", "b")
	b.ToggleHotkey.Modifiers = []string{"ctrl", "shift"}
	g := newToggleRig(t, rcv, toggleScript("a", "r", "a"), b)
	sendKeys(dn(vkLCtrl), dn(vkR), up(vkR))
	eventually(t, "Ctrl+R ran a", 3*time.Second, func() bool { return charCount(rcv, 'a') == 1 })
	eventually(t, "idle", 3*time.Second, func() bool { return idle(g.rig) })
	sendKeys(dn(vkLShift), dn(vkR), up(vkR))
	eventually(t, "Ctrl+Shift+R ran b", 3*time.Second, func() bool { return charCount(rcv, 'b') == 1 })
	eventually(t, "idle", 3*time.Second, func() bool { return idle(g.rig) })
	always(t, "one trigger each", 400*time.Millisecond, func() bool {
		return g.calls["a"].Load() == 1 && g.calls["b"].Load() == 1 && charCount(rcv, 'a') == 1
	})
	sendKeys(up(vkLShift), dn(vkR), dn(vkLShift)) // Ctrl+R again; Shift added after the key fires nothing more
	eventually(t, "the second Ctrl+R", 3*time.Second, func() bool { return g.calls["a"].Load() == 2 })
	always(t, "a modifier added later fires nothing", 400*time.Millisecond, func() bool { return g.calls["a"].Load() == 2 && g.calls["b"].Load() == 1 })
	sendKeys(up(vkR), up(vkLShift), up(vkLCtrl))
	assertNoModifierStuck(t)
}

// A combo run typing another combo's key: its Ctrl is lifted, so `t` does not start Ctrl+T. A
// script that sends Ctrl+T itself starts it, once, as in v1.19.1.
func TestScriptSendingAnotherComboStartsIt(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	sends := toggleScript("s", "s")
	sends.Actions = []model.Action{{Type: model.ActionKeyPress, Keys: []model.KeyStroke{{Key: "t", Mods: []string{"ctrl"}}}}}
	g := newToggleRig(t, rcv, toggleScript("r", "r", "t", "t"), sends, toggleScript("t", "t", "b"))
	sendKeys(dn(vkLCtrl), dn(vkR), up(vkR))
	eventually(t, "r's script typed both t", 3*time.Second, func() bool { return charCount(rcv, 't') >= 2 })
	eventually(t, "idle", 3*time.Second, func() bool { return idle(g.rig) })
	always(t, "a typed t never fires Ctrl+T", 400*time.Millisecond, func() bool { return g.calls["t"].Load() == 0 && charCount(rcv, 'b') == 0 })
	sendKeys(dn(vkS), up(vkS))
	eventually(t, "the script's Ctrl+T started t's script once", 3*time.Second, func() bool { return charCount(rcv, 'b') == 1 })
	always(t, "exactly once", 400*time.Millisecond, func() bool { return g.calls["t"].Load() == 1 && charCount(rcv, 'b') == 1 })
	sendKeys(up(vkLCtrl))
	assertNoModifierStuck(t)
}

// The hotkey's key never reaches the receiver: RegisterHotKey stays registered for every combo, and
// the hook only observes.
func TestComboKeyDoesNotReachReceiver(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	g := newToggleRig(t, rcv, toggleScript("r", "r", "a"))
	sendKeys(dn(vkLCtrl), dn(vkR), up(vkR))
	eventually(t, "ran", 3*time.Second, func() bool { return charCount(rcv, 'a') == 1 })
	eventually(t, "idle", 3*time.Second, func() bool { return idle(g.rig) })
	if n := len(rcv.keyDowns(vkR)); n != 0 {
		t.Fatalf("the receiver saw %d key-downs of R: the combo key must be consumed", n)
	}
	sendKeys(up(vkLCtrl))
	assertNoModifierStuck(t)
}

// A toggle press in the post-run pause queues the script (it used to stop it and clear the queue).
func TestTogglePressInPauseQueues(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	g := newToggleRig(t, rcv, toggleScript("r", "r", "a"))
	g.c.SetInterScriptDelay(func() time.Duration { return 800 * time.Millisecond })
	sendKeys(dn(vkLCtrl), dn(vkR), up(vkR))
	eventually(t, "first run typed a", 3*time.Second, func() bool { return charCount(rcv, 'a') == 1 })
	sendKeys(dn(vkR), up(vkR)) // inside the pause
	always(t, "the pause is respected: no second run yet, nothing stopped", 400*time.Millisecond, func() bool {
		return charCount(rcv, 'a') == 1 && g.c.GetQueueLength() == 1
	})
	eventually(t, "the queued press ran after the pause", 4*time.Second, func() bool { return charCount(rcv, 'a') == 2 })
	sendKeys(up(vkLCtrl))
	assertNoModifierStuck(t)
}

// ---- a second low-level hook, called before the app's because it is newer ----

const vkW = 0x57

var (
	pSetWindowsHookEx    = user32.NewProc("SetWindowsHookExW")
	pUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	pCallNextHookEx      = user32.NewProc("CallNextHookEx")
	pPostThreadMessage   = user32.NewProc("PostThreadMessageW")
	pGetCurrentThreadID  = kernel32.NewProc("GetCurrentThreadId")

	frontBlind atomic.Bool                                      // older hooks see nothing; Windows still gets the key
	frontOnKey atomic.Pointer[func(vk uint32, down, ours bool)] // runs before the event reaches older hooks
	frontCB    = syscall.NewCallback(func(nCode int, wParam, lParam uintptr) uintptr {
		if nCode >= 0 {
			if f := frontOnKey.Load(); f != nil {
				k := *(**struct {
					vk, scan, flags, time uint32
					extra                 uintptr
				})(unsafe.Pointer(&lParam))
				(*f)(k.vk, wParam == 0x100 || wParam == 0x104, k.extra == executor.InjectMarker)
			}
			if frontBlind.Load() {
				return 0
			}
		}
		r, _, _ := pCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
		return r
	})
)

// frontHook installs the hook in front of every installed one and returns its removal (idempotent use:
// call it once).
func frontHook(t *testing.T) (remove func()) {
	t.Helper()
	type res struct{ h, tid uintptr }
	ready, done := make(chan res, 1), make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		h, _, _ := pSetWindowsHookEx.Call(13, frontCB, 0, 0)
		tid, _, _ := pGetCurrentThreadID.Call()
		ready <- res{h, tid}
		if h == 0 {
			return
		}
		var m msgStruct
		for {
			if r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
				break
			}
		}
		pUnhookWindowsHookEx.Call(h)
	}()
	r := <-ready
	if r.h == 0 {
		t.Fatal("SetWindowsHookEx failed")
	}
	return func() {
		pPostThreadMessage.Call(r.tid, 0x0012, 0, 0)
		<-done
	}
}

// The backup path without an elevated window: a hook in front hides every key from the app's hook. The
// combo still fires once per press, and the missed press puts the app's hook back in front.
func TestComboFiresOnceWhenHookIsBlindThenRecovers(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	g := newToggleRig(t, rcv, toggleScript("r", "r", "r"))
	frontBlind.Store(true)
	defer frontBlind.Store(false)
	defer frontHook(t)()
	fires := func() int32 { return g.calls["r"].Load() }
	sendKeys(dn(vkLCtrl), dn(vkR))
	eventually(t, "a press the hook cannot see fires and types r", 3*time.Second, func() bool { return fires() == 1 && charCount(rcv, 'r') == 1 })
	eventually(t, "idle", 3*time.Second, func() bool { return idle(g.rig) })
	// The script's r cleared MOD_NOREPEAT's memory, so a repeat posts WM_HOTKEY again. Only a hook that sees
	// the repeats keeps this at one trigger, so this also proves the recovery.
	for i := 0; i < 30; i++ {
		sendKeys(dn(vkR))
	}
	always(t, "still held: one trigger", 400*time.Millisecond, func() bool { return fires() == 1 })
	sendKeys(up(vkR))
	for i := int32(2); i <= 4; i++ { // hidden again before every press, like an elevated window in front
		remove := frontHook(t)
		sendKeys(dn(vkR), up(vkR))
		eventually(t, "each hidden press fires", 3*time.Second, func() bool { return fires() == i })
		eventually(t, "idle", 3*time.Second, func() bool { return idle(g.rig) })
		remove()
	}
	always(t, "once each", 400*time.Millisecond, func() bool { return fires() == 4 })
	sendKeys(up(vkLCtrl))
	assertNoModifierStuck(t)
}

// letGoOfCtrl is the user's release, sent from inside a hook callback so that it lands right there.
func letGoOfCtrl() {
	in := keyInput{typ: 1, vk: vkLCtrl, flags: 0x0002}
	pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

// Ctrl+W starts its script; Ctrl is released INSIDE a neutralised key (after the lift: no restore may
// follow; or as the restore goes out: it must be undone) or at some moment of the run; then W alone types w and starts nothing.
func TestCtrlReleasedDuringRunThenKeyAloneDoesNotFire(t *testing.T) {
	requireIntegration(t)
	for _, tc := range []struct {
		name  string
		batch int           // release inside this batch (1-based), 0: by time
		after time.Duration // ... after the trigger
		stage int32         // what the release must reach, see below
	}{{"in batch 1", 1, 0, 3}, {"in batch 3", 3, 0, 3}, {"in the last batch", 6, 0, 3}, {"at restore 1", 1, 0, 4}, {"at restore 3", 3, 0, 4}, {"at the last restore", 6, 0, 4},
		{"after 20 ms", 0, 20 * time.Millisecond, 0}, {"after 55 ms", 0, 55 * time.Millisecond, 0}, {"after 90 ms", 0, 90 * time.Millisecond, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			rcv := newReceiver(t)
			releaseModifiersOnExit(t)
			g := newToggleRig(t, rcv, toggleScript("w", "w", "a", "a", "a", "a", "a", "a"))
			defer frontHook(t)()
			var typed, stage atomic.Int32 // stage: 1 lifted, 2 letting go, 3 the release was seen, 4 then restored
			onKey := func(vk uint32, down, ours bool) {
				switch {
				case vk == vkLCtrl && ours && !down:
					stage.CompareAndSwap(0, 1)
				case vk == vkLCtrl && ours && down:
					if tc.stage == 4 && int(typed.Load()) == tc.batch && stage.CompareAndSwap(1, 2) {
						letGoOfCtrl()
					}
					if !stage.CompareAndSwap(3, 4) {
						stage.CompareAndSwap(1, 0)
					}
				case vk == vkLCtrl && !down:
					stage.CompareAndSwap(2, 3)
				case ours && down && vk == vkLetterA && int(typed.Add(1)) == tc.batch && tc.stage == 3 && stage.CompareAndSwap(1, 2):
					letGoOfCtrl()
				}
			}
			frontOnKey.Store(&onKey)
			defer frontOnKey.Store(nil)
			sendKeys(dn(vkLCtrl), dn(vkW), up(vkW))
			if tc.batch == 0 {
				time.Sleep(tc.after)
				sendKeys(up(vkLCtrl))
			}
			eventually(t, "the script typed everything", 3*time.Second, func() bool { return charCount(rcv, 'a') == 6 })
			eventually(t, "idle", 3*time.Second, func() bool { return idle(g.rig) })
			if s := stage.Load(); tc.batch != 0 && s != tc.stage {
				t.Fatalf("stage %d, want %d: the release did not land where it should, or a restore followed a release the hook saw", s, tc.stage)
			}
			assertNoModifierStuck(t)
			sendKeys(dn(vkW), up(vkW))
			eventually(t, "W alone reaches the window", 3*time.Second, func() bool { return charCount(rcv, 'w') == 1 })
			always(t, "and starts nothing", 400*time.Millisecond, func() bool { return g.calls["w"].Load() == 1 })
		})
	}
}

// The field report: the app's hook is blind for the press AND for the whole run, because another hook goes
// in front of it again as soon as it was replaced. Ctrl is released inside the first neutralised key, later
// in the run, or after it; then W alone types w and starts nothing, and a new Ctrl+W works.
// Limit: the front hook stands for "the app's hook reports nothing". With a real elevated window Windows
// also refuses the app's SendInput and may hide the key state, which this does not show.
func TestBlindHookDuringRunNeverLeavesCtrlDown(t *testing.T) {
	requireIntegration(t)
	for _, tc := range []struct {
		name   string
		inside bool
		after  time.Duration
	}{{"inside the first key", true, 0}, {"after 55 ms", false, 55 * time.Millisecond}, {"after the run", false, 600 * time.Millisecond}} {
		t.Run(tc.name, func(t *testing.T) {
			rcv := newReceiver(t)
			releaseModifiersOnExit(t)
			g := newToggleRig(t, rcv, toggleScript("w", "w", "a", "a", "a", "a", "a", "a"))
			frontBlind.Store(true)
			defer frontBlind.Store(false)
			defer frontHook(t)()
			var removes []func() // written by the fire goroutine, read when the run is over
			g.onFire = func() { removes = append(removes, frontHook(t)) }
			var let, restored atomic.Bool
			onKey := func(vk uint32, down, ours bool) {
				switch {
				case ours && down && vk == vkLetterA && tc.inside && let.CompareAndSwap(false, true):
					letGoOfCtrl()
				case ours && down && vk == vkLCtrl:
					restored.Store(true)
				}
			}
			frontOnKey.Store(&onKey)
			defer frontOnKey.Store(nil)
			sendKeys(dn(vkLCtrl), dn(vkW), up(vkW))
			if !tc.inside {
				time.Sleep(tc.after)
				sendKeys(up(vkLCtrl))
			}
			eventually(t, "the script typed everything", 3*time.Second, func() bool { return charCount(rcv, 'a') == 6 })
			eventually(t, "idle", 3*time.Second, func() bool { return idle(g.rig) })
			if tc.inside && !let.Load() {
				t.Fatal("the release never landed inside a key: this run proves nothing")
			}
			if restored.Load() {
				t.Error("Ctrl was put back although the hook saw nothing")
			}
			assertNoModifierStuck(t)
			sendKeys(dn(vkW), up(vkW))
			eventually(t, "W alone reaches the window", 3*time.Second, func() bool { return charCount(rcv, 'w') == 1 })
			always(t, "and starts nothing", 400*time.Millisecond, func() bool { return g.calls["w"].Load() == 1 })
			sendKeys(dn(vkLCtrl), dn(vkW), up(vkW), up(vkLCtrl))
			eventually(t, "a new Ctrl+W starts it once", 3*time.Second, func() bool { return g.calls["w"].Load() == 2 && charCount(rcv, 'a') == 12 })
			eventually(t, "idle", 3*time.Second, func() bool { return idle(g.rig) })
			assertNoModifierStuck(t)
			for _, remove := range removes {
				remove()
			}
		})
	}
}
