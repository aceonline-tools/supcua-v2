package executor

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/yanmad27/supcua-v2/model"
)

const (
	vkLCtrl, vkRCtrl   = 0xA2, 0xA3
	vkLShift           = 0xA0
	vkLAlt, vkLWin     = 0xA4, 0x5B
	vkF8, vkA, vkF6    = 0x77, 0x41, 0x75
	phys, ours         = false, true
	keyDown, keyUpFlag = true, false
)

type rig struct {
	g     *ModifierGuard
	sent  [][]KeyEvent
	short bool
	inst  error
}

func newRig(t *testing.T) *rig {
	r := &rig{}
	r.g = NewModifierGuardWith(GuardPlatform{
		Install: func() error {
			if r.inst != nil {
				return r.inst
			}
			r.g.Seed(func(uint16) bool { return false })
			return nil
		},
		Send: func(b []KeyEvent) (int, error) {
			r.sent = append(r.sent, append([]KeyEvent(nil), b...))
			if r.short {
				return len(b) - 1, errors.New("blocked")
			}
			return len(b), nil
		},
	})
	if err := r.g.Ensure(); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *rig) key(vk uint16, down bool) bool { return r.g.HookEvent(vk, down, phys) }

func up(vk uint16) KeyEvent { return KeyEvent{VK: vk, Up: true} }

func TestEngageReleasesHeldTriggerModifierThenSwallowsItsPhysicalEvents(t *testing.T) {
	r := newRig(t)
	r.key(vkLCtrl, keyDown)
	if err := r.g.Engage(ModCtrl); err != nil {
		t.Fatal(err)
	}
	if want := [][]KeyEvent{{up(vkLCtrl)}}; !reflect.DeepEqual(r.sent, want) {
		t.Fatalf("sent %v want %v", r.sent, want)
	}
	if !r.key(vkLCtrl, keyDown) || !r.key(vkLCtrl, keyDown) {
		t.Fatal("physical auto-repeat downs must be swallowed")
	}
	if !r.key(vkLCtrl, keyUpFlag) {
		t.Fatal("physical release must be swallowed")
	}
	if r.key(vkLCtrl, keyDown) || r.key(vkLCtrl, keyUpFlag) {
		t.Fatal("swallowing must end at the physical release")
	}
	if d, _ := r.g.PhysicalDown(vkLCtrl); d {
		t.Fatal("ledger must show the key up after release")
	}
}

func TestNothingHeldInjectsNothing(t *testing.T) {
	r := newRig(t)
	if err := r.g.Engage(ModCtrl | ModAlt); err != nil || len(r.sent) != 0 {
		t.Fatalf("err=%v sent=%v", err, r.sent)
	}
	if r.key(vkLCtrl, keyDown) {
		t.Fatal("a press after the run started is not swallowed")
	}
}

func TestSwallowOutlivesTheRun(t *testing.T) {
	r := newRig(t)
	r.key(vkLCtrl, keyDown)
	_ = r.g.Engage(ModCtrl)
	// run ends here; the user is still holding Ctrl
	if !r.key(vkLCtrl, keyDown) {
		t.Fatal("repeat after the run ended must still be swallowed")
	}
	if !r.key(vkLCtrl, keyUpFlag) || r.key(vkLCtrl, keyDown) {
		t.Fatal("release swallowed once, then a fresh press passes")
	}
}

func TestScriptHeldCtrlSurvivesPhysicalRelease(t *testing.T) {
	r := newRig(t)
	r.key(vkLCtrl, keyDown)
	_ = r.g.Engage(ModCtrl)
	if r.g.HookEvent(vkLCtrl, keyDown, ours) { // script presses Ctrl itself (tagged)
		t.Fatal("tagged event swallowed")
	}
	if !r.key(vkLCtrl, keyUpFlag) {
		t.Fatal("physical release must not reach the OS, or it would drop the script's Ctrl")
	}
	if d, _ := r.g.PhysicalDown(vkLCtrl); d {
		t.Fatal("tagged press must not make the key physically down")
	}
}

func TestTaggedEventsNeverTouchTheLedger(t *testing.T) {
	r := newRig(t)
	r.g.HookEvent(vkLCtrl, keyDown, ours)
	if d, ok := r.g.PhysicalDown(vkLCtrl); d || !ok {
		t.Fatalf("down=%v ok=%v", d, ok)
	}
	r.key(vkLCtrl, keyDown)
	_ = r.g.Engage(ModCtrl)
	r.g.HookEvent(vkLCtrl, keyUpFlag, ours)
	if d, _ := r.g.PhysicalDown(vkLCtrl); !d {
		t.Fatal("our injected up must not clear the physical state (the bare-modifier poll reads it)")
	}
}

