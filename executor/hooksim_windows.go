//go:build windows

package executor

// SimulatePhysicalRCtrl runs the keyboard pipeline for a physical (non-injected) RCtrl event, which
// SendInput cannot produce (it is always flagged injected). Self-test only.
func SimulatePhysicalRCtrl(down bool) {
	if g := guardTarget.Load(); g != nil {
		g.Pipeline(PhysEvent{VK: 0xA3, Down: down}, guardEmergency)
	}
}
