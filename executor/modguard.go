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

// GuardKeyExtended reports whether a guard-injected event for vk carries KEYEVENTF_EXTENDEDKEY. Only
// the right-hand Ctrl/Alt and the Win keys are extended keys: flagging VK_LCONTROL/VK_LMENU as extended
// makes Windows read the 0xE0-prefixed scan code as the RIGHT key, so the left key would stay down.
func GuardKeyExtended(vk uint16) bool {
	switch vk {
	case 0xA3, 0xA5, 0x5B, 0x5C:
		return true
	}
	return false
}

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

type dispatcher struct {
	epoch func() uint64
	fire  func(id int, epoch uint64)
}

// PhysEvent is one keyboard event as the single hook pipeline sees it.
type PhysEvent struct {
	VK       uint16
	Down     bool
	Ours     bool // injected by this app (tagged): never physical
	Injected bool // flagged injected by the OS (any app); the keyboard lock lets those through
}

// maxReleaseBatches bounds the corrective batches of one Engage when the user keeps re-pressing a
// modifier while it is being released.
const maxReleaseBatches = 3

// ModifierGuard keeps hotkey-started runs from inheriting the trigger's still-held modifiers. It is
// the ONE low-level keyboard pipeline of the app: Pipeline sees every keyboard event and keeps a
// ledger of which sided modifiers are PHYSICALLY down. Events the app injected itself (tagged,
// "ours") never touch it; everything else, other apps' injected input included, counts as physical.
//
// Engage, at the start of a hotkey run, injects one tagged key-up per trigger modifier that is
// physically down and makes the pipeline suppress that key's physical events (auto-repeat downs and
// the eventual release) until the release is seen, even if the run is long over. The OS therefore
// sees the modifier released for the whole run, and a script that itself holds Ctrl is not broken when
// the user lets go of the trigger Ctrl.
//
// While a modifier is suppressed the OS cannot match RegisterHotKey combos that need it, so the
// pipeline matches each physical non-modifier press against the registered bindings itself (full
// physical modifier set), swallows it and dispatches it once through the same path WM_HOTKEY uses.
//
// lock_keyboard is a flag on this pipeline (SetLocked), not a second hook, so its blocking, the
// emergency RCtrl toggle and the suppressions can never disagree about ordering.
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
	fired     [256]bool // non-modifier keys whose current physical press already triggered a hotkey
	bindings  atomic.Pointer[[]HotkeyBinding]

	locked atomic.Bool
	rctrl  repeatFilter

	disp     atomic.Pointer[dispatcher]
	qmu      sync.Mutex
	queue    []hotkeyEvent
	notify   chan struct{}
	consumer sync.Once
}

// NewModifierGuardWith builds a guard on a platform seam (tests use fakes).
func NewModifierGuardWith(p GuardPlatform) *ModifierGuard {
	return &ModifierGuard{p: p, notify: make(chan struct{}, 1)}
}

// SetBindings publishes the current RegisterHotKey bindings (a copy is kept; call it on every change).
func (g *ModifierGuard) SetBindings(b []HotkeyBinding) {
	cp := append([]HotkeyBinding(nil), b...)
	g.bindings.Store(&cp)
}

// SetDispatch routes pipeline-matched presses to fire (the Manager's WM_HOTKEY path), stamped with
// epoch() at detection (epoch must not take locks: it runs inside the hook). It can be called again to
// replace the target; presses are queued without a bound and delivered in order by one goroutine.
func (g *ModifierGuard) SetDispatch(epoch func() uint64, fire func(id int, epoch uint64)) {
	g.disp.Store(&dispatcher{epoch: epoch, fire: fire})
	g.consumer.Do(func() {
		go func() {
			for range g.notify {
				g.qmu.Lock()
				batch := g.queue
				g.queue = nil
				g.qmu.Unlock()
				for _, e := range batch {
					if d := g.disp.Load(); d != nil {
						d.fire(e.id, e.epoch)
					}
				}
			}
		}()
	})
}

// SetLocked turns the keyboard lock on or off: while on, physical events are blocked after they have
// updated the ledger (and RCtrl has been offered to the emergency toggle).
func (g *ModifierGuard) SetLocked(on bool) {
	if on {
		g.rctrl.reset()
	}
	g.locked.Store(on)
}

// Seed sets the ledger from the OS state right after the hook went live.
func (g *ModifierGuard) Seed(isDown func(vk uint16) bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for i := range guardKeys {
		g.down[i], g.swallow[i], g.repressed[i] = isDown(guardKeys[i].vk), false, false
	}
	g.keySwal, g.kdown, g.fired = [256]bool{}, [256]bool{}, [256]bool{}
	g.live = true
}

// Invalidate marks the hook lost: the ledger and every suppression are dropped, so nothing stale is
// ever acted on, and the next Engage must reinstall.
func (g *ModifierGuard) Invalidate() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.live, g.sending = false, false
	g.down, g.swallow, g.repressed = [len(guardKeys)]bool{}, [len(guardKeys)]bool{}, [len(guardKeys)]bool{}
	g.keySwal, g.kdown, g.fired = [256]bool{}, [256]bool{}, [256]bool{}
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

