package executor

import (
	"log"
	"slices"
	"sync"

	"github.com/yanmad27/supcua-v2/diag"
)

// MouseButton names a mouse button in a RawEvent; 0 means the event is not a mouse event.
type MouseButton uint8

const (
	MouseLeft MouseButton = iota + 1
	MouseRight
)

// RawEvent is one entry of a single SendInput batch: a named key (resolved by the driver), a raw
// virtual key, or a mouse button.
type RawEvent struct {
	Key   string
	VK    uint16
	Mouse MouseButton
	Up    bool
}

// ModifierDriver is the thin platform layer under the neutraliser.
type ModifierDriver interface {
	// Held reports the sided modifier VKs of mask the user (or the script) holds down.
	Held(mask ModMask) []uint16
	// Physical reports whether the USER holds the sided modifier vk, not counting anything injected;
	// known is false when nothing can tell. It already covers every user event before a returned Send.
	Physical(vk uint16) (held, known bool)
	// Send injects events as ONE batch; nothing from the user can interleave. It fails, injecting
	// nothing, only when a named key is unknown; a SendInput failure is logged (like the plain path).
	Send(events []RawEvent) error
	// DownKeys lists the sided keys that are down now (generic 0x10-0x12 and mouse buttons left out).
	DownKeys() []uint16
	// ArmRelease makes the keyboard-lock hook let the first physical release of each key through;
	// ClearRelease forgets what is left.
	ArmRelease(vks []uint16)
	ClearRelease()
}

// releasePass is the set of keys whose next physical key-up a keyboard lock must let through:
// the keys the user was holding when the lock started (a combo run starts with its trigger keys
// still down), so the lock does not leave them logically down. Safe for the hook thread.
type releasePass struct {
	mu  sync.Mutex
	vks map[uint16]bool
}

func (p *releasePass) Arm(vks []uint16) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.vks = make(map[uint16]bool, len(vks))
	for _, vk := range vks {
		p.vks[vk] = true
	}
}

// Add arms more keys without forgetting the armed ones.
func (p *releasePass) Add(vks []uint16) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.vks == nil {
		p.vks = make(map[uint16]bool, len(vks))
	}
	for _, vk := range vks {
		p.vks[vk] = true
	}
}

// Take reports whether vk's release is to pass, and removes it: only the first one passes.
func (p *releasePass) Take(vk uint32) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if vk > 0xFFFF || !p.vks[uint16(vk)] {
		return false
	}
	delete(p.vks, uint16(vk))
	return true
}

func (p *releasePass) Clear() {
	p.mu.Lock()
	p.vks = nil
	p.mu.Unlock()
}

// vkDummy is the unassigned key tapped around Alt/Win so their release is not taken for a lone
// tap (menu bar, Start menu).
const vkDummy uint16 = 0xE8

var sidedModifiers = []struct {
	vk   uint16
	mask ModMask
}{
	{0xA2, ModCtrl}, {0xA3, ModCtrl}, {0xA4, ModAlt}, {0xA5, ModAlt},
	{0xA0, ModShift}, {0xA1, ModShift}, {0x5B, ModWin}, {0x5C, ModWin},
}

// modifierKeyVK maps a script key name to the sided VK it presses (generic names are the left key).
var modifierKeyVK = map[string]uint16{
	"ctrl": 0xA2, "lctrl": 0xA2, "rctrl": 0xA3,
	"alt": 0xA4, "lalt": 0xA4, "ralt": 0xA5,
	"shift": 0xA0, "lshift": 0xA0, "rshift": 0xA1,
	"win": 0x5B, "lwin": 0x5B, "rwin": 0x5C,
}

func modifierFamily(vk uint16) ModMask {
	for _, m := range sidedModifiers {
		if m.vk == vk {
			return m.mask
		}
	}
	return 0
}

func needsMaskTap(vks []uint16) bool {
	for _, vk := range vks {
		if modifierFamily(vk)&(ModAlt|ModWin) != 0 {
			return true
		}
	}
	return false
}

