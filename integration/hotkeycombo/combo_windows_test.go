//go:build windows

package hotkeycombo

import (
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yanmad27/supcua-v2/app"
	"github.com/yanmad27/supcua-v2/executor"
	"github.com/yanmad27/supcua-v2/hotkey"
	"github.com/yanmad27/supcua-v2/model"
	"github.com/yanmad27/supcua-v2/storage"
)

// The tests drive real SendInput against a real RegisterHotKey Manager, the real executor input
// simulator and the real Controller (hotkey -> StartScriptFromHotkey -> modifier guard -> executor)
// with a top-level receiver window in the foreground. They need an interactive desktop, so they run
// only when SUPCUA_INTEGRATION=1 (set by the CI step) and never in a plain `go test ./...`.
// Limits: the router in package main is not importable, so registration here mirrors its mapping
// (toggle/separate) instead of going through it; the receiver is a test window, not a game.

func requireIntegration(t *testing.T) {
	t.Helper()
	if os.Getenv("SUPCUA_INTEGRATION") != "1" {
		t.Skip("set SUPCUA_INTEGRATION=1 to run the SendInput/RegisterHotKey integration tests")
	}
}

type rig struct {
	t       *testing.T
	c       *app.Controller
	m       *hotkey.Manager
	rcv     *receiver
	scripts []model.Script
	fired   atomic.Int32
	stopped atomic.Int32 // stop-hotkey callbacks that found the script running and stopped it
}

func typeA(id string, start model.Hotkey, stop *model.Hotkey) model.Script {
	return model.Script{
		ID: id, Name: id, Enabled: true, RunMode: model.RunModeOnce, HotkeyMode: model.HotkeyModeSeparate,
		StartHotkey: &start, StopHotkey: stop,
		Actions: []model.Action{{Type: model.ActionKeyPress, Key: "a"}},
	}
}

func newRig(t *testing.T, rcv *receiver, scripts ...model.Script) *rig {
	t.Helper()
	c := app.NewController(executor.NewExecutor(executor.NewInputSimulator(), nil, 20), nil, nil, nil)
	m := hotkey.NewManager()
	go m.ListenForHotkeys()
	m.SetEpochSource(c.HotkeyEpoch)
	executor.SetPhysicalModifiers(m.ModifierHeldByUser) // as main.go wires them
	executor.SetInjectionWitness(m)
	g := &rig{t: t, c: c, m: m, rcv: rcv, scripts: scripts}
	c.SetScriptSource(func() []model.Script { return g.scripts })
	t.Cleanup(func() {
		c.StopRunningScript()
		m.UnregisterAll()
		executor.SetPhysicalModifiers(nil)
		executor.SetInjectionWitness(nil)
	})
	for _, s := range scripts {
		g.register(s)
	}
	return g
}

// register mirrors the router's separate-mode mapping for one script.
func (g *rig) register(s model.Script) {
	g.t.Helper()
	if s.StartHotkey != nil {
		if _, err := g.m.Register(*s.StartHotkey, func(_ int, epoch uint64) {
			g.fired.Add(1)
			if fg, _, _ := pGetForeground.Call(); fg != g.rcv.hwnd {
				g.t.Errorf("hotkey fired but the receiver is not the foreground window")
			}
			g.c.StartScriptFromHotkey(s, epoch)
		}); err != nil {
			g.t.Fatalf("Register start %+v: %v", *s.StartHotkey, err)
		}
	}
	if s.StopHotkey != nil {
		if _, err := g.m.Register(*s.StopHotkey, func(_ int, epoch uint64) {
			if g.c.GetRunningScriptID() == s.ID {
				g.stopped.Add(1)
				g.c.StopRunningScriptFromHotkey(epoch)
			}
		}); err != nil {
			g.t.Fatalf("Register stop %+v: %v", *s.StopHotkey, err)
		}
	}
}

func eventually(t *testing.T, what string, d time.Duration, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func always(t *testing.T, what string, d time.Duration, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if !cond() {
			t.Fatalf("violated: %s", what)
		}
	}
}

func idle(g *rig) bool { return g.c.GetRunningScriptID() == "" }