// verify proves the hook is alive. On a miss the ledger is unknown: everything is invalidated, the hook
// is reinstalled once for the NEXT run, and THIS run fails closed whether or not the reinstall worked.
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
	detail := "hook lost: " + err.Error()
	if g.p.Reinstall == nil {
		return unavailable(detail)
	}
	if rerr := g.p.Reinstall(); rerr != nil {
		detail += "; reinstall failed: " + rerr.Error()
	}
	return unavailable(detail)
}

// HookEvent is the pipeline without the keyboard lock, for a non-tagged event (ours reports tagged ones).
func (g *ModifierGuard) HookEvent(vk uint16, down, ours bool) bool {
	return g.Pipeline(PhysEvent{VK: vk, Down: down, Ours: ours, Injected: true}, nil)
}

// Pipeline is the single keyboard hook body. Order is fixed: (1) our own tagged events pass untouched;
// (2) the physical ledger is updated; (3) under the keyboard lock a physical RCtrl is offered to
// emergency (once per press) and the event is blocked, with no hotkey dispatch; (4) otherwise the
// suppression / swallow / same-hold combo match decides. It reports whether to swallow the event.
func (g *ModifierGuard) Pipeline(ev PhysEvent, emergency func()) bool {
	if ev.Ours {
		return false
	}
	if !ev.Injected && g.locked.Load() {
		g.event(ev.VK, ev.Down, false)
		if ev.VK == 0xA3 && g.rctrl.onKey(ev.Down) && emergency != nil {
			emergency()
		}
		return true
	}
	swallow, id, fire := g.event(ev.VK, ev.Down, true)
	if fire {
		g.emit(id)
	}
	return swallow
}

func (g *ModifierGuard) emit(id int) {
	d := g.disp.Load()
	if d == nil {
		return
	}
	var epoch uint64
	if d.epoch != nil {
		epoch = d.epoch()
	}
	g.qmu.Lock()
	g.queue = append(g.queue, hotkeyEvent{id: id, epoch: epoch})
	g.qmu.Unlock()
	select {
	case g.notify <- struct{}{}:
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
		g.keySwal[vk], g.kdown[vk], g.fired[vk] = false, false, false
		return was, 0, false
	}
	repeat := g.kdown[vk]
	g.kdown[vk] = true
	if g.keySwal[vk] {
		return true, 0, false
	}
	if !match || g.disp.Load() == nil {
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
				g.fired[vk] = g.fired[vk] || !repeat
				return true, b.ID, !repeat
			}
		}
	}
	return false, 0, false
}

// AcceptPress is the once-per-physical-press gate for a WM_HOTKEY of the non-modifier key vk: the first
// one of a press passes, further ones before that key's physical release are dropped. MOD_NOREPEAT alone
// does not do this for repeated down events injected while the key is still down (Windows CI showed a
// second WM_HOTKEY), and an app-side gate does not depend on how the OS tells repeats apart. While the
// hook is not live, or the key is already released (a tap whose up the hook saw before WM_HOTKEY was
// handled), nothing is remembered and the press is accepted.
func (g *ModifierGuard) AcceptPress(vk uint16) bool {
	if vk > 255 {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.live || !g.kdown[vk] {
		return true
	}
	if g.fired[vk] {
		return false
	}
	g.fired[vk] = true
	return true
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
// is released. Re-presses seen while a batch is in flight are released again, for at most
// maxReleaseBatches batches in total; a modifier that is still being re-pressed after that fails the
// run. It returns nil when nothing was held or the release went through, a *RunError otherwise (the run
// must not inject then).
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
	var pending []int
	g.mu.Lock()
	g.sending = true
	g.repressed = [len(guardKeys)]bool{}
	for i := range guardKeys {
		if mask&guardKeys[i].mask != 0 && g.down[i] && !g.swallow[i] {
			g.swallow[i] = true
			pending = append(pending, i)
		}
	}
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		g.sending = false
		g.mu.Unlock()
	}()
	var all []int
	for batchNo := 1; len(pending) > 0; batchNo++ {
		all = append(all, pending...)
		vks := make([]uint16, len(pending))
		for k, i := range pending {
			vks[k] = guardKeys[i].vk
		}
		batch := ReleaseBatch(vks)
		n, err := g.p.Send(batch)
		if err != nil || n != len(batch) {
			detail := "SendInput accepted " + itoa(n) + " of " + itoa(len(batch)) + " events"
			if err != nil {
				detail += ": " + err.Error()
			}
			return g.releaseFailed(all, detail)
		}
		g.mu.Lock()
		pending = pending[:0:0]
		for _, i := range all {
			if g.repressed[i] && g.down[i] {
				g.swallow[i] = true
				pending = append(pending, i)
			}
			g.repressed[i] = false
		}
		g.mu.Unlock()
		if len(pending) > 0 && batchNo == maxReleaseBatches {
			return g.releaseFailed(pending, "a modifier kept being pressed again during the release")
		}
	}
	return nil
}

func (g *ModifierGuard) releaseFailed(slots []int, detail string) error {
	g.mu.Lock()
	for _, i := range slots {
		g.swallow[i] = false
	}
	g.mu.Unlock()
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
