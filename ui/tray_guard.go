package ui

import "time"

var trayRetryDelays = []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second, 4 * time.Second}

type trayGuard struct {
	repair  func() bool
	show    func()
	exiting func() bool
	post    func(func())
	after   func(time.Duration, func())
	delays  []time.Duration
	epoch   uint64
}

// Ensure repairs the icon now and, while that fails, on a bounded schedule; when it never works
// the window is shown so the app stays reachable. UI thread only. A new call restarts the
// schedule; nothing runs once exit began.
func (g *trayGuard) Ensure() {
	g.epoch++
	if g.exiting() || g.repair() {
		return
	}
	g.retry(0)
}

func (g *trayGuard) retry(i int) {
	if i >= len(g.delays) {
		g.show()
		return
	}
	epoch := g.epoch
	g.after(g.delays[i], func() {
		g.post(func() {
			if epoch != g.epoch || g.exiting() {
				return
			}
			if g.repair() {
				return
			}
			g.retry(i + 1)
		})
	})
}
