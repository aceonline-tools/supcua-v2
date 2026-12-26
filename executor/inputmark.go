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

// InjectionWitness is the keyboard hook that sees our own events too (hotkey.Manager).
type InjectionWitness interface {
	InjectedSeen() uint64
	// ConfirmInjected is called after n key events were sent, with InjectedSeen from before. If the hook did
	// not report them it is blind, and it must then no longer say that the user holds a modifier.
	ConfirmInjected(before uint64, n int) bool
}

var injectionWitness atomic.Pointer[InjectionWitness]

// SetInjectionWitness registers it (nil clears it).
func SetInjectionWitness(w InjectionWitness) {
	if w == nil {
		injectionWitness.Store(nil)
		return
	}
	injectionWitness.Store(&w)
}
