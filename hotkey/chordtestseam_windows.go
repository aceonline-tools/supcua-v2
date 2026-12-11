//go:build windows && supcua_integration

package hotkey

// SetChordInjectedAsPhysical makes modifier-only detection treat SendInput events as physical so CI
// can drive it. It exists only in binaries built with -tags supcua_integration (the integration
// tests); production builds, configuration and flags cannot reach it.
func (m *Manager) SetChordInjectedAsPhysical(on bool) { m.chords.det.setInjectedAsPhysical(on) }
