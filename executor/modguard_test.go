package executor

import (
	"errors"
	"reflect"
	"testing"

	"github.com/yanmad27/supcua-v2/model"
)

const (
	vkLCtrl, vkRCtrl   = 0xA2, 0xA3
	vkLShift           = 0xA0
	vkLAlt, vkLWin     = 0xA4, 0x5B
	vkF8, vkA          = 0x77, 0x41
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

func TestStillDownConfirmationSkipsStaleLedgerKeys(t *testing.T) {
	r := &rig{}
	r.g = NewModifierGuardWith(GuardPlatform{
		Install:   func() error { r.g.Seed(func(uint16) bool { return false }); return nil },
		Send:      func(b []KeyEvent) (int, error) { r.sent = append(r.sent, b); return len(b), nil },
		StillDown: func(uint16) bool { return false },
	})
	_ = r.g.Ensure()
	r.key(vkLCtrl, keyDown) // ledger says down, OS says up (a lock hook ate the release)
	_ = r.g.Engage(ModCtrl)
	if len(r.sent) != 0 || r.key(vkLCtrl, keyDown) {
		t.Fatal("stale key must neither be released nor swallowed")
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
