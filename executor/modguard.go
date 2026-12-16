package executor

import (
	"strings"
	"sync"
	"sync/atomic"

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

// HotkeyBinding is one RegisterHotKey binding as the guard needs it to recognise a physical press
// whose modifiers it is suppressing.
type HotkeyBinding struct {
	ID   int
	Mods ModMask
	VK   uint16
}

// FlagsToModMask converts RegisterHotKey fsModifiers (alt 1, ctrl 2, shift 4, win 8; other bits ignored).
func FlagsToModMask(flags uint32) ModMask {
	var m ModMask
	if flags&1 != 0 {
		m |= ModAlt
	}
	if flags&2 != 0 {
		m |= ModCtrl
	}
	if flags&4 != 0 {
		m |= ModShift
	}
	if flags&8 != 0 {
		m |= ModWin
	}
	return m
}

// GuardPlatform is the OS seam of a ModifierGuard.
type GuardPlatform struct {
	// Install synchronously starts the physical-keyboard hook and seeds the guard (Seed) once it is live.
	Install func() error
	// Reinstall unhooks and installs again (same contract as Install).
	Reinstall func() error
	// Probe proves the live hook still sees events (a tagged probe event within a short deadline); nil = skip.
	Probe func() error
	// Send injects the batch as ONE tagged SendInput call and returns how many events went in.
	Send func([]KeyEvent) (int, error)
}

type hotkeyEvent struct {
	id    int
	epoch uint64
}

// ModifierGuard keeps hotkey-started runs from inheriting the trigger's still-held modifiers. It is
// fed every physical keyboard event (HookEvent from its own hook, LockedPhysicalEvent from the
// lock_keyboard hook that may hide events from it) and keeps a ledger of which sided modifiers are
// PHYSICALLY down. Events the app injected itself (tagged, "ours") never touch it; everything else,
// other apps' injected input included, counts as physical.
//
// Engage, at the start of a hotkey run, injects one tagged key-up per trigger modifier that is
// physically down and makes the hook suppress that key's physical events (auto-repeat downs and the
// eventual release) until the release is seen, even if the run is long over. The OS therefore sees
// the modifier released for the whole run, and a script that itself holds Ctrl is not broken when the
// user lets go of the trigger Ctrl.
//
// While a modifier is suppressed the OS cannot match RegisterHotKey combos that need it, so the hook
// matches each physical non-modifier press against the registered bindings itself (full physical
// modifier set), swallows it and dispatches it once through the same path WM_HOTKEY uses.
type ModifierGuard struct {
	p         GuardPlatform
	installMu sync.Mutex
	mu        sync.Mutex
	live      bool
	sending   bool
	down      [len(guardKeys)]bool
	swallow   [len(guardKeys)]bool
	repressed [len(guardKeys)]bool
	keySwal   [256]bool // physical non-modifier presses the guard swallowed, until their up
	kdown     [256]bool // non-modifier keys physically down (a down while set is an auto-repeat)
	bindings  atomic.Pointer[[]HotkeyBinding]
	events    chan hotkeyEvent
	epoch     func() uint64
}

// NewModifierGuardWith builds a guard on a platform seam (tests use fakes).
func NewModifierGuardWith(p GuardPlatform) *ModifierGuard { return &ModifierGuard{p: p} }

// SetBindings publishes the current RegisterHotKey bindings (a copy is kept; call it on every change).
func (g *ModifierGuard) SetBindings(b []HotkeyBinding) {
	cp := append([]HotkeyBinding(nil), b...)
	g.bindings.Store(&cp)
}

// SetDispatch routes hook-matched presses to fire (the Manager's WM_HOTKEY path). The hook never
// blocks on it: events go through a small buffer to one goroutine, stamped with epoch() at detection.
func (g *ModifierGuard) SetDispatch(epoch func() uint64, fire func(id int, epoch uint64)) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.events != nil {
		return
	}
	g.epoch = epoch
	ch := make(chan hotkeyEvent, 16)
	g.events = ch
	go func() {
		for e := range ch {
			fire(e.id, e.epoch)
		}
	}()
}

// Seed sets the ledger from the OS state right after the hook went live.
func (g *ModifierGuard) Seed(isDown func(vk uint16) bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for i := range guardKeys {
		g.down[i], g.swallow[i], g.repressed[i] = isDown(guardKeys[i].vk), false, false
	}
	g.keySwal, g.kdown = [256]bool{}, [256]bool{}
	g.live = true
}

// Invalidate marks the hook lost: the ledger and every suppression are dropped, so nothing stale is
// ever acted on, and the next Engage must reinstall.
func (g *ModifierGuard) Invalidate() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.live, g.sending = false, false
	g.down, g.swallow, g.repressed = [len(guardKeys)]bool{}, [len(guardKeys)]bool{}, [len(guardKeys)]bool{}
	g.keySwal, g.kdown = [256]bool{}, [256]bool{}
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

func unavailable(detail string) *RunError {
	return &RunError{Code: ErrCodeGuardUnavailable, Detail: detail, Message: "modifier guard unavailable: " + detail}
}

