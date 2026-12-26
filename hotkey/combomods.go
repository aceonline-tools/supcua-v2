package hotkey

import "sync/atomic"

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

// familyBits is comboMaskBit of vk and of its other side.
func familyBits(vk uint32) uint32 {
	b := comboMaskBit(vk)
	return b | (b&0x55)<<1 | (b&0xAA)>>1
}

// modState holds four modifier masks.
type modState struct {
	phys    uint32 // held by the USER, as far as known (our events never set it)
	logical uint32 // what Windows' key state should read, from the last event of either origin
	script  uint32 // families a running script put down while Windows read both sides up: told by the
	// executor, so it holds with a blind hook too. Always part of logical.
	fresh uint32 // the last hook event was the user's new press of this modifier: Windows may not have applied it
}

// modTrack is the modifier memory, updated inside the hook callbacks (no lock, no allocation) so that
// a script's own thread can read it as soon as its SendInput returns. A modifier down only in logical was
// put there by a script. The upper half of st counts updates, so that a reader notices any event since.
type modTrack struct {
	st atomic.Uint64
	// inFlight is the modifier our own event changed just before, else 0: Windows may not have applied it
	// when the next event samples the key state. Hook thread only.
	inFlight uint32
}

func (t *modTrack) load() (modState, uint64) {
	v := t.st.Load()
	return modState{uint32(v) & 0xFF, uint32(v>>8) & 0xFF, uint32(v>>16) & 0xFF, uint32(v>>24) & 0xFF}, v
}

// store replaces the state read as old, unless an event came since.
func (t *modTrack) store(old uint64, s modState) bool {
	return t.st.CompareAndSwap(old, (old>>32+1)<<32|uint64(s.phys|s.logical<<8|s.script<<16|s.fresh<<24))
}

func (t *modTrack) update(f func(modState) modState) {
	for {
		s, old := t.load()
		if t.store(old, f(s)) {
			return
		}
	}
}

func (t *modTrack) held(vk uint32) bool { return uint32(t.st.Load())&comboMaskBit(vk) != 0 }

func (t *modTrack) reset(mask uint32) {
	t.update(func(s modState) modState {
		return modState{phys: mask &^ s.script, logical: mask | s.script, script: s.script}
	})
}

// forget drops what is remembered of the user's hand: the hook missed events. What a script holds stays.
func (t *modTrack) forget() {
	t.update(func(s modState) modState { return modState{logical: s.script, script: s.script} })
}

// learn adds modifiers Windows reads down that no event explains: the user pressed them unseen.
func (t *modTrack) learn(down func() uint32) {
	for {
		s, old := t.load()
		add := down() &^ (s.phys | s.logical)
		s.phys, s.logical = s.phys|add, s.logical|add
		if t.store(old, s) {
			return
		}
	}
}

// scriptDown is called before a script presses vk. If Windows reads the family up, the key will be down
// only because of the script (both sides: a plain press of left Ctrl or Alt can arrive as the right one).
func (t *modTrack) scriptDown(vk uint32, down func() uint32) {
	fam := familyBits(vk)
	for {
		s, old := t.load()
		if down()&fam != 0 {
			return
		}
		s.phys &^= s.logical & fam &^ s.fresh // a release the hook missed
		s.logical |= fam
		s.script |= fam
		if t.store(old, s) {
			return
		}
	}
}

func (t *modTrack) scriptUp(vk uint32) {
	fam := familyBits(vk)
	t.update(func(s modState) modState {
		s.logical &^= s.script & fam &^ s.phys
		s.script &^= fam
		return s
	})
}

// userFams is the family set the user may be holding: held as far as the hook saw, or not known to be
// down only because of a script.
func (t *modTrack) userFams() uint8 {
	s, _ := t.load()
	return maskFams(s.phys) | ^maskFams(s.logical)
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
	inFlight := t.inFlight
	if !ev.Swallowed { // swallowed events come from other threads
		t.inFlight = 0
		if ev.Ours {
			t.inFlight = bit
		}
	}
	self := ev.Held&heldSelf != 0
	switch {
	case bit != 0:
		t.update(func(s modState) modState {
			var b, was uint32
			if ev.Down {
				b = bit
			}
			if self {
				was = bit
			}
			if ev.Swallowed { // never reached Windows: a release counts, a press does not
				s.phys &^= bit &^ (b & s.phys & was)
				s.logical = s.logical&^bit | was
				return s
			}
			if ev.Ours {
				// Windows reads it up although nothing we saw released it: the user did, unseen
				s.phys &^= bit & s.logical &^ was &^ s.fresh
				s.fresh = 0
			} else {
				s.fresh = b &^ s.phys
				s.phys = s.phys&^bit | b
			}
			s.logical = s.logical&^bit | b
			return s
		})
	case ev.Down && !ev.Swallowed:
		a := uint32(ev.Held) & 0xFF
		t.update(func(s modState) modState {
			p, l := s.phys, s.logical
			bad := (p ^ a) & (l ^ a)
			ev.mods = comboMods{logical: maskFams(l), sampled: maskFams(a), user: maskFams(p | a&^l), doubt: bad != 0}
			if ev.Ours { // the user's last event may not be applied yet: correct nothing
				ev.mods.doubt = ev.mods.logical != ev.mods.sampled
				bad = 0
			}
			bad &^= inFlight // the press stays in doubt, the user's hand is not in question
			s.phys, s.logical, s.fresh = p^bad, l^bad, 0
			ev.mods.phys = maskFams(s.phys)
			return s
		})
	}
}