func TestLeftAndRightBothHeld(t *testing.T) {
	r := newRig(t)
	r.key(vkLCtrl, keyDown)
	r.key(vkRCtrl, keyDown)
	_ = r.g.Engage(ModCtrl)
	if want := []KeyEvent{up(vkLCtrl), up(vkRCtrl)}; !reflect.DeepEqual(r.sent[0], want) || len(r.sent) != 1 {
		t.Fatalf("sent %v", r.sent)
	}
	if !r.key(vkLCtrl, keyUpFlag) || !r.key(vkRCtrl, keyDown) {
		t.Fatal("each side tracked on its own")
	}
	if !r.key(vkRCtrl, keyUpFlag) {
		t.Fatal("right release swallowed")
	}
}

func TestOnlyTriggerModifiersAreReleasedAndSwallowed(t *testing.T) {
	r := newRig(t)
	r.key(vkLCtrl, keyDown)
	r.key(vkLShift, keyDown) // held but not part of the trigger
	_ = r.g.Engage(ModCtrl)
	if want := []KeyEvent{up(vkLCtrl)}; !reflect.DeepEqual(r.sent[0], want) {
		t.Fatalf("sent %v", r.sent)
	}
	if r.key(vkLShift, keyUpFlag) || r.key(vkA, keyDown) || r.key(vkF8, keyUpFlag) {
		t.Fatal("non-trigger keys must pass through")
	}
}

func TestAltWinBatchTapsUnassignedKeyBeforeTheirKeyUps(t *testing.T) {
	r := newRig(t)
	r.key(vkLCtrl, keyDown)
	r.key(vkLAlt, keyDown)
	r.key(vkLWin, keyDown)
	_ = r.g.Engage(ModCtrl | ModAlt | ModWin)
	want := []KeyEvent{{VK: vkUnassigned}, up(vkUnassigned), up(vkLCtrl), up(vkLAlt), up(vkLWin)}
	if len(r.sent) != 1 || !reflect.DeepEqual(r.sent[0], want) {
		t.Fatalf("sent %v want one batch %v", r.sent, want)
	}
	r2 := newRig(t)
	r2.key(vkLCtrl, keyDown)
	_ = r2.g.Engage(ModCtrl)
	for _, e := range r2.sent[0] {
		if e.VK == vkUnassigned {
			t.Fatal("Ctrl/Shift need no unassigned-key tap")
		}
	}
}

func TestReleaseFailureRollsBackSwallowAndReportsRunError(t *testing.T) {
	r := newRig(t)
	r.key(vkLCtrl, keyDown)
	r.short = true
	err := r.g.Engage(ModCtrl)
	var re *RunError
	if !errors.As(err, &re) || re.Code != ErrCodeGuardRelease {
		t.Fatalf("err=%v", err)
	}
	if r.key(vkLCtrl, keyUpFlag) {
		t.Fatal("a failed release must not swallow the physical up (the key would stay down)")
	}
}

func TestInstallFailureIsARunErrorAndInjectsNothing(t *testing.T) {
	r := &rig{inst: errors.New("hook denied")}
	r.g = NewModifierGuardWith(GuardPlatform{
		Install: func() error { return r.inst },
		Send:    func(b []KeyEvent) (int, error) { r.sent = append(r.sent, b); return len(b), nil },
	})
	err := r.g.Engage(ModCtrl)
	var re *RunError
	if !errors.As(err, &re) || re.Code != ErrCodeGuardUnavailable || len(r.sent) != 0 {
		t.Fatalf("err=%v sent=%v", err, r.sent)
	}
	if err := NewModifierGuardWith(GuardPlatform{}).Engage(0); err != nil {
		t.Fatal("empty mask never needs the hook")
	}
}

func TestSeedReflectsKeysHeldBeforeTheHook(t *testing.T) {
	r := &rig{}
	r.g = NewModifierGuardWith(GuardPlatform{
		Install: func() error { r.g.Seed(func(vk uint16) bool { return vk == vkRCtrl }); return nil },
		Send:    func(b []KeyEvent) (int, error) { r.sent = append(r.sent, b); return len(b), nil },
	})
	if _, ok := r.g.PhysicalDown(vkRCtrl); ok {
		t.Fatal("not live before install")
	}
	_ = r.g.Engage(ModCtrl)
	if len(r.sent) != 1 || r.sent[0][0] != up(vkRCtrl) {
		t.Fatalf("sent %v", r.sent)
	}
}

