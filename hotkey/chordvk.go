package hotkey

const (
	llkhfExtended = 0x01
	scanRShift    = 0x36
)

// SidedModifierVK maps a generic modifier VK (0x10 Shift, 0x11 Ctrl, 0x12 Alt) to its sided one
// from the hook's scan code and extended flag; every other VK is returned unchanged. The LL hook
// normally reports sided VKs already; generic ones come from injectors that send VK_SHIFT etc. An
// injected generic Shift without a scan code, or a generic Ctrl/Alt without the extended flag, is
// taken as the left key.
func SidedModifierVK(vk, scan, flags uint32) uint32 {
	switch vk {
	case 0x10:
		if scan == scanRShift {
			return 0xA1
		}
		return 0xA0
	case 0x11:
		if flags&llkhfExtended != 0 {
			return 0xA3
		}
		return 0xA2
	case 0x12:
		if flags&llkhfExtended != 0 {
			return 0xA5
		}
		return 0xA4
	}
	return vk
}

// heldScanRange is the VK range scanned for the Reset snapshot: keyboard keys only (mouse buttons
// 0x01-0x06 are excluded; the detector counts those from events) and no generic modifiers.
func snapshotVKs(isDown func(vk uint32) bool) []uint32 {
	var held []uint32
	for vk := uint32(0x08); vk <= 0xFE; vk++ {
		if vk >= 0x10 && vk <= 0x12 {
			continue
		}
		if isDown(vk) {
			held = append(held, vk)
		}
	}
	return held
}