func assertCleanA(t *testing.T, r *receiver) {
	t.Helper()
	chars := r.chars()
	if len(chars) != 1 || chars[0] != 'a' {
		t.Fatalf("receiver chars = %v, want exactly ['a']", chars)
	}
	downs := r.keyDowns(vkLetterA)
	if len(downs) != 1 || downs[0].ctrl || downs[0].shift || downs[0].alt {
		t.Fatalf("'A' key-downs = %+v, want one with no Ctrl/Shift/Alt state", downs)
	}
}

// releaseModifiersOnExit registers a cleanup that key-ups every Ctrl/Shift/Alt/Win key, so a failed
// assertion cannot leave a modifier stuck on the shared runner desktop. Call it BEFORE any key-down.
func releaseModifiersOnExit(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		for _, vk := range []uint16{0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5, 0x5B, 0x5C} {
			sendKeys(up(vk))
		}
	})
}

func assertNoModifierStuck(t *testing.T) {
	t.Helper()
	eventually(t, "all modifiers up in GetAsyncKeyState", 2*time.Second, func() bool { return len(anyModifierDown()) == 0 })
}

var (
	ctrlShiftF9  = model.Hotkey{Modifiers: []string{"ctrl", "shift"}, Key: "f9"}
	ctrlShiftF11 = model.Hotkey{Modifiers: []string{"ctrl", "shift"}, Key: "f11"}
	plainF10     = model.Hotkey{Key: "f10"}
)

// (a) A combo registered through the real Manager fires system-wide while another window has focus.
func TestComboFiresWhileReceiverHasFocus(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	g := newRig(t, rcv, typeA("combo", ctrlShiftF9, nil))
	sendKeys(dn(vkLCtrl), dn(vkLShift), dn(vkF9), up(vkF9), up(vkLShift), up(vkLCtrl))
	eventually(t, "combo hotkey callback", 3*time.Second, func() bool { return g.fired.Load() == 1 })
	eventually(t, "script typed 'a' into the receiver", 3*time.Second, func() bool { return len(rcv.chars()) >= 1 })
	eventually(t, "idle", 3*time.Second, func() bool { return idle(g) })
	assertCleanA(t, rcv)
	assertNoModifierStuck(t)
}

// (b) Triggered with Ctrl+Shift still held: the script's 'a' arrives at once, while both are still
// down, as a plain 'a' (neutralised), and the user's modifiers are logically down again afterwards
// and end up released with the user's own key-ups.
func TestHeldModifiersDoNotLeakIntoScriptInput(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	g := newRig(t, rcv, typeA("held", ctrlShiftF9, nil))
	sendKeys(dn(vkLCtrl), dn(vkLShift), dn(vkF9), up(vkF9))
	eventually(t, "combo hotkey callback", 3*time.Second, func() bool { return g.fired.Load() == 1 })
	eventually(t, "'a' delivered while Ctrl+Shift are still held", 2*time.Second, func() bool { return len(rcv.chars()) >= 1 })
	eventually(t, "idle", 3*time.Second, func() bool { return idle(g) })
	assertCleanA(t, rcv)
	if !asyncKeyDown(vkLCtrl) || !asyncKeyDown(vkLShift) {
		t.Fatal("the user's Ctrl+Shift must still be down after the run")
	}
	sendKeys(up(vkLShift), up(vkLCtrl))
	assertNoModifierStuck(t)
}

