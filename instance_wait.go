package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// secondLaunchBound is just over the 10 s exit bound: an exiting first instance is gone by then.
const secondLaunchBound = 12 * time.Second

// secondLaunchPlan is the wait bound and the signal. SUPCUA_SECOND_LAUNCH_UNANSWERED_MS lets the
// selftest simulate a first instance that never answers, with a short bound.
func secondLaunchPlan(signal func() bool) (time.Duration, func() bool) {
	if ms, err := strconv.Atoi(os.Getenv("SUPCUA_SECOND_LAUNCH_UNANSWERED_MS")); err == nil && ms > 0 {
		return time.Duration(ms) * time.Millisecond, func() bool { return false }
	}
	return secondLaunchBound, signal
}

type instanceOutcome int

const (
	instanceShown instanceOutcome = iota
	instanceGone
	instanceTimeout
)

func (o instanceOutcome) String() string {
	switch o {
	case instanceShown:
		return "first instance showed its window"
	case instanceGone:
		return "first instance is gone, starting normally"
	}
	return "first instance did not answer in time"
}

// awaitFirstInstance asks the first instance to show itself, and otherwise waits for its mutex to
// disappear, until deadline. signal reports a real acknowledgement; gone reports that the mutex no
// longer exists.
func awaitFirstInstance(deadline time.Time, signal, gone func() bool, pause func(time.Duration)) instanceOutcome {
	for {
		if signal() {
			return instanceShown
		}
		if gone() {
			return instanceGone
		}
		if !time.Now().Before(deadline) {
			return instanceTimeout
		}
		pause(250 * time.Millisecond)
	}
}

// secondLaunchLog records the outcome apart from supcua-v2.log, which the first instance owns.
func secondLaunchLog(dir string, o instanceOutcome) {
	path := filepath.Join(dir, "supcua-v2.second-launch.log")
	if fi, err := os.Stat(path); err == nil && fi.Size() > 64<<10 {
		os.Remove(path)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s second launch: %s\n", time.Now().Format("2006-01-02 15:04:05"), o)
}
