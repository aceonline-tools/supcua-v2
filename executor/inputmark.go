package executor

import "sync/atomic"

// InjectMarker is the dwExtraInfo value of every keyboard and mouse event this app injects
// (plain simulator and modifier neutraliser alike). A low-level hook tells our own input from the
// user's by it: the combo hotkeys count anything without it as physical.
const InjectMarker uintptr = 0x53555043 // "SUPC"

// physicalModifier answers whether the user physically holds a sided modifier. Windows' key state
// cannot: it also reads down for a modifier this app put down.
var physicalModifier atomic.Pointer[func(vk uint32) (held, known bool)]

// SetPhysicalModifiers registers that source (nil clears it). fn must be safe for any thread and must
// already count every event a returned SendInput followed.
func SetPhysicalModifiers(fn func(vk uint32) (held, known bool)) {
	if fn == nil {
		physicalModifier.Store(nil)
		return
	}
	physicalModifier.Store(&fn)
}

func modifierHeldByUser(vk uint16) (held, known bool) {
	if p := physicalModifier.Load(); p != nil {
		return (*p)(uint32(vk))
	}
	return false, false
}
