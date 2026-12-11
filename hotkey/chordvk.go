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

// repeatWindowMs converts SPI_GETKEYBOARDDELAY (0..3 -> 250..1000 ms) and SPI_GETKEYBOARDSPEED
// (0..31 -> 2.5..30 repeats per second) to the window after which a held key that has produced no
// down/repeat event is considered released: delay + one repeat period + 150 ms margin, capped at 1.2 s.
func repeatWindowMs(delay, speed uint32) uint32 {
	if delay > 3 {
		delay = 3
	}
	if speed > 31 {
		speed = 31
	}
	d := 250 + 250*delay
	period := 10000 / (25 + speed*275/31) // ms between repeats: 400 at speed 0, 33 at 31
	w := d + period + 150
	if w > 1200 {
		w = 1200
	}
	return w
}
