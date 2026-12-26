package executor

import (
	"context"
	"strings"
	"time"

	"github.com/yanmad27/supcua-v2/model"
)

// ModMask is a set of modifier families (either side of the key counts).
type ModMask uint8

const (
	ModCtrl ModMask = 1 << iota
	ModAlt
	ModShift
	ModWin
)

// ErrCodeModifiersHeld is the RunError code of a run aborted because the trigger's modifiers
// were still held when the wait cap expired.
const ErrCodeModifiersHeld = "modifiers_held"

// Modifier-release wait tuning (modifier-only hotkeys). The cap aborts the run instead of starting it: starting while a
// modifier is still down would deliver the script's keys as Ctrl+x / Alt+x, which in a game can
// fire unrelated commands, whereas an abort is visible and costs one re-trigger.
const (
	ModifierWaitCap  = 3 * time.Second
	ModifierPollStep = 10 * time.Millisecond
)

// ModifierWait configures WaitModifiersReleased. Zero fields take the defaults.
type ModifierWait struct {
	Held      func(mask ModMask) ModMask // subset of mask currently down; nil = platform probe
	Cap       time.Duration
	Poll      time.Duration
	Cancelled func() bool // polled every step; true aborts with context.Canceled
}

var modifierNames = map[string]ModMask{
	"ctrl": ModCtrl, "lctrl": ModCtrl, "rctrl": ModCtrl,
	"alt": ModAlt, "lalt": ModAlt, "ralt": ModAlt,
	"shift": ModShift, "lshift": ModShift, "rshift": ModShift,
	"win": ModWin, "lwin": ModWin, "rwin": ModWin,
}

// TriggerMask is the modifier set to wait out for a run started by hk: its Modifiers, minus the
// family of its own key (a bare-modifier hotkey has no modifiers and never waits). Nil = none.
func TriggerMask(hk *model.Hotkey) ModMask {
	if hk == nil {
		return 0
	}
	var m ModMask
	for _, n := range hk.Modifiers {
		m |= modifierNames[strings.ToLower(strings.TrimSpace(n))]
	}
	return m &^ modifierNames[strings.ToLower(strings.TrimSpace(hk.Key))]
}

// ScriptTriggerHotkey is the hotkey that starts script in its hotkey mode (nil if none).
func ScriptTriggerHotkey(s model.Script) *model.Hotkey {
	switch s.HotkeyMode {
	case model.HotkeyModeToggle:
		return s.ToggleHotkey
	case model.HotkeyModeSeparate:
		return s.StartHotkey
	}
	return nil
}

// ScriptTriggerMask is TriggerMask of the hotkey that starts script in its hotkey mode.
func ScriptTriggerMask(s model.Script) ModMask { return TriggerMask(ScriptTriggerHotkey(s)) }

// IsCombo reports a modifier+key hotkey, which fires on the key-down and is neutralised at
// injection time (ExecuteNeutralized); a modifier-only hotkey fires on release and still waits.
func IsCombo(hk *model.Hotkey) bool { return hk != nil && strings.TrimSpace(hk.Key) != "" }

// WaitModifiersReleased blocks until none of mask is physically down. It returns nil when released
// (or mask is empty), ctx.Err()/context.Canceled when ctx or Cancelled ends the wait, and a
// *RunError (ErrCodeModifiersHeld) when the cap expires. It injects nothing.
func WaitModifiersReleased(ctx context.Context, mask ModMask, w ModifierWait) error {
	if mask == 0 {
		return nil
	}
	held, capD, poll := w.Held, w.Cap, w.Poll
	if held == nil {
		held = platformModifiersHeld
	}
	if capD <= 0 {
		capD = ModifierWaitCap
	}
	if poll <= 0 {
		poll = ModifierPollStep
	}
	deadline := time.NewTimer(capD)
	defer deadline.Stop()
	tick := time.NewTicker(poll)
	defer tick.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if w.Cancelled != nil && w.Cancelled() {
			return context.Canceled
		}
		if held(mask) == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			if err := ctx.Err(); err != nil {
				return err
			}
			if w.Cancelled != nil && w.Cancelled() {
				return context.Canceled
			}
			if held(mask) == 0 {
				return nil
			}
			return &RunError{Code: ErrCodeModifiersHeld, Message: "trigger modifiers still held after " + capD.String()}
		case <-tick.C:
		}
	}
}
