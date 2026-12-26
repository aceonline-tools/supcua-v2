//go:build !windows

package executor

func platformModifierDriver() ModifierDriver { return nil }