func TestTriggerMask(t *testing.T) {
	if m := TriggerMask(&model.Hotkey{Modifiers: []string{"Ctrl", "shift"}, Key: "f9"}); m != ModCtrl|ModShift {
		t.Fatalf("mask %v", m)
	}
	if TriggerMask(&model.Hotkey{Key: "rctrl"}) != 0 || TriggerMask(nil) != 0 {
		t.Fatal("bare modifier / nil have no trigger modifiers")
	}
	s := model.Script{HotkeyMode: model.HotkeyModeSeparate, StartHotkey: &model.Hotkey{Modifiers: []string{"alt"}, Key: "f1"}}
	if ScriptTriggerMask(s) != ModAlt {
		t.Fatal("separate mode uses the start hotkey")
	}
}

type fired struct {
	id    int
	epoch uint64
}

func withDispatch(r *rig, binds ...HotkeyBinding) chan fired {
	ch := make(chan fired, 16)
	r.g.SetDispatch(func() uint64 { return 7 }, func(id int, e uint64) { ch <- fired{id, e} })
	r.g.SetBindings(binds)
	return ch
}

func gotFire(t *testing.T, ch chan fired) fired {
	t.Helper()
	select {
	case f := <-ch:
		return f
	case <-time.After(2 * time.Second):
		t.Fatal("expected a dispatch")
	}
	return fired{}
}

func noFire(t *testing.T, r *rig, ch chan fired) {
	t.Helper()
	select {
	case f := <-ch:
		t.Fatalf("unexpected dispatch %+v", f)
	default:
	}
}

func TestSameHoldPressMatchesRegisteredComboOncePerPhysicalPress(t *testing.T) {
	r := newRig(t)
	ch := withDispatch(r, HotkeyBinding{ID: 5, Mods: ModCtrl, VK: vkF8})
	r.key(vkLCtrl, keyDown)
	_ = r.g.Engage(ModCtrl)
	if !r.key(vkF8, keyDown) {
		t.Fatal("matched press must be swallowed so the game does not see a plain F8")
	}
	if f := gotFire(t, ch); f.id != 5 || f.epoch != 7 {
		t.Fatalf("dispatch %+v", f)
	}
	if !r.key(vkF8, keyDown) || !r.key(vkF8, keyDown) {
		t.Fatal("auto-repeats swallowed")
	}
	if !r.key(vkF8, keyUpFlag) {
		t.Fatal("up swallowed")
	}
	noFire(t, r, ch)
	if !r.key(vkF8, keyDown) {
		t.Fatal("second physical press swallowed")
	}
	gotFire(t, ch)
	r.key(vkF8, keyUpFlag)
	if r.key(vkF8, keyUpFlag) {
		t.Fatal("stray up passes")
	}
}

func TestSameHoldMatchUsesFullPhysicalSet(t *testing.T) {
	r := newRig(t)
	ch := withDispatch(r,
		HotkeyBinding{ID: 1, Mods: ModShift, VK: vkF6},
		HotkeyBinding{ID: 2, Mods: ModCtrl | ModShift, VK: vkF6})
	r.key(vkLCtrl, keyDown)
	r.key(vkLShift, keyDown) // real, not part of the trigger: not suppressed
	_ = r.g.Engage(ModCtrl)
	if !r.key(vkF6, keyDown) {
		t.Fatal("Ctrl+Shift+F6 must match")
	}
	if f := gotFire(t, ch); f.id != 2 {
		t.Fatalf("matched %d, want the Ctrl+Shift binding (never Shift+F6)", f.id)
	}
}

func TestSameHoldNoMatchOrNoSuppressionPassesThrough(t *testing.T) {
	r := newRig(t)
	ch := withDispatch(r, HotkeyBinding{ID: 5, Mods: ModCtrl, VK: vkF8})
	r.key(vkLCtrl, keyDown)
	if r.key(vkF8, keyDown) {
		t.Fatal("nothing suppressed: the OS handles it")
	}
	r.key(vkF8, keyUpFlag)
	_ = r.g.Engage(ModCtrl)
	if r.key(vkA, keyDown) || r.key(vkF6, keyDown) {
		t.Fatal("keys without a binding pass through")
	}
	noFire(t, r, ch)
}