// BuildBatch returns the one-batch sequence that delivers input without the lifted modifiers and
// leaves restore down again: [tap] lift-ups, input, restore-downs [tap]. The tap (a dummy key
// down and up) is added when tap is set or Alt/Win is lifted; it keeps the modifier changes from
// completing a modifier-only gesture (menu bar, Start menu, Ctrl+Shift layout switch). A nil
// input lifts and restores only.
func BuildBatch(lift []uint16, input *RawEvent, restore []uint16, tap bool) []RawEvent {
	var ev []RawEvent
	tap = tap || needsMaskTap(lift) || needsMaskTap(restore)
	addTap := func() {
		if tap {
			ev = append(ev, RawEvent{VK: vkDummy}, RawEvent{VK: vkDummy, Up: true})
		}
	}
	addTap()
	for _, vk := range lift {
		ev = append(ev, RawEvent{VK: vk, Up: true})
	}
	if input != nil {
		ev = append(ev, *input)
	}
	for _, vk := range restore {
		ev = append(ev, RawEvent{VK: vk})
	}
	addTap()
	return ev
}

// neutraliser wraps the real input simulator for a run started by a modifier+key hotkey whose
// modifiers are still held. Every injected key-down, modifier key-up and mouse-button-down goes
// out in one batch that lifts the held trigger modifiers (except families the script holds
// itself) and puts them back, so the script's input arrives clean while the user's next Ctrl+key
// still finds Ctrl down. The lift lasts one event, never a whole stroke. Everything else passes
// through untouched. The user may release a modifier between the probe and the restore, so after
// each batch settle puts what was restored back to what the user really holds.
type neutraliser struct {
	InputSimulatorInterface
	mask     ModMask
	drv      ModifierDriver
	own      map[uint16]bool // sided masked modifiers the script itself holds down
	userHeld map[uint16]bool // ... and whether the user held them when the script pressed them
	held     map[uint16]bool // every modifier the script holds down (masked or not)
	locked   bool            // this run started a keyboard lock
}

func newNeutraliser(inner InputSimulatorInterface, mask ModMask, drv ModifierDriver) *neutraliser {
	return &neutraliser{InputSimulatorInterface: inner, mask: mask, drv: drv, own: map[uint16]bool{}, held: map[uint16]bool{}, userHeld: map[uint16]bool{}}
}

func (n *neutraliser) ownFamilies() ModMask {
	var f ModMask
	for vk := range n.own {
		f |= modifierFamily(vk)
	}
	return f
}

func (n *neutraliser) maskedModifier(name string) (uint16, bool) {
	vk, ok := modifierKeyVK[name]
	return vk, ok && modifierFamily(vk)&n.mask != 0
}

// inject sends input in a neutralising batch, or reports false when no trigger modifier needs
// lifting and the caller injects it the plain way (byte-for-byte what an un-neutralised run does).
// family is the modifier family input itself changes (0 for other input); the script's own
// families and that one are not lifted.
func (n *neutraliser) inject(input RawEvent, family ModMask) (bool, error) {
	return n.send(input, family, false)
}

// send is inject with one more option: force sends the event through the driver even when
// nothing needs lifting (a batch of one). Script modifier presses and releases always go that
// way, so a key's down and up use one encoding and left Ctrl/Alt never act as their right twins.
func (n *neutraliser) send(input RawEvent, family ModMask, force bool) (bool, error) {
	keep := n.ownFamilies() | family
	var lift []uint16
	for _, vk := range n.drv.Held(n.mask) {
		if modifierFamily(vk)&keep == 0 {
			lift = append(lift, vk)
		}
	}
	if len(lift) == 0 {
		if !force {
			return false, nil
		}
		diag.SetPath(diag.PathScriptKey)
		return true, n.drv.Send([]RawEvent{input})
	}
	diag.SetPath(diag.PathBatch)
	err := n.drv.Send(BuildBatch(lift, &input, lift, family != 0 || len(n.held) > 0))
	n.settle(lift, true)
	return true, err
}

// settle makes the injected state (down) of vks match the user's hand. A release that comes after the
// injected event needs nothing: Windows applies it by itself. One that came before it was undone by it
// and is repeated here. The loop repeats only if the user moved the key again meanwhile.
func (n *neutraliser) settle(vks []uint16, down bool) {
	for _, vk := range vks {
		for cur := down; ; cur = !cur {
			held, known := n.drv.Physical(vk)
			diag.Decision(diag.DecSettle, vk, held, known, cur)
			if !known || held == cur {
				break
			}
			diag.SetPath(diag.PathSettle)
			_ = n.drv.Send([]RawEvent{{VK: vk, Up: cur}})
		}
	}
}