// Holding Ctrl and pressing R, T, Y in turn runs each script at its own key-down, once per press,
// and R again under the same hold runs again; none of the typed digits carries Ctrl.
func TestHoldCtrlPressSeveralCombosEachFireOnce(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	mk := func(id, key, typed string) model.Script {
		s := typeA(id, model.Hotkey{Modifiers: []string{"ctrl"}, Key: key}, nil)
		s.Actions = []model.Action{{Type: model.ActionKeyPress, Key: typed}}
		return s
	}
	g := newRig(t, rcv, mk("r", "r", "1"), mk("t", "t", "2"), mk("y", "y", "3"))
	sendKeys(dn(vkLCtrl))
	for i, vk := range []uint16{vkR, vkT, vkY, vkR} {
		sendKeys(dn(vk), dn(vk), dn(vk)) // key-down plus auto-repeats
		want := i + 1
		eventually(t, "press fired its script", 3*time.Second, func() bool { return len(rcv.chars()) >= want })
		sendKeys(up(vk))
		eventually(t, "idle", 3*time.Second, func() bool { return idle(g) })
	}
	always(t, "no extra firing from repeats", 400*time.Millisecond, func() bool { return g.fired.Load() == 4 && len(rcv.chars()) == 4 })
	got := rcv.chars()
	for i, want := range []uintptr{'1', '2', '3', '1'} {
		if got[i] != want {
			t.Fatalf("chars=%v, want 1,2,3,1", got)
		}
	}
	for _, vk := range []uintptr{0x31, 0x32, 0x33} {
		for _, e := range rcv.keyDowns(vk) {
			if e.ctrl {
				t.Fatalf("script key %#x arrived with Ctrl down: %+v", vk, e)
			}
		}
	}
	if !asyncKeyDown(vkLCtrl) {
		t.Fatal("Ctrl must still be down: the next press has to hit its hotkey")
	}
	sendKeys(up(vkLCtrl))
	assertNoModifierStuck(t)
}

// A script's own Shift+A under a held trigger Ctrl reaches the receiver as Shift+A without Ctrl
// (Ctrl+Shift would switch the layout), and the user's Ctrl is still down afterwards.
// Limit: the test's keys are injected, so the lock_keyboard pass-through of a physical key-up
// (keyboard hook) cannot be exercised here; it is covered by unit tests only.
func TestScriptShiftUnderHeldCtrlArrivesWithoutCtrl(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	s := typeA("shifted", model.Hotkey{Modifiers: []string{"ctrl"}, Key: "r"}, nil)
	s.Actions = []model.Action{{Type: model.ActionKeyPress, Keys: []model.KeyStroke{{Key: "a", Mods: []string{"shift"}}}}}
	g := newRig(t, rcv, s)
	sendKeys(dn(vkLCtrl), dn(vkR))
	eventually(t, "script typed", 3*time.Second, func() bool { return len(rcv.chars()) >= 1 })
	eventually(t, "idle", 3*time.Second, func() bool { return idle(g) })
	if chars := rcv.chars(); len(chars) != 1 || chars[0] != 'A' {
		t.Fatalf("receiver chars = %v, want exactly ['A']", chars)
	}
	downs := rcv.keyDowns(vkLetterA)
	if len(downs) != 1 || downs[0].ctrl || !downs[0].shift {
		t.Fatalf("'A' key-downs = %+v, want one with Shift and without Ctrl", downs)
	}
	for _, e := range rcv.keyDowns(vkShift) {
		if e.ctrl {
			t.Fatalf("Shift went down with Ctrl down: %+v", e)
		}
	}
	if !asyncKeyDown(vkLCtrl) {
		t.Fatal("the user's Ctrl must still be down")
	}
	sendKeys(up(vkR), up(vkLCtrl))
	assertNoModifierStuck(t)
}

// (c) A legacy single-key hotkey still fires, and its script runs at once (no modifier wait).
func TestLegacySingleKeyHotkeyRunsWithoutWaiting(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	g := newRig(t, rcv, typeA("legacy", plainF10, nil))
	start := time.Now()
	tap(vkF10)
	eventually(t, "legacy hotkey callback", 3*time.Second, func() bool { return g.fired.Load() == 1 })
	eventually(t, "script typed 'a'", 3*time.Second, func() bool { return len(rcv.chars()) >= 1 })
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Fatalf("legacy hotkey took %v to type; it must not wait", d)
	}
	assertCleanA(t, rcv)
	assertNoModifierStuck(t)
}