// verify proves the hook is alive; on a miss it reinstalls once and checks again, else fails closed.
func (g *ModifierGuard) verify() error {
	if g.p.Probe == nil {
		return nil
	}
	err := g.p.Probe()
	if err == nil {
		return nil
	}
	g.installMu.Lock()
	defer g.installMu.Unlock()
	g.Invalidate()
	if g.p.Reinstall == nil {
		return unavailable("hook lost: " + err.Error())
	}
	if rerr := g.p.Reinstall(); rerr != nil {
		return unavailable("hook lost (" + err.Error() + "), reinstall failed: " + rerr.Error())
	}
	if perr := g.p.Probe(); perr != nil {
		return unavailable("hook lost (" + err.Error() + "), still silent after reinstall: " + perr.Error())
	}
	return nil
}

// HookEvent is called by the guard's own hook for every keyboard event. It reports whether the event
// must be swallowed. Tagged (ours) events and anything unrelated to a suppression are never swallowed.
func (g *ModifierGuard) HookEvent(vk uint16, down, ours bool) bool {
	if ours {
		return false
	}
	swallow, id, fire := g.event(vk, down, true)
	if fire {
		g.emit(id)
	}
	return swallow
}

// LockedPhysicalEvent feeds a physical event the lock_keyboard hook is about to block, so the ledger
// and the suppressions see releases even under a lock. It dispatches and swallows nothing.
func (g *ModifierGuard) LockedPhysicalEvent(vk uint16, down bool) { g.event(vk, down, false) }

func (g *ModifierGuard) emit(id int) {
	var epoch uint64
	if g.epoch != nil {
		epoch = g.epoch()
	}
	select {
	case g.events <- hotkeyEvent{id: id, epoch: epoch}:
	default:
	}
}

func (g *ModifierGuard) event(vk uint16, down, match bool) (swallow bool, id int, fire bool) {
	i := guardSlot(vk)
	if i < 0 && vk > 255 {
		return false, 0, false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if i >= 0 {
		if g.swallow[i] {
			if !down {
				g.swallow[i], g.down[i] = false, false
			}
			return true, 0, false
		}
		g.down[i] = down
		if g.sending && down {
			g.repressed[i] = true
		}
		return false, 0, false
	}
	if !down {
		was := g.keySwal[vk]
		g.keySwal[vk], g.kdown[vk] = false, false
		return was, 0, false
	}
	repeat := g.kdown[vk]
	g.kdown[vk] = true
	if g.keySwal[vk] {
		return true, 0, false
	}
	if !match || g.events == nil {
		return false, 0, false
	}
	var phys ModMask
	suppressed := false
	for k := range guardKeys {
		if g.down[k] {
			phys |= guardKeys[k].mask
		}
		suppressed = suppressed || g.swallow[k]
	}
	if !suppressed {
		return false, 0, false
	}
	if bp := g.bindings.Load(); bp != nil {
		for _, b := range *bp {
			if b.VK == vk && b.Mods == phys {
				g.keySwal[vk] = true
				return true, b.ID, !repeat
			}
		}
	}
	return false, 0, false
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

// Engage releases the physically held modifiers of mask before the run injects anything. The decision
// (which keys are held, and so suppressed) is taken under the ledger's mutex; SendInput runs after it
// is released. It returns nil when nothing was held or the release went through, a *RunError
// otherwise (the run must not inject then).
func (g *ModifierGuard) Engage(mask ModMask) error {
	if mask == 0 {
		return nil
	}
	if err := g.Ensure(); err != nil {
		if re, ok := err.(*RunError); ok {
			return re
		}
		return unavailable(err.Error())
	}
	if err := g.verify(); err != nil {
		return err
	}
	var vks []uint16
	var slots []int
	g.mu.Lock()
	g.sending = true
	g.repressed = [len(guardKeys)]bool{}
	for i := range guardKeys {
		if mask&guardKeys[i].mask != 0 && g.down[i] && !g.swallow[i] {
			g.swallow[i] = true
			vks, slots = append(vks, guardKeys[i].vk), append(slots, i)
		}
	}
	g.mu.Unlock()
	if len(vks) == 0 {
		g.mu.Lock()
		g.sending = false
		g.mu.Unlock()
		return nil
	}
	if err := g.release(vks, slots); err != nil {
		return err
	}
	g.mu.Lock()
	g.sending = false
	var again []uint16
	var againSlots []int
	for _, i := range slots {
		if g.repressed[i] && g.down[i] {
			g.swallow[i] = true
			again, againSlots = append(again, guardKeys[i].vk), append(againSlots, i)
		}
		g.repressed[i] = false
	}
	g.mu.Unlock()
	if len(again) > 0 {
		// pressed again between the decision and the batch: the OS may have it down after our key-up
		return g.release(again, againSlots)
	}
	return nil
}

func (g *ModifierGuard) release(vks []uint16, slots []int) error {
	batch := ReleaseBatch(vks)
	n, err := g.p.Send(batch)
	if err == nil && n == len(batch) {
		return nil
	}
	g.mu.Lock()
	for _, i := range slots {
		g.swallow[i] = false
	}
	g.sending = false
	g.mu.Unlock()
	detail := "SendInput accepted " + itoa(n) + " of " + itoa(len(batch)) + " events"
	if err != nil {
		detail += ": " + err.Error()
	}
	return &RunError{Code: ErrCodeGuardRelease, Detail: detail, Message: "could not release the trigger modifiers: " + detail}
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
