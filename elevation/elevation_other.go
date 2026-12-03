//go:build !windows

package elevation

// Process is false off Windows: there is no UIPI elevation boundary to report.
func Process() bool { return false }