// A single key starts its script on key-down, while still held; auto-repeat key-downs and the
// release trigger nothing more.
func TestSingleKeyStartsOnKeyDownOnce(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	t.Cleanup(func() { sendKeys(up(vkF10)) })
	g := newRig(t, rcv, typeA("keydown", plainF10, nil))
	sendKeys(dn(vkF10))
	eventually(t, "callback while the key is still down", 3*time.Second, func() bool { return g.fired.Load() == 1 })
	eventually(t, "script typed 'a' while the key is still down", 3*time.Second, func() bool { return len(rcv.chars()) >= 1 })
	sendKeys(dn(vkF10), dn(vkF10), dn(vkF10), dn(vkF10))
	always(t, "no extra callback from repeats", 500*time.Millisecond, func() bool { return g.fired.Load() == 1 })
	sendKeys(up(vkF10))
	always(t, "release triggers nothing", 500*time.Millisecond, func() bool { return g.fired.Load() == 1 && len(rcv.chars()) == 1 })
	eventually(t, "first run finished", 3*time.Second, func() bool { return idle(g) })
	sendKeys(dn(vkF10))
	eventually(t, "a second press fires again", 3*time.Second, func() bool { return g.fired.Load() == 2 })
	eventually(t, "second press typed again", 3*time.Second, func() bool { return len(rcv.chars()) >= 2 })
	sendKeys(dn(vkF10), dn(vkF10))
	always(t, "second-press repeats ignored", 400*time.Millisecond, func() bool { return g.fired.Load() == 2 })
	sendKeys(up(vkF10))
}

// (d) Stop while the combo's run is in progress with its modifiers held: the stop hotkey ends the
// run silently, the rest of the script is never injected, and no modifier is left stuck.
func TestStopDuringModifierWaitInjectsNothing(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	stop := ctrlShiftF11
	s := typeA("cancel", ctrlShiftF9, &stop)
	s.Actions = []model.Action{{Type: model.ActionDelay, DelayMs: 1500}, {Type: model.ActionKeyPress, Key: "a"}}
	g := newRig(t, rcv, s)
	sendKeys(dn(vkLCtrl), dn(vkLShift), dn(vkF9), up(vkF9))
	eventually(t, "run started with the modifiers held", 3*time.Second, func() bool { return g.c.GetRunningScriptID() == "cancel" })
	tap(vkF11) // Ctrl+Shift+F11 while still held: the stop hotkey
	eventually(t, "stop hotkey callback stopped the run", 2*time.Second, func() bool { return g.stopped.Load() == 1 })
	eventually(t, "run ended", time.Second, func() bool { return idle(g) })
	if code := g.c.Snapshot().LastErrorCode; code != "" {
		t.Fatalf("stop must be silent, got LastErrorCode=%q", code)
	}
	sendKeys(up(vkLShift), up(vkLCtrl))
	always(t, "nothing typed after stop and release", 1800*time.Millisecond, func() bool {
		return len(rcv.chars()) == 0 && len(rcv.keyDowns(vkLetterA)) == 0 && idle(g)
	})
	assertNoModifierStuck(t)
}

// (e) Save a combo script, "restart" (new store, controller and Manager from what is on disk), and
// the restored combo fires. The router in package main is not part of this: only the persisted
// hotkey and the registration/fire path are exercised.
func TestSavedComboFiresAfterReload(t *testing.T) {
	requireIntegration(t)
	dir := t.TempDir()
	if err := storage.NewScriptStore(dir).Save(typeA("persisted", ctrlShiftF9, nil)); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := storage.NewScriptStore(dir).List()
	if err != nil || len(loaded) != 1 {
		t.Fatalf("reload: %v %v", loaded, err)
	}
	if hk := loaded[0].StartHotkey; hk == nil || hk.Key != "f9" || len(hk.Modifiers) != 2 {
		t.Fatalf("combo did not survive save/load: %+v", loaded[0].StartHotkey)
	}
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	g := newRig(t, rcv, loaded...)
	sendKeys(dn(vkLCtrl), dn(vkLShift), dn(vkF9), up(vkF9), up(vkLShift), up(vkLCtrl))
	eventually(t, "restored combo fired", 3*time.Second, func() bool { return g.fired.Load() == 1 })
	eventually(t, "script typed 'a'", 3*time.Second, func() bool { return len(rcv.chars()) >= 1 })
	assertCleanA(t, rcv)
	assertNoModifierStuck(t)
}