// finish releases the modifiers the script still holds when its run ends, normally or not.
func (n *neutraliser) finish() {
	for _, m := range sidedModifiers {
		if !n.held[m.vk] {
			continue
		}
		delete(n.held, m.vk)
		skip := n.userHeld[m.vk]
		held, known := n.drv.Physical(m.vk)
		if known {
			skip = held
		}
		if skip {
			diag.Decision(diag.DecFinishSkip, m.vk, held, known, false)
			continue
		}
		diag.Decision(diag.DecFinishLift, m.vk, held, known, false)
		diag.SetPath(diag.PathFinish)
		_ = n.drv.Send([]RawEvent{{VK: m.vk, Up: true}})
		n.settle([]uint16{m.vk}, false)
	}
}

func (n *neutraliser) KeyDown(name string) error {
	vk, isMod := modifierKeyVK[name]
	if isMod {
		n.held[vk] = true
	}
	if _, masked := n.maskedModifier(name); masked && !n.own[vk] {
		n.userHeld[vk] = slices.Contains(n.drv.Held(n.mask), vk)
		n.own[vk] = true
	}
	if isMod {
		_, err := n.send(RawEvent{Key: name}, modifierFamily(vk), true)
		return err
	}
	if done, err := n.inject(RawEvent{Key: name}, 0); done {
		return err
	}
	return n.InputSimulatorInterface.KeyDown(name)
}

// KeyUp keeps the script's release of a trigger modifier from leaving it logically up while the
// user still holds it: the next key would miss the hotkey. Modifier releases are neutralised like
// presses; other key-ups pass through.
func (n *neutraliser) KeyUp(name string) error {
	vk, isMod := modifierKeyVK[name]
	if !isMod {
		return n.InputSimulatorInterface.KeyUp(name)
	}
	delete(n.held, vk)
	if _, masked := n.maskedModifier(name); masked {
		skip := n.userHeld[vk]
		if !n.own[vk] {
			skip = slices.Contains(n.drv.Held(n.mask), vk)
		}
		held, known := n.drv.Physical(vk)
		if known {
			skip = held // as of now: the user may have let go, or taken hold, since the script's press
		}
		delete(n.own, vk)
		delete(n.userHeld, vk)
		if skip {
			diag.Decision(diag.DecKeyUpSkip, vk, held, known, false)
			return nil
		}
		_, err := n.send(RawEvent{Key: name, Up: true}, modifierFamily(vk), true)
		n.settle([]uint16{vk}, false)
		return err
	}
	_, err := n.send(RawEvent{Key: name, Up: true}, modifierFamily(vk), true)
	return err
}

func (n *neutraliser) click(b MouseButton, plain func()) {
	if done, err := n.inject(RawEvent{Mouse: b}, 0); !done {
		plain()
	} else if err != nil {
		log.Printf("SendInput mouse failed: %v", err)
	}
}

func (n *neutraliser) MouseLeftDown()  { n.click(MouseLeft, n.InputSimulatorInterface.MouseLeftDown) }
func (n *neutraliser) MouseRightDown() { n.click(MouseRight, n.InputSimulatorInterface.MouseRightDown) }

// LockKeyboard first records the keys held now (a combo run starts with its trigger keys down):
// the lock hook lets their first physical release through, so none is stuck logically down.
func (n *neutraliser) LockKeyboard() {
	if !n.locked {
		n.drv.ArmRelease(n.drv.DownKeys())
		n.locked = true
	}
	n.InputSimulatorInterface.LockKeyboard()
}

func (n *neutraliser) unlocked() {
	n.drv.ClearRelease()
	n.locked = false
}

func (n *neutraliser) UnlockKeyboard() { n.InputSimulatorInterface.UnlockKeyboard(); n.unlocked() }
func (n *neutraliser) UnlockAll()      { n.InputSimulatorInterface.UnlockAll(); n.unlocked() }
