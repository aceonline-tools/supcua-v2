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

func (g *trayGuard) Ensure() {}
