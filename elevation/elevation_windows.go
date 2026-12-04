//go:build windows

package elevation

import "golang.org/x/sys/windows"

// Process reports whether this process runs with an elevated (administrator) token.
func Process() bool { return windows.GetCurrentProcessToken().IsElevated() }
