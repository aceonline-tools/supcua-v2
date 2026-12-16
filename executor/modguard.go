package executor

import (
	"strings"
	"sync"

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

// RunError codes of a hotkey run that could not start because the held-modifier guard failed.
const (
	ErrCodeGuardUnavailable = "modifier_guard_unavailable"
	ErrCodeGuardRelease     = "modifier_release_failed"
)

var modifierNames = map[string]ModMask{
	"ctrl": ModCtrl, "lctrl": ModCtrl, "rctrl": ModCtrl,
	"alt": ModAlt, "lalt": ModAlt, "ralt": ModAlt,
	"shift": ModShift, "lshift": ModShift, "rshift": ModShift,
	"win": ModWin, "lwin": ModWin, "rwin": ModWin,
}

// TriggerMask is the modifier set to release for a run started by hk: its Modifiers, minus the
// family of its own key (a bare-modifier hotkey has no modifiers and never releases anything). Nil = none.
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

// ScriptTriggerMask is TriggerMask of the hotkey that starts script in its hotkey mode.
func ScriptTriggerMask(s model.Script) ModMask {
	switch s.HotkeyMode {
	case model.HotkeyModeToggle:
		return TriggerMask(s.ToggleHotkey)
	case model.HotkeyModeSeparate:
		return TriggerMask(s.StartHotkey)
	}
	return 0
}

// vkUnassigned is a virtual key no application binds. A tagged tap of it before an Alt/Win key-up
// makes Windows treat the Alt/Win press as "used with another key", so releasing it alone does not
// open the window menu / Start menu.
const vkUnassigned uint16 = 0xE8

// KeyEvent is one keyboard event of an injected batch.
type KeyEvent struct {
	VK uint16
	Up bool
}

// guardKeys are the sided modifier keys the guard tracks, in release order.
var guardKeys = [...]struct {
	vk   uint16
	mask ModMask
}{
	{0xA2, ModCtrl}, {0xA3, ModCtrl},
	{0xA0, ModShift}, {0xA1, ModShift},
	{0xA4, ModAlt}, {0xA5, ModAlt},
	{0x5B, ModWin}, {0x5C, ModWin},
}

func guardSlot(vk uint16) int {
	for i := range guardKeys {
		if guardKeys[i].vk == vk {
			return i
		}
	}
	return -1
}

// ReleaseBatch is the single SendInput batch that releases the given sided modifier keys. When it
// releases Alt or Win it starts with a tap of the unassigned key (see vkUnassigned).
func ReleaseBatch(vks []uint16) []KeyEvent {
	var batch []KeyEvent
	for _, vk := range vks {
		if i := guardSlot(vk); i >= 0 && (guardKeys[i].mask == ModAlt || guardKeys[i].mask == ModWin) {
			batch = append(batch, KeyEvent{VK: vkUnassigned}, KeyEvent{VK: vkUnassigned, Up: true})
			break
		}
	}
	for _, vk := range vks {
		batch = append(batch, KeyEvent{VK: vk, Up: true})
	}
	return batch
}

// GuardPlatform is the OS seam of a ModifierGuard.
type GuardPlatform struct {
	// Install synchronously starts the physical-keyboard hook (idempotent) and reports readiness.
	Install func() error
	// Send injects the batch as ONE tagged SendInput call and returns how many events went in.
	Send func([]KeyEvent) (int, error)
	// StillDown optionally confirms a ledger-down key against the OS before it is released (nil = trust the ledger).
	StillDown func(vk uint16) bool
}

// ModifierGuard keeps hotkey-started runs from inheriting the trigger's still-held modifiers. It is
// fed every keyboard event of a low-level hook (HookEvent) and keeps a ledger of which sided
// modifiers are PHYSICALLY down: events the app injected itself (ours) never touch it, everything
// else, other apps' injected input included, counts as physical.
//
// Engage, at the start of a hotkey run, injects one tagged key-up per trigger modifier that is
// physically down and then makes HookEvent swallow that key's physical events (auto-repeat downs and
// the eventual release) until the release is seen, even if the run is long over. The OS therefore
// sees the modifier released for the whole run, and a script that itself holds Ctrl is not broken
// when the user lets go of the trigger Ctrl.
type ModifierGuard struct {
	p         GuardPlatform
	installMu sync.Mutex
	mu        sync.Mutex
	live      bool
	down      [len(guardKeys)]bool
	swallow   [len(guardKeys)]bool
}

// NewModifierGuardWith builds a guard on a platform seam (tests use fakes).
func NewModifierGuardWith(p GuardPlatform) *ModifierGuard { return &ModifierGuard{p: p} }

// Seed sets the ledger from the OS state right after the hook went live.
func (g *ModifierGuard) Seed(isDown func(vk uint16) bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for i := range guardKeys {
		g.down[i] = isDown(guardKeys[i].vk)
	}
	g.live = true
}

// Ensure installs the hook if it is not live yet. A failure is returned, never swallowed.
func (g *ModifierGuard) Ensure() error {
	g.installMu.Lock()
	defer g.installMu.Unlock()
	g.mu.Lock()
	live := g.live
	g.mu.Unlock()
	if live {
		return nil
	}
	if g.p.Install == nil {
		return errNoHook
	}
	return g.p.Install()
}

var errNoHook = &RunError{Code: ErrCodeGuardUnavailable, Message: "no keyboard hook on this platform"}

// HookEvent is called by the hook for every keyboard event. It reports whether the event must be
// swallowed. Tagged (ours) and non-modifier events are never swallowed.
func (g *ModifierGuard) HookEvent(vk uint16, down, ours bool) bool {
	i := guardSlot(vk)
	if i < 0 || ours {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.swallow[i] {
		if !down {
			g.swallow[i], g.down[i] = false, false
		}
		return true
	}
	g.down[i] = down
	return false
}

// PhysicalDown reports the ledger state of a sided modifier; ok is false while the hook is not live.
func (g *ModifierGuard) PhysicalDown(vk uint16) (down, ok bool) {
	i := guardSlot(vk)
	if i < 0 {
		return false, false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.down[i], g.live
}

// Engage releases the physically held modifiers of mask before the run injects anything. It
// returns nil when nothing was held or the release went through, a *RunError otherwise (the run must
// not inject then).
func (g *ModifierGuard) Engage(mask ModMask) error {
	if mask == 0 {
		return nil
	}
	if err := g.Ensure(); err != nil {
		re, ok := err.(*RunError)
		if !ok {
			re = &RunError{Code: ErrCodeGuardUnavailable, Detail: err.Error(), Message: "modifier guard unavailable: " + err.Error()}
		}
		return re
	}
	g.mu.Lock()
	var cand []int
	for i := range guardKeys {
		if mask&guardKeys[i].mask != 0 && g.down[i] {
			cand = append(cand, i)
		}
	}
	g.mu.Unlock()
	if g.p.StillDown != nil {
		kept := cand[:0]
		for _, i := range cand {
			if g.p.StillDown(guardKeys[i].vk) {
				kept = append(kept, i)
			}
		}
		cand = kept
	}
	var vks []uint16
	var slots []int
	g.mu.Lock()
	for _, i := range cand {
		if g.down[i] {
			g.swallow[i] = true
			vks, slots = append(vks, guardKeys[i].vk), append(slots, i)
		}
	}
	g.mu.Unlock()
	if len(vks) == 0 {
		return nil
	}
	batch := ReleaseBatch(vks)
	n, err := g.p.Send(batch)
	if err != nil || n != len(batch) {
		g.mu.Lock()
		for _, i := range slots {
			g.swallow[i] = false
		}
		g.mu.Unlock()
		detail := "SendInput accepted " + itoa(n) + " of " + itoa(len(batch)) + " events"
		if err != nil {
			detail += ": " + err.Error()
		}
		return &RunError{Code: ErrCodeGuardRelease, Detail: detail, Message: "could not release the trigger modifiers: " + detail}
	}
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for ; n > 0; n /= 10 {
		i--
		b[i] = byte('0' + n%10)
	}
	return string(b[i:])
}