func TestEngageReleaseBetweenDecisionAndBatch(t *testing.T) {
	r := newRig(t)
	r.key(vkLCtrl, keyDown)
	r.g.p.Send = func(b []KeyEvent) (int, error) {
		r.sent = append(r.sent, b)
		if len(r.sent) == 1 {
			r.key(vkLCtrl, keyUpFlag) // user lets go while SendInput is in flight (lock must not be held)
		}
		return len(b), nil
	}
	if err := r.g.Engage(ModCtrl); err != nil || len(r.sent) != 1 {
		t.Fatalf("err=%v sent=%v", err, r.sent)
	}
	if r.key(vkLCtrl, keyDown) {
		t.Fatal("a later fresh press passes")
	}
}

func TestEngageRepressBetweenDecisionAndBatchIsStillReleasedAndSuppressed(t *testing.T) {
	r := newRig(t)
	r.key(vkLCtrl, keyDown)
	r.g.p.Send = func(b []KeyEvent) (int, error) {
		r.sent = append(r.sent, b)
		if len(r.sent) == 1 {
			r.key(vkLCtrl, keyUpFlag)
			r.key(vkLCtrl, keyDown) // physical re-press reaches the OS before our key-up lands
		}
		return len(b), nil
	}
	if err := r.g.Engage(ModCtrl); err != nil {
		t.Fatal(err)
	}
	if want := [][]KeyEvent{{up(vkLCtrl)}, {up(vkLCtrl)}}; !reflect.DeepEqual(r.sent, want) {
		t.Fatalf("sent %v want a second release for the re-press", r.sent)
	}
	if !r.key(vkLCtrl, keyDown) || !r.key(vkLCtrl, keyUpFlag) {
		t.Fatal("re-pressed key must be suppressed until its release")
	}
}

func TestEngageProbeMissFailsClosed(t *testing.T) {
	for name, reinstall := range map[string]func() error{
		"reinstall fails": func() error { return errors.New("denied") },
		"still silent":    func() error { return nil },
		"no reinstall":    nil,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.key(vkLCtrl, keyDown)
			r.g.p.Probe = func() error { return errors.New("silent") }
			r.g.p.Reinstall = reinstall
			var re *RunError
			if err := r.g.Engage(ModCtrl); !errors.As(err, &re) || re.Code != ErrCodeGuardUnavailable || len(r.sent) != 0 {
				t.Fatalf("err=%v sent=%v", err, r.sent)
			}
		})
	}
}

func TestHookExitInvalidatesAndNextEngageReinstalls(t *testing.T) {
	r := newRig(t)
	r.key(vkLCtrl, keyDown)
	installs := 0
	r.g.p.Install = func() error { installs++; r.g.Seed(func(vk uint16) bool { return vk == vkRCtrl }); return nil }
	r.g.Invalidate() // message loop exited
	if _, ok := r.g.PhysicalDown(vkLCtrl); ok {
		t.Fatal("not live after the hook exited")
	}
	if err := r.g.Engage(ModCtrl); err != nil || installs != 1 {
		t.Fatalf("err=%v installs=%d", err, installs)
	}
	if len(r.sent) != 1 || r.sent[0][0] != up(vkRCtrl) {
		t.Fatalf("stale ledger must not survive: %v", r.sent)
	}
}

func TestFlagsToModMask(t *testing.T) {
	if FlagsToModMask(0x4000|1|2|4|8) != ModAlt|ModCtrl|ModShift|ModWin || FlagsToModMask(0x4000) != 0 {
		t.Fatal("flag mapping")
	}
}

func TestAutoRepeatOfTheTriggerKeyAfterTheStartIsSwallowedWithoutDispatch(t *testing.T) {
	r := newRig(t)
	ch := withDispatch(r, HotkeyBinding{ID: 5, Mods: ModCtrl, VK: vkF8})
	r.key(vkLCtrl, keyDown)
	if r.key(vkF8, keyDown) { // first press: the OS delivers WM_HOTKEY itself
		t.Fatal("first press before any suppression passes to the OS")
	}
	_ = r.g.Engage(ModCtrl) // the run starts
	if !r.key(vkF8, keyDown) || !r.key(vkF8, keyDown) {
		t.Fatal("auto-repeat of the held trigger key must not reach the game as plain F8")
	}
	noFire(t, r, ch)
	r.key(vkF8, keyUpFlag)
	if !r.key(vkF8, keyDown) {
		t.Fatal("a new physical press is a new trigger")
	}
	gotFire(t, ch)
}

func phys1(vk uint16, down bool) PhysEvent { return PhysEvent{VK: vk, Down: down} }

