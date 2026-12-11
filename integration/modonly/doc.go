// Package modonly holds the Windows integration tests of modifier-only hotkeys: real SendInput
// against the real hotkey.Manager and its low-level hooks, with a receiver window in the foreground.
// The tests are built only with -tags supcua_integration (which also exposes the test-only
// Manager.SetChordInjectedAsPhysical seam) and run only when SUPCUA_INTEGRATION=1.
package modonly
