//go:build windows

package executor

import "syscall"

var procGetAsyncKeyStateGuard = syscall.NewLazyDLL("user32.dll").NewProc("GetAsyncKeyState")

var modifierVKs = []struct {
	mask ModMask
	vks  [2]uintptr
}{
	{ModCtrl, [2]uintptr{0xA2, 0xA3}},
	{ModAlt, [2]uintptr{0xA4, 0xA5}},
	{ModShift, [2]uintptr{0xA0, 0xA1}},
	{ModWin, [2]uintptr{0x5B, 0x5C}},
}

func platformModifiersHeld(mask ModMask) ModMask {
	var held ModMask
	for _, m := range modifierVKs {
		if mask&m.mask == 0 {
			continue
		}
		for _, vk := range m.vks {
			r, _, _ := procGetAsyncKeyStateGuard.Call(vk)
			if int16(r) < 0 {
				held |= m.mask
			}
		}
	}
	return held
}