func TestLockedPhysicalReleaseClearsSuppression(t *testing.T) {
	r := newRig(t)
	r.key(vkLCtrl, keyDown)
	_ = r.g.Engage(ModCtrl)
	r.g.SetLocked(true)
	if !r.g.Pipeline(phys1(vkLCtrl, keyUpFlag), nil) {
		t.Fatal("physical events are blocked under the lock")
	}
	r.g.SetLocked(false)
	if r.key(vkLCtrl, keyDown) {
		t.Fatal("a fresh press after the release seen under the lock must pass")
	}
	if d, _ := r.g.PhysicalDown(vkLCtrl); !d {
		t.Fatal("ledger follows the fresh press")
	}
}

func TestLockBlocksMatchedComboWithoutDispatchAndKeepsEmergencyToggle(t *testing.T) {
	r := newRig(t)
	ch := withDispatch(r, HotkeyBinding{ID: 5, Mods: ModCtrl, VK: vkF8})
	r.key(vkLCtrl, keyDown)
	_ = r.g.Engage(ModCtrl)
	r.g.SetLocked(true)
	emerg := 0
	fn := func() { emerg++ }
	if !r.g.Pipeline(phys1(vkF8, keyDown), fn) {
		t.Fatal("blocked under the lock")
	}
	noFire(t, r, ch)
	for _, e := range []PhysEvent{phys1(vkRCtrl, keyDown), phys1(vkRCtrl, keyDown), phys1(vkRCtrl, keyUpFlag), phys1(vkRCtrl, keyDown)} {
		if !r.g.Pipeline(e, fn) {
			t.Fatal("RCtrl is blocked too")
		}
	}
	if emerg != 2 {
		t.Fatalf("emergency toggle once per RCtrl press, got %d", emerg)
	}
	if r.g.Pipeline(PhysEvent{VK: vkA, Down: true, Injected: true}, fn) {
		t.Fatal("injected input passes the lock")
	}
	if r.g.Pipeline(PhysEvent{VK: vkLCtrl, Down: true, Ours: true}, fn) {
		t.Fatal("our tagged events pass the lock and never reach the ledger")
	}
	r.g.SetLocked(false)
	if r.g.Pipeline(phys1(vkA, keyDown), fn) || emerg != 2 {
		t.Fatal("unlocked: pass through, no emergency")
	}
}

func TestLockedPhysicalUpClearsSwallowedKey(t *testing.T) {
	r := newRig(t)
	ch := withDispatch(r, HotkeyBinding{ID: 5, Mods: ModCtrl, VK: vkF8})
	r.key(vkLCtrl, keyDown)
	_ = r.g.Engage(ModCtrl)
	r.key(vkF8, keyDown)
	gotFire(t, ch)
	r.g.SetLocked(true)
	r.g.Pipeline(phys1(vkF8, keyUpFlag), nil)
	r.g.SetLocked(false)
	if r.key(vkF8, keyUpFlag) {
		t.Fatal("swallow flag cleared by the up seen under the lock")
	}
}

func TestEngageProbeMissFailsThisRunClosedAndNextEngageWorks(t *testing.T) {
	r := newRig(t)
	r.key(vkLCtrl, keyDown)
	probes, installs := 0, 0
	r.g.p.Probe = func() error {
		probes++
		if probes == 1 {
			return errors.New("silent")
		}
		return nil
	}
	r.g.p.Reinstall = func() error { installs++; r.g.Seed(func(uint16) bool { return false }); return nil }
	var re *RunError
	if err := r.g.Engage(ModCtrl); !errors.As(err, &re) || re.Code != ErrCodeGuardUnavailable || installs != 1 || len(r.sent) != 0 {
		t.Fatalf("err=%v installs=%d sent=%v: this run must fail closed even though the reinstall worked", err, installs, r.sent)
	}
	if err := r.g.Engage(ModCtrl); err != nil || len(r.sent) != 0 {
		t.Fatalf("next run works on the fresh ledger (nothing held): err=%v sent=%v", err, r.sent)
	}
}

