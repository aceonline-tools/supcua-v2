package hotkey

import "github.com/yanmad27/supcua-v2/diag"

// famsDiag turns a family set of this package into diag's family bits.
func famsDiag(f uint8) uint8 {
	var o uint8
	for _, m := range [...]struct {
		vk  uint32
		bit uint8
	}{{0xA2, diag.FamCtrl}, {0xA4, diag.FamAlt}, {0xA0, diag.FamShift}, {0x5B, diag.FamWin}} {
		if f&(1<<chordVKs[m.vk].Fam) != 0 {
			o |= m.bit
		}
	}
	return o
}

// diagFeed logs what the hook path decided for a press of a bound hotkey key (dispatcher goroutine).
func (e *comboEngine) diagFeed(ev ComboEvent, id int) {
	if _, isMod := chordVKs[ev.VK]; ev.Swallowed || !ev.Down || isMod || !e.det.bound(ev.VK) {
		return
	}
	v := diag.CmbNotFiredHook
	if n := len(e.det.credits); id != 0 {
		v = diag.CmbFiredHook
	} else if n > 0 && e.det.credits[n-1].undecided {
		v = diag.CmbUndecided
	}
	diag.Combo(v, famsDiag(ev.mods.phys), famsDiag(ev.mods.logical), famsDiag(ev.mods.sampled))
}

// diagClaim logs a WM_HOTKEY decision with the memory and Windows' key state read now.
func (e *comboEngine) diagClaim(v uint8) {
	if !diag.Enabled {
		return
	}
	s := e.mods.st.Load()
	diag.Combo(v, famsDiag(maskFams(s&0xFF)), famsDiag(maskFams(s>>8&0xFF)), famsDiag(maskFams(modMask(e.snapshot()))))
}
