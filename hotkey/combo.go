package hotkey

import (
	"errors"
	"sort"
	"strings"

	"github.com/yanmad27/supcua-v2/model"
)

// ComboEvent is one keyboard transition in hook order. Ours marks an event this app injected
// (dwExtraInfo == executor.InjectMarker); every other event, other tools included, is the user's.
type ComboEvent struct {
	VK   uint32 // sided modifier VKs (see SidedModifierVK) and main keys
	Down bool
	Ours bool
	// Swallowed marks a physical event a keyboard lock or a key capture swallowed: it changes what the
	// user holds, not Windows' key state, and it can post no WM_HOTKEY.
	Swallowed bool
	// Held is Windows' own key state sampled in the hook callback, just before this event applies: the
	// modifier bits of comboMaskVKs plus heldSelf for VK itself. Read only for a main key's down and
	// (heldSelf) for a Swallowed event and our own modifier events.
	Held uint16
	Seq  uint64    // hook event number, without holes; 0 for a Swallowed event
	mods comboMods // filled by modTrack.stamp for a main key's down
}

const heldSelf uint16 = 1 << 8

// sampleHeld reads ComboEvent.Held for an event of vk.
func sampleHeld(vk uint32, isDown func(uint32) bool) uint16 {
	var h uint16
	for i, v := range comboMaskVKs {
		if isDown(v) {
			h |= 1 << i
		}
	}
	if isDown(vk) {
		h |= heldSelf
	}
	return h
}

type comboBinding struct {
	id   int
	vk   uint32
	fams uint8 // bit per modifier family (FamCtrl...), never 0
}

// comboCredit is one main-key down the hook saw. The WM_HOTKEY that down may have posted claims it, so
// it never counts as a press the hook missed.
type comboCredit struct {
	vk        uint32
	ours      bool
	expect    int    // the binding Windows should post for it, 0 for none (a repeat, other modifiers)
	undecided bool   // a new press whose modifiers are in doubt: it fires if its WM_HOTKEY comes ...
	user      uint8  // ... and the user, not a script, may hold these families
	spare     bool   // Windows should post nothing for it: only the newest of these is kept per key
	closed    uint64 // the next event of the same origin; when it began, this one was fully processed
}

// ComboDetector decides which modifier+key hotkey a key event fires, from the ordered stream of hook
// events and WM_HOTKEYs alone: no timer, no recency test. Pure; not safe for concurrent use (one
// dispatcher owns it).
//
// The modifiers come with each event (modTrack); the maps here are main keys only.
//
// User events (not ours) own the physical state. A main key's down while it is up is a physical
// down and fires the one binding whose modifier families equal exactly the families physically
// held (either side); a down while down (auto-repeat, repeated downs) fires nothing, and only a
// real up lets the next down fire. A modifier pressed after the key fires nothing.
//
// Our events never change the physical state. They keep their own down state: our down while our
// key is up fires the binding that matches the LOGICAL modifiers at that point of the stream (the
// last event of either origin decides each key), so a script that sends Ctrl+T starts it, while a
// neutralised `t` (Ctrl lifted around it) does not. It does not fire while the user physically
// holds that main key after it already fired.
//
// The hook can miss events (elevated window, removed hook). Every main-key down carries Windows' own
// key state; when that contradicts both the physical and the logical memory of a key, an event was
// missed. For the main key Windows' reading is taken. For a modifier the press is left undecided and
// its own WM_HOTKEY decides it, so a script's modifier change that Windows has not applied yet
// neither fires nor loses a press.
type ComboDetector struct {
	bindings  []comboBinding // by id
	phys      map[uint32]bool
	logical   map[uint32]bool // what Windows' key state should read
	ours      map[uint32]bool
	firedHeld map[uint32]bool // the user's physical press of this key fired a binding
	credits   []comboCredit   // oldest first
	prev      ComboEvent      // the last hook event
	seq       uint64          // hook events up to here are accounted for
}

var errComboShape = errors.New("not a modifier+key hotkey")

func NewComboDetector() *ComboDetector {
	return &ComboDetector{phys: map[uint32]bool{}, logical: map[uint32]bool{}, ours: map[uint32]bool{}, firedHeld: map[uint32]bool{}}
}

