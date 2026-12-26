package hotkey

import (
	"sync/atomic"

	"github.com/yanmad27/supcua-v2/diag"
)

// comboMaskVKs are the sided modifiers, in the bit order of every modifier mask here.
var comboMaskVKs = [8]uint32{0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5, 0x5B, 0x5C}

func comboMaskBit(vk uint32) uint32 {
	for i, v := range comboMaskVKs {
		if v == vk {
			return 1 << i
		}
	}
	return 0
}

// maskFams turns a sided modifier mask into the family set of comboBinding.
func maskFams(m uint32) uint8 {
	var f uint8
	for i, vk := range comboMaskVKs {
		if m&(1<<i) != 0 {
			f |= 1 << chordVKs[vk].Fam
		}
	}
	return f
}

// modTrack is the modifier memory, updated inside the hook callbacks (no lock, no allocation) so that
// a script's own thread can read it as soon as its SendInput returns. Bits 0-7: held by the USER (our
// events never set or clear them). Bits 8-15: what Windows' key state should read, from the last event
// of either origin. A modifier down only in the second set was put there by a script.
type modTrack struct {
	st atomic.Uint32
	// inFlight is the modifier our own event changed just before, else 0: Windows may not have applied it
	// when the next event samples the key state. Hook thread only.
	inFlight uint32
	// pressed is the same for a modifier the user newly pressed just before.
	pressed uint32
}

func (t *modTrack) update(why uint8, f func(phys, logical uint32) (uint32, uint32)) {
	for {
		old := t.st.Load()
		p, l := f(old&0xFF, old>>8)
		nw := p&0xFF | (l&0xFF)<<8
		if t.st.CompareAndSwap(old, nw) {
			if nw != old {
				diag.Mem(why, old&0xFF, old>>8, nw&0xFF, nw>>8)
			}
			return
		}
	}
}

func (t *modTrack) held(vk uint32) bool { return t.st.Load()&comboMaskBit(vk) != 0 }

func (t *modTrack) reset(mask uint32) {
	if old := t.st.Swap(mask | mask<<8); old != mask|mask<<8 {
		diag.Mem(diag.MemReset, old&0xFF, old>>8, mask, mask)
	}
}

// forget drops what is remembered: the hook missed events.
func (t *modTrack) forget() {
	if old := t.st.Swap(0); old != 0 {
		diag.Mem(diag.MemForget, old&0xFF, old>>8, 0, 0)
	}
}

// learn adds modifiers Windows reads down that no event explains: the user pressed them unseen.
func (t *modTrack) learn(mask uint32) {
	t.update(diag.MemLearn, func(p, l uint32) (uint32, uint32) {
		add := mask &^ (p | l)
		return p | add, l | add
	})
}

// userFams is the family set the user may be holding: held as far as the hook saw, or not known to be
// down only because of a script.
func (t *modTrack) userFams() uint8 {
	s := t.st.Load()
	p, l := s&0xFF, s>>8
	return maskFams(p) | ^maskFams(l)
}

// comboMods is what a main key's down learns about the modifiers, as family sets.
type comboMods struct {
	phys    uint8 // held by the user
	logical uint8 // down in the event stream, scripts included
	sampled uint8 // down in Windows' key state
	user    uint8 // held by the user, or down in Windows with no script event to explain it
	doubt   bool  // Windows contradicts the memory: an event was missed
}

// stamp applies ev to the memory, and for a main key's down fills ev.mods. A modifier whose sampled
// state matches neither memory changed unseen; for a user event the memory then takes Windows' reading,
// except where our own event just before explains it.
func (t *modTrack) stamp(ev *ComboEvent) {
	bit := comboMaskBit(ev.VK)
	inFlight, pressed := t.inFlight, t.pressed
	if !ev.Swallowed { // swallowed events come from other threads
		t.inFlight, t.pressed = 0, 0
		if ev.Down && !ev.Ours && !t.held(ev.VK) {
			t.pressed = bit
		}
		if ev.Ours {
			t.inFlight = bit
		}
	}
	why := diag.MemHookUser
	if ev.Ours {
		why = diag.MemHookOurs
	}
	if ev.Swallowed {
		why = diag.MemSwallowed
	}
	switch {
	case bit != 0:
		t.update(why, func(p, l uint32) (uint32, uint32) {
			var b uint32
			if ev.Down {
				b = bit
			}
			if ev.Swallowed { // never reached Windows: a release counts, a press does not
				var self uint32
				if ev.Held&heldSelf != 0 {
					self = bit
				}
				return p &^ (bit &^ (b & p & self)), l&^bit | self
			}
			if ev.Ours {
				if ev.Held&heldSelf == 0 {
					p &^= bit & l &^ pressed // Windows reads it up, no event explains that: a release was missed
				}
				return p, l&^bit | b
			}
			return p&^bit | b, l&^bit | b
		})
	case ev.Down && !ev.Swallowed:
		a := uint32(ev.Held) & 0xFF
		t.update(diag.MemSampleFix, func(p, l uint32) (uint32, uint32) {
			bad := (p ^ a) & (l ^ a)
			ev.mods = comboMods{logical: maskFams(l), sampled: maskFams(a), user: maskFams(p | a&^l), doubt: bad != 0}
			if ev.Ours { // the user's last event may not be applied yet: correct nothing
				ev.mods.doubt = ev.mods.logical != ev.mods.sampled
				bad = 0
			}
			bad &^= inFlight // the press stays in doubt, the user's hand is not in question
			p, l = p^bad, l^bad
			ev.mods.phys = maskFams(p)
			return p, l
		})
	}
}
