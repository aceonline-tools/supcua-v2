//go:build windows

package webview

import "testing"

// Regression: the observed wrapper once re-assigned its own named result and recursed into itself
// on stop (stack overflow in the release self-test).
func TestCaptureObserverStartStopDoesNotRecurse(t *testing.T) {
	var on, off int
	SetCaptureObserver(func(v bool) {
		if v {
			on++
		} else {
			off++
		}
	})
	defer SetCaptureObserver(nil)
	stop, err := StartKeyCapture(func() bool { return false }, func(KeyEvent) bool { return false })
	if err != nil {
		t.Skipf("no low-level hook on this host: %v", err)
	}
	stop()
	stop()
	if on != 1 || off != 1 {
		t.Fatalf("observer saw on=%d off=%d, want 1/1", on, off)
	}
}
