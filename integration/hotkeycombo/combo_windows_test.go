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
// simulator and the real Controller (hotkey -> StartScriptFromHotkey -> held-modifier guard hook -> executor)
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
	guard := executor.NewModifierGuard()
	if err := guard.Ensure(); err != nil {
		t.Fatalf("modifier guard hook: %v", err)
	}
	guard.SetDispatch(c.HotkeyEpoch, m.Dispatch)
	m.SetBindingObserver(func(list []hotkey.Binding) {
		b := make([]executor.HotkeyBinding, len(list))
		for i, x := range list {
			b[i] = executor.HotkeyBinding{ID: x.ID, Mods: executor.FlagsToModMask(x.Flags), VK: uint16(x.VK)}
		}
		guard.SetBindings(b)
	})
	c.SetModifierGuard(guard)
	m.SetPressGate(func(vk uint32) bool { return guard.AcceptPress(uint16(vk)) })
	m.SetPhysicalKeyState(func(vk uint32) (bool, bool) { return guard.PhysicalDown(uint16(vk)) })
	go m.ListenForHotkeys()
	m.SetEpochSource(c.HotkeyEpoch)
	g := &rig{t: t, c: c, m: m, rcv: rcv, scripts: scripts}
	c.SetScriptSource(func() []model.Script { return g.scripts })
	t.Cleanup(func() {
		c.StopRunningScript()
		m.UnregisterAll()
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

// registerToggle mirrors the router's toggle mapping: the same hotkey starts a stopped script and stops a running one.
func (g *rig) registerToggle(s model.Script, hk model.Hotkey) {
	g.t.Helper()
	if _, err := g.m.Register(hk, func(_ int, epoch uint64) {
		g.fired.Add(1)
		if g.c.GetRunningScriptID() == s.ID {
			g.c.StopRunningScriptFromHotkey(epoch)
			return
		}
		g.c.StartScriptFromHotkey(s, epoch)
	}); err != nil {
		g.t.Fatalf("Register toggle %+v: %v", hk, err)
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
	ctrlShiftF9 = model.Hotkey{Modifiers: []string{"ctrl", "shift"}, Key: "f9"}
	plainF10    = model.Hotkey{Key: "f10"}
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

// stages drives one physical press at the key-DOWN level: only the down is sent first and the script
// output is required while the key is still down; then repeated downs (auto-repeat) must add no
// callback and no output; then the up must add none either.
func stages(t *testing.T, g *rig, rcv *receiver, key uint16) {
	t.Helper()
	sendKeys(dn(key))
	eventually(t, "one callback while the key is still down", 3*time.Second, func() bool { return g.fired.Load() == 1 })
	eventually(t, "'a' typed while the key is still down", 3*time.Second, func() bool { return len(rcv.chars()) >= 1 })
	eventually(t, "idle", 3*time.Second, func() bool { return idle(g) })
	sendKeys(dn(key), dn(key), dn(key))
	always(t, "auto-repeat adds no callback or output", 400*time.Millisecond, func() bool { return g.fired.Load() == 1 && len(rcv.chars()) == 1 })
	sendKeys(up(key))
	always(t, "the release adds no callback or output", 400*time.Millisecond, func() bool { return g.fired.Load() == 1 && len(rcv.chars()) == 1 })
	assertCleanA(t, rcv)
}

// (b) Triggered with Ctrl+Shift still physically held (untagged SendInput stands in for the user):
// the script starts on the F9 key-down, before any release, and the receiver gets a plain 'a', not
// Ctrl+Shift+A. The later physical release is swallowed and leaves no modifier stuck.
func TestHeldModifiersDoNotLeakIntoScriptInput(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	g := newRig(t, rcv, typeA("held", ctrlShiftF9, nil))
	sendKeys(dn(vkLCtrl), dn(vkLShift))
	stages(t, g, rcv, vkF9)
	sendKeys(up(vkLShift), up(vkLCtrl))
	always(t, "the physical release adds no input", 400*time.Millisecond, func() bool { return len(rcv.chars()) == 1 })
	assertNoModifierStuck(t)
}

// (b2) A single-key hotkey starts on key-down and holding it is one trigger.
func TestSingleKeyStartsOnKeyDownAndHoldFiresOnce(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	g := newRig(t, rcv, typeA("repeat", plainF10, nil))
	stages(t, g, rcv, vkF10)
}

func typeLong(id string, start model.Hotkey, stop *model.Hotkey) model.Script {
	s := typeA(id, start, stop)
	s.Actions = append(s.Actions, model.Action{Type: model.ActionDelay, DelayMs: 60000})
	return s
}

// (b3) Same-hold toggle: hold Ctrl, Ctrl+F5 starts, F5 again (Ctrl never released) stops, and no plain
// F5 reaches the receiver.
func TestSameHoldToggleStopsWithoutLeakingPlainKey(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	ctrlF5 := model.Hotkey{Modifiers: []string{"ctrl"}, Key: "f5"}
	s := typeLong("toggle", ctrlF5, nil)
	g := newRig(t, rcv)
	g.scripts = []model.Script{s}
	g.registerToggle(s, ctrlF5)
	sendKeys(dn(vkLCtrl), dn(vkF5))
	eventually(t, "started on the key-down", 3*time.Second, func() bool { return g.c.GetRunningScriptID() == "toggle" })
	eventually(t, "'a' typed", 3*time.Second, func() bool { return len(rcv.chars()) >= 1 })
	sendKeys(up(vkF5), dn(vkF5))
	eventually(t, "second press with Ctrl still held stops it", 3*time.Second, func() bool { return idle(g) })
	sendKeys(up(vkF5), dn(vkF5))
	eventually(t, "third press (Ctrl still held) starts again", 3*time.Second, func() bool { return g.c.GetRunningScriptID() == "toggle" })
	if n := len(rcv.keyDowns(vkF5)); n != 0 {
		t.Fatalf("%d plain F5 key-downs reached the receiver", n)
	}
	sendKeys(up(vkF5), up(vkLCtrl))
	always(t, "release adds no F5", 300*time.Millisecond, func() bool { return len(rcv.keyDowns(vkF5)) == 0 })
	assertNoModifierStuck(t)
}

// (b4) A separate Ctrl-combo stop hotkey works while the start combo's Ctrl is still held.
func TestSameHoldCtrlComboStopHotkey(t *testing.T) {
	requireIntegration(t)
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	start := model.Hotkey{Modifiers: []string{"ctrl"}, Key: "f9"}
	stop := model.Hotkey{Modifiers: []string{"ctrl"}, Key: "f11"}
	g := newRig(t, rcv, typeLong("sep", start, &stop))
	sendKeys(dn(vkLCtrl), dn(vkF9), up(vkF9))
	eventually(t, "started", 3*time.Second, func() bool { return g.c.GetRunningScriptID() == "sep" })
	sendKeys(dn(vkF11), up(vkF11))
	eventually(t, "Ctrl+F11 stop delivered with Ctrl still held", 3*time.Second, func() bool { return g.stopped.Load() == 1 && idle(g) })
	if n := len(rcv.keyDowns(vkF11)); n != 0 {
		t.Fatalf("%d plain F11 key-downs reached the receiver", n)
	}
	sendKeys(up(vkLCtrl))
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
