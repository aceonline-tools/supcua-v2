package executor

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yanmad27/supcua-v2/model"
)

func held(v *atomic.Uint32) func(ModMask) ModMask {
	return func(m ModMask) ModMask { return ModMask(v.Load()) & m }
}

func TestTriggerMask(t *testing.T) {
	cases := []struct {
		name string
		hk   *model.Hotkey
		want ModMask
	}{
		{"nil", nil, 0},
		{"legacy single key", &model.Hotkey{Key: "f9"}, 0},
		{"bare modifier key", &model.Hotkey{Modifiers: []string{}, Key: "rctrl"}, 0},
		{"ctrl+shift", &model.Hotkey{Modifiers: []string{"Ctrl", "shift"}, Key: "f9"}, ModCtrl | ModShift},
		{"all four", &model.Hotkey{Modifiers: []string{"ctrl", "alt", "shift", "win"}, Key: "a"}, ModCtrl | ModAlt | ModShift | ModWin},
		{"own family excluded", &model.Hotkey{Modifiers: []string{"ctrl"}, Key: "lctrl"}, 0},
		{"other family kept", &model.Hotkey{Modifiers: []string{"ctrl"}, Key: "lshift"}, ModCtrl},
	}
	for _, c := range cases {
		if got := TriggerMask(c.hk); got != c.want {
			t.Errorf("%s: got %04b want %04b", c.name, got, c.want)
		}
	}
	toggle := model.Script{HotkeyMode: model.HotkeyModeToggle, ToggleHotkey: &model.Hotkey{Modifiers: []string{"alt"}, Key: "f1"}, StartHotkey: &model.Hotkey{Modifiers: []string{"ctrl"}, Key: "f2"}}
	if got := ScriptTriggerMask(toggle); got != ModAlt {
		t.Errorf("toggle mode uses toggle hotkey: %04b", got)
	}
	sep := toggle
	sep.HotkeyMode = model.HotkeyModeSeparate
	if got := ScriptTriggerMask(sep); got != ModCtrl {
		t.Errorf("separate mode uses start hotkey: %04b", got)
	}
}

func TestWaitModifiers_EmptyMaskNeverProbes(t *testing.T) {
	probed := false
	err := WaitModifiersReleased(context.Background(), 0, ModifierWait{Held: func(ModMask) ModMask { probed = true; return ModCtrl }})
	if err != nil || probed {
		t.Fatalf("err=%v probed=%v", err, probed)
	}
}

func TestWaitModifiers_AlreadyUpReturnsAtOnce(t *testing.T) {
	var down atomic.Uint32
	start := time.Now()
	if err := WaitModifiersReleased(context.Background(), ModCtrl, ModifierWait{Held: held(&down), Poll: time.Second}); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatal("waited although nothing was held")
	}
}

func TestWaitModifiers_WaitsThenReleases(t *testing.T) {
	var down atomic.Uint32
	down.Store(uint32(ModCtrl | ModShift))
	done := make(chan error, 1)
	go func() {
		done <- WaitModifiersReleased(context.Background(), ModCtrl|ModShift, ModifierWait{Held: held(&down), Poll: time.Millisecond, Cap: 5 * time.Second})
	}()
	select {
	case err := <-done:
		t.Fatalf("returned while held: %v", err)
	case <-time.After(60 * time.Millisecond):
	}
	down.Store(uint32(ModShift)) // Ctrl up, Shift still down
	select {
	case err := <-done:
		t.Fatalf("returned with Shift held: %v", err)
	case <-time.After(60 * time.Millisecond):
	}
	down.Store(0)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestWaitModifiers_UnrelatedModifierIgnored(t *testing.T) {
	var down atomic.Uint32
	down.Store(uint32(ModAlt | ModWin))
	if err := WaitModifiersReleased(context.Background(), ModCtrl, ModifierWait{Held: held(&down), Poll: time.Millisecond}); err != nil {
		t.Fatal(err)
	}
}

func TestWaitModifiers_CapAbortsWithRunError(t *testing.T) {
	var down atomic.Uint32
	down.Store(uint32(ModCtrl))
	err := WaitModifiersReleased(context.Background(), ModCtrl, ModifierWait{Held: held(&down), Poll: time.Millisecond, Cap: 40 * time.Millisecond})
	var re *RunError
	if !errors.As(err, &re) || re.Code != ErrCodeModifiersHeld {
		t.Fatalf("err=%v", err)
	}
}

func TestWaitModifiers_ContextCancelEndsWait(t *testing.T) {
	var down atomic.Uint32
	down.Store(uint32(ModCtrl))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- WaitModifiersReleased(ctx, ModCtrl, ModifierWait{Held: held(&down), Poll: time.Hour, Cap: time.Hour})
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err=%v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancel did not end the wait")
	}
}

func TestWaitModifiers_CancelledPredicateEndsWait(t *testing.T) {
	var down, cancelled atomic.Uint32
	down.Store(uint32(ModCtrl))
	done := make(chan error, 1)
	go func() {
		done <- WaitModifiersReleased(context.Background(), ModCtrl, ModifierWait{Held: held(&down), Poll: time.Millisecond, Cap: 5 * time.Second,
			Cancelled: func() bool { return cancelled.Load() == 1 }})
	}()
	time.Sleep(20 * time.Millisecond)
	cancelled.Store(1)
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err=%v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("predicate did not end the wait")
	}
}

func TestTriggerMask_ModifierOnlyChord(t *testing.T) {
	for _, c := range []struct {
		name string
		hk   model.Hotkey
		want ModMask
	}{
		{"sided", model.Hotkey{Modifiers: []string{"lctrl", "lshift"}, Key: ""}, ModCtrl | ModShift},
		{"generic", model.Hotkey{Modifiers: []string{"ctrl", "alt"}, Key: ""}, ModCtrl | ModAlt},
		{"three", model.Hotkey{Modifiers: []string{"rctrl", "ralt", "rshift"}, Key: ""}, ModCtrl | ModAlt | ModShift},
		{"win", model.Hotkey{Modifiers: []string{"lctrl", "lwin"}, Key: ""}, ModCtrl | ModWin},
	} {
		if got := TriggerMask(&c.hk); got != c.want {
			t.Errorf("%s: mask %b want %b", c.name, got, c.want)
		}
	}
}

func TestWaitModifiers_ChordRepressBeforeExecutionWaits(t *testing.T) {
	mask := TriggerMask(&model.Hotkey{Modifiers: []string{"lctrl", "lshift"}, Key: ""})
	var down atomic.Uint32 // the chord fired on release: nothing is down yet
	done := make(chan error, 1)
	down.Store(uint32(ModCtrl)) // the user presses Ctrl again before the run starts
	go func() {
		done <- WaitModifiersReleased(context.Background(), mask, ModifierWait{Held: held(&down), Poll: time.Millisecond, Cap: 5 * time.Second})
	}()
	select {
	case err := <-done:
		t.Fatalf("returned while the re-pressed Ctrl was down: %v", err)
	case <-time.After(60 * time.Millisecond):
	}
	down.Store(0)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