// IsCombo reports a modifier+key hotkey: at least one modifier and a main key.
func IsCombo(hk model.Hotkey) bool {
	return len(hk.Modifiers) > 0 && strings.TrimSpace(hk.Key) != ""
}

func comboFamilies(mods []string) (uint8, error) {
	var f uint8
	for _, raw := range mods {
		m, ok := ParseModifierName(raw)
		if !ok {
			return 0, ErrChordUnknown
		}
		f |= 1 << m.Fam
	}
	if f == 0 {
		return 0, errComboShape
	}
	return f, nil
}

// Add registers a binding for main key vk under hk's modifier families.
func (d *ComboDetector) Add(id int, vk uint32, hk model.Hotkey) error {
	f, err := comboFamilies(hk.Modifiers)
	if err != nil {
		return err
	}
	d.Remove(id)
	d.bindings = append(d.bindings, comboBinding{id: id, vk: vk, fams: f})
	sort.Slice(d.bindings, func(i, j int) bool { return d.bindings[i].id < d.bindings[j].id })
	return nil
}

func (d *ComboDetector) Remove(id int) {
	for i, b := range d.bindings {
		if b.id == id {
			d.bindings = append(d.bindings[:i], d.bindings[i+1:]...)
			return
		}
	}
}

// Reset starts a fresh state from the keys that read down now: they count as held (physically,
// and as already fired), so a held key never fires and only its next real up re-arms it.
func (d *ComboDetector) Reset(held []uint32) {
	d.phys, d.logical, d.ours, d.firedHeld = map[uint32]bool{}, map[uint32]bool{}, map[uint32]bool{}, map[uint32]bool{}
	d.credits, d.prev = nil, ComboEvent{}
	for _, vk := range held {
		if _, mod := chordVKs[vk]; !mod {
			d.phys[vk], d.logical[vk], d.firedHeld[vk] = true, true, true
		}
	}
}

func (d *ComboDetector) match(vk uint32, fams uint8) int {
	for _, b := range d.bindings {
		if b.vk == vk && b.fams == fams {
			return b.id // one transition fires at most one binding
		}
	}
	return 0
}

// contradicts reports that Windows' reading of vk matches neither memory of it: an event was missed.
func (d *ComboDetector) contradicts(vk uint32, down bool) bool {
	return d.phys[vk] != down && d.logical[vk] != down
}

// SeenUpTo accounts for hook events up to seq. A hole means events were dropped (queue overflow), and a
// script's key-up may be among them: a main key known as held then stays held even if it reads up.
func (d *ComboDetector) SeenUpTo(seq uint64) {
	if seq <= d.seq {
		return
	}
	d.seq = seq
	for vk, held := range d.phys {
		if held {
			d.logical[vk] = false
		}
	}
}

// Feed applies one event and returns the id of the binding it fires, or 0. allow says whether a fire
// is permitted for this event right now (not muted, user events not blocked); the state updates either
// way, but a press that was not allowed to fire does not count as fired.
func (d *ComboDetector) Feed(ev ComboEvent, allow bool) int {
	vk := ev.VK
	_, isMod := chordVKs[vk]
	if ev.Swallowed {
		if !isMod {
			d.phys[vk], d.logical[vk] = ev.Down, ev.Held&heldSelf != 0
			if !ev.Down {
				delete(d.firedHeld, vk)
			}
		}
		return 0
	}
	d.SeenUpTo(ev.Seq - 1)
	d.seq = ev.Seq
	prev := d.prev
	d.prev = ev
	for i := range d.credits {
		if c := &d.credits[i]; c.closed == 0 && c.ours == ev.Ours {
			c.closed = ev.Seq
		}
	}
	if isMod {
		return 0
	}
	if !ev.Down {
		d.logical[vk] = false
		if ev.Ours {
			d.ours[vk] = false
		} else {
			d.phys[vk] = false
			delete(d.firedHeld, vk)
		}
		return 0
	}

	self := ev.Held&heldSelf != 0
	wasDown := self // what Windows sees when it applies this event: ours just before is applied by then
	if !ev.Ours && prev.Ours && prev.VK == vk {
		wasDown = d.logical[vk]
	}
	fams, fresh, doubt := ev.mods.phys, false, ev.mods.doubt
	if ev.Ours {
		// our events never correct the memory: the user's last event may not be applied yet
		missed := d.contradicts(vk, self)
		fams = ev.mods.logical
		doubt = doubt || missed
		fresh = !d.ours[vk] && (!d.phys[vk] || !d.firedHeld[vk] || missed)
		d.ours[vk] = true
	} else {
		// right after our own event of this key Windows may not have applied it: the sample proves nothing
		if !(prev.Ours && prev.VK == vk) && d.contradicts(vk, self) {
			d.phys[vk], d.ours[vk] = self, false
			delete(d.firedHeld, vk)
			if self {
				d.firedHeld[vk] = true
			}
		}
		fresh = !d.phys[vk]
		d.phys[vk] = true
	}
	d.logical[vk] = true

	id := 0
	if fresh && allow && !doubt {
		id = d.match(vk, fams)
	}
	if id != 0 && !ev.Ours {
		d.firedHeld[vk] = true
	}
	if d.bound(vk) {
		c := comboCredit{vk: vk, ours: ev.Ours, undecided: fresh && allow && doubt, user: ev.mods.user}
		if !wasDown {
			c.expect = d.match(vk, ev.mods.sampled)
		}
		// after our own modifier event the sampled modifiers may be wrong, so nothing is sure
		_, modInFlight := chordVKs[prev.VK]
		modInFlight = modInFlight && prev.Ours && !ev.Ours
		if c.spare = c.expect == 0 && !c.undecided && (wasDown || !modInFlight); c.spare {
			d.dropSpare(vk)
		}
		d.credits = append(d.credits, c)
	}
	return id
}

