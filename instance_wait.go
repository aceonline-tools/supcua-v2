package main

import "time"

type instanceOutcome int

const (
	instanceShown instanceOutcome = iota
	instanceGone
	instanceTimeout
)

func awaitFirstInstance(deadline time.Time, signal, gone func() bool, pause func(time.Duration)) instanceOutcome {
	return instanceTimeout
}
