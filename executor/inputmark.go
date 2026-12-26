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

// HookWitness is the keyboard hook that sees our own events too (hotkey.Manager).
type HookWitness interface {
	// InjectedSeen counts the keyboard events of ours the hook has reported so far.
	InjectedSeen() uint64
	// ModifierHeldSince reports whether the user holds the sided modifier vk. known is true only if the hook
	// has reported at least seen events of ours, for which it waits a bounded time: the proof that it works.
	ModifierHeldSince(vk uint32, seen uint64) (held, known bool)
	// ScriptModifier is told before a script presses a modifier and after the script let go of it.
	ScriptModifier(vk uint32, down bool)
}

var hookWitness atomic.Pointer[HookWitness]

// SetHookWitness registers it (nil clears it). Without one nothing is known about the user's hand, and
// a lifted modifier stays up.
func SetHookWitness(w HookWitness) {
	if w == nil {
		hookWitness.Store(nil)
		return
	}
	hookWitness.Store(&w)
}

func noteScriptModifier(vk uint16, down bool) {
	if w := hookWitness.Load(); w != nil {
		(*w).ScriptModifier(uint32(vk), down)
	}
}