// dropSpare forgets the older spare claim of vk, so that repeats hide at most one unseen press however
// many came and however late the listener is.
func (d *ComboDetector) dropSpare(vk uint32) {
	for i, c := range d.credits {
		if c.vk == vk && c.spare {
			d.credits = append(d.credits[:i], d.credits[i+1:]...)
			return
		}
	}
}

func (d *ComboDetector) bound(vk uint32) bool {
	for _, b := range d.bindings {
		if b.vk == vk {
			return true
		}
	}
	return false
}

func (d *ComboDetector) binding(id int) comboBinding {
	for _, b := range d.bindings {
		if b.id == id {
			return b
		}
	}
	return comboBinding{}
}

// ComboClaim says whose press a WM_HOTKEY belongs to.
type ComboClaim uint8

const (
	ClaimSeen   ComboClaim = iota // a down the hook saw: already decided there
	ClaimFire                     // a down the hook saw but left undecided: fire now
	ClaimUnseen                   // a new press the hook missed: fire now
	ClaimRepeat                   // missed by the hook, but a repeat of a held key whose script typed it up
)

// Claim matches one WM_HOTKEY of binding id to a press. The hook event of a press always precedes its
// WM_HOTKEY in the stream, so without a credit the hook missed the press.
func (d *ComboDetector) Claim(id int) ComboClaim {
	b := d.binding(id)
	vk := b.vk
	at := -1
	for i, c := range d.credits {
		if c.vk != vk {
			continue
		}
		if c.expect == id {
			at = i
			break
		}
		if at < 0 {
			at = i
		}
	}
	if at >= 0 {
		c := d.credits[at]
		d.credits = append(d.credits[:at], d.credits[at+1:]...)
		if !c.undecided || !c.ours && b.fams&^c.user != 0 {
			return ClaimSeen
		}
		if !c.ours && d.phys[vk] {
			d.firedHeld[vk] = true
		}
		return ClaimFire
	}
	if d.phys[vk] && !d.logical[vk] {
		d.logical[vk] = true // explains one WM_HOTKEY, not the next
		return ClaimRepeat
	}
	return ClaimUnseen
}

// Missed records an unseen press of vk; held says whether the key still reads down.
func (d *ComboDetector) Missed(vk uint32, held bool) {
	d.phys[vk], d.logical[vk], d.firedHeld[vk] = held, held, held
}

// Drained drops the credits of downs that can post no more WM_HOTKEY: the listener found its queue empty
// after hook event seq had begun, and that event (or an earlier one) closed them.
func (d *ComboDetector) Drained(seq uint64) {
	keep := d.credits[:0]
	for _, c := range d.credits {
		if c.closed == 0 || c.closed > seq {
			keep = append(keep, c)
		}
	}
	d.credits = keep
}
