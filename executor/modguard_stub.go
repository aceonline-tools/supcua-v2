//go:build !windows

package executor

func platformModifiersHeld(ModMask) ModMask { return 0 }
