//go:build !windows

package executor

// NewModifierGuard has no hook on this platform: Engage reports the guard unavailable.
func NewModifierGuard() *ModifierGuard { return NewModifierGuardWith(GuardPlatform{}) }