func TestReleaseAndRepressDuringTheSecondBatchIsStillHandled(t *testing.T) {
	r := newRig(t)
	r.key(vkLCtrl, keyDown)
	r.g.p.Send = func(b []KeyEvent) (int, error) {
		r.sent = append(r.sent, b)
		if len(r.sent) <= 2 {
			r.key(vkLCtrl, keyUpFlag)
			r.key(vkLCtrl, keyDown)
		}
		return len(b), nil
	}
	if err := r.g.Engage(ModCtrl); err != nil || len(r.sent) != 3 {
		t.Fatalf("err=%v batches=%d, want 3 (repress during batch 1 and 2)", err, len(r.sent))
	}
	if !r.key(vkLCtrl, keyDown) || !r.key(vkLCtrl, keyUpFlag) {
		t.Fatal("must end suppressed")
	}
}

func TestRepressThatNeverStabilisesFailsClosed(t *testing.T) {
	r := newRig(t)
	r.key(vkLCtrl, keyDown)
	r.g.p.Send = func(b []KeyEvent) (int, error) {
		r.sent = append(r.sent, b)
		r.key(vkLCtrl, keyUpFlag)
		r.key(vkLCtrl, keyDown)
		return len(b), nil
	}
	var re *RunError
	if err := r.g.Engage(ModCtrl); !errors.As(err, &re) || re.Code != ErrCodeGuardRelease || len(r.sent) != maxReleaseBatches {
		t.Fatalf("err=%v batches=%d", err, len(r.sent))
	}
	if r.key(vkLCtrl, keyUpFlag) {
		t.Fatal("a failed engage must not leave the key suppressed")
	}
}

func TestStalledConsumerLosesNoPresses(t *testing.T) {
	r := newRig(t)
	gate := make(chan struct{})
	got := make(chan int, 200)
	first := true
	r.g.SetDispatch(func() uint64 { return 1 }, func(id int, _ uint64) {
		if first {
			first = false
			<-gate // consumer stalled on the first delivery
		}
		got <- id
	})
	r.g.SetBindings([]HotkeyBinding{{ID: 1, Mods: ModCtrl, VK: vkF8}, {ID: 2, Mods: ModCtrl, VK: vkF6}})
	r.key(vkLCtrl, keyDown)
	_ = r.g.Engage(ModCtrl)
	want := make([]int, 0, 100)
	for n := 0; n < 100; n++ {
		vk, id := uint16(vkF8), 1
		if n%2 == 1 {
			vk, id = vkF6, 2
		}
		want = append(want, id)
		r.key(vk, keyDown)
		r.key(vk, keyUpFlag)
	}
	close(gate)
	for n, id := range want {
		select {
		case g := <-got:
			if g != id {
				t.Fatalf("press %d delivered as %d, want %d (order)", n, g, id)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("press %d never delivered", n)
		}
	}
}

func TestGuardKeyExtendedOnlyForRightCtrlAltAndWin(t *testing.T) {
	for vk, want := range map[uint16]bool{0xA2: false, 0xA3: true, 0xA4: false, 0xA5: true, 0xA0: false, 0xA1: false, 0x5B: true, 0x5C: true, vkUnassigned: false} {
		if GuardKeyExtended(vk) != want {
			t.Fatalf("vk %#x extended=%v want %v", vk, !want, want)
		}
	}
}

func TestAcceptPressOncePerPhysicalPress(t *testing.T) {
	r := newRig(t)
	r.key(vkF8, keyDown)
	if !r.g.AcceptPress(vkF8) {
		t.Fatal("first WM_HOTKEY of the press passes")
	}
	r.key(vkF8, keyDown)
	r.key(vkF8, keyDown)
	if r.g.AcceptPress(vkF8) || r.g.AcceptPress(vkF8) {
		t.Fatal("repeated WM_HOTKEY while the key is still down must be dropped")
	}
	r.key(vkF8, keyUpFlag)
	r.key(vkF8, keyDown)
	if !r.g.AcceptPress(vkF8) {
		t.Fatal("a new physical press passes")
	}
}

func TestAcceptPressTapReleasedBeforeWMHotkeyLeavesNoStaleState(t *testing.T) {
	r := newRig(t)
	r.key(vkF8, keyDown)
	r.key(vkF8, keyUpFlag) // the hook saw the whole tap before the listener handled WM_HOTKEY
	if !r.g.AcceptPress(vkF8) {
		t.Fatal("accepted")
	}
	r.key(vkF8, keyDown)
	if !r.g.AcceptPress(vkF8) {
		t.Fatal("the next press must not be eaten by stale state")
	}
}

func TestAcceptPressWithoutLiveHookAcceptsEverything(t *testing.T) {
	g := NewModifierGuardWith(GuardPlatform{})
	if !g.AcceptPress(vkF8) || !g.AcceptPress(vkF8) {
		t.Fatal("no ledger, no dedupe")
	}
}
