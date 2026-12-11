package webview

// RawKey is one low-level keyboard message: a sided or generic VK going down or up.
type RawKey struct {
	VK   uint32
	Down bool
	// Blur marks a focus loss instead of a key: the capture goes inactive (VK/Down are ignored)
	// and HeldAfter is what is physically held when it becomes active again.
	Blur      bool
	HeldAfter []uint32
}

// ReplayKeys feeds raw key messages through the same tracker the WH_KEYBOARD_LL hook uses
// (modifier state from the hook's own events, async flags false as when the hook swallows keys)
// and returns, per message, whether the callback swallowed it. It is the seam for tests and the
// SendInput harness: no OS hook is installed. held lists modifier VKs already down at start.
func ReplayKeys(emitAlt bool, held []uint32, seq []RawKey, onKey func(KeyEvent) bool) []bool {
	isHeld := map[uint32]bool{}
	for _, vk := range held {
		isHeld[vk] = true
	}
	probe := func(vk uint32) bool { return isHeld[vk] }
	none := func(uint32) bool { return false }
	t := newKeyTracker(probe)
	t.emitAlt = emitAlt
	out := make([]bool, len(seq))
	for i, k := range seq {
		if k.Blur {
			t.process(0, 0, false, probe, none)
			isHeld = map[uint32]bool{}
			for _, vk := range k.HeldAfter {
				isHeld[vk] = true
			}
			continue
		}
		msg := uintptr(wmKeyUp)
		if k.Down {
			msg = wmKeyDown
		}
		res := t.process(k.VK, msg, true, probe, none)
		swallow := res.SwallowAlt
		if res.Emit && onKey(res.Event) {
			swallow = true
		}
		out[i] = swallow
	}
	return out
}
