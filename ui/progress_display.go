package ui

import "time"

// The ring shows an eased copy of the real progress. A fast script jumps the real fraction (0.1 -> 1.0
// inside one 12 fps tick); the display is rate limited to a full ring in progressSweep, so any jump is
// a visible sweep and a small step (<~3%) lands within one frame. Linear, not exponential: a constant
// speed is predictable (worst case sweep time = jump * progressSweep) and needs no tuning per script.
// Once a run completes, the ring finishes its sweep and holds for progressHold before the overlay idles.
// frontend/src/lib/progressDisplay.ts duplicates this model with the same constants.
const (
	progressSweep = 400 * time.Millisecond
	progressHold  = 300 * time.Millisecond
	// maxFrameStep caps the time one frame may advance the sweep, so a stall or a hidden window never
	// turns a jump into a single-frame leap.
	maxFrameStep = 100 * time.Millisecond
)

// progressInput is one sample of the overlay's inputs.
type progressInput struct {
	Allowed  bool    // overlay enabled and the style asks for progress
	Slot     bool    // a script holds the controller's running slot
	ID       string  // running script identity
	Pass     int64   // executor pass counter
	Fraction float64 // real progress of that pass, 0..1
	Ended    bool    // the executor finished (Progress.Running is false)
}

// progressDisplay turns real samples into the displayed fraction. Completion vs stop uses only the
// executor's existing contract: Progress.end credits the whole pass on success (Fraction 1) and keeps
// where it stopped on cancel/failure, so Ended with Fraction < 1 is a stop.
type progressDisplay struct {
	lastPass     int64
	tracking     bool
	runID        string
	ignoreUpTo   int64 // passes <= this were already there at run start: stale (startup race)
	pass         int64
	sawRun       bool
	target       float64
	shown        float64
	last         time.Time
	completed    bool
	holdUntil    time.Time
	suppressed   bool
	suppressID   string
	suppressPass int64
}

func (d *progressDisplay) reset() { *d = progressDisplay{} }

func (d *progressDisplay) clear() {
	*d = progressDisplay{lastPass: d.lastPass, suppressed: d.suppressed, suppressID: d.suppressID, suppressPass: d.suppressPass}
}

// step returns the displayed fraction and whether the overlay is still in its running (ring) state.
func (d *progressDisplay) step(now time.Time, in progressInput) (float64, bool) {
	defer func() {
		if in.Allowed || !in.Slot { // a live run seen while disabled is not a baseline for the next run start
			d.lastPass = max(d.lastPass, in.Pass)
		}
	}()
	if !in.Allowed {
		if in.Slot && d.tracking && in.ID == d.runID {
			d.last = now // paused: keep the live pass and resume it when re-enabled
			return 0, false
		}
		d.clear()
		d.suppressed = false
		return 0, false
	}
	if !in.Slot {
		d.suppressed = false
		if !d.tracking || !d.completed {
			d.clear()
			return 0, false
		}
	}
	if d.suppressed && in.Slot && in.ID == d.suppressID && in.Pass > d.suppressPass && !in.Ended {
		d.suppressed = false
	}
	if in.Slot && d.suppressed && in.ID == d.suppressID {
		return 0, false
	}
	if in.Slot && (!d.tracking || in.ID != d.runID) {
		d.clear()
		d.suppressed = false
		d.tracking, d.runID, d.ignoreUpTo, d.last = true, in.ID, d.lastPass, now
	}
	if in.Slot && in.Pass > d.ignoreUpTo {
		if in.Pass != d.pass {
			d.pass, d.sawRun, d.shown, d.target, d.completed, d.holdUntil, d.last = in.Pass, false, 0, 0, false, time.Time{}, now
		}
		d.target = max(d.target, min(max(in.Fraction, 0), 1))
		switch {
		case !in.Ended:
			d.sawRun = true
		case in.Fraction >= 1:
			d.completed, d.target = true, 1
		case d.sawRun:
			d.suppressed, d.suppressID, d.suppressPass = true, d.runID, d.pass
			d.clear()
			return 0, false
		}
	}
	dt := min(max(now.Sub(d.last), 0), maxFrameStep)
	d.last = now
	d.shown = min(d.target, d.shown+float64(dt)/float64(progressSweep))
	if d.completed && d.shown >= 1 {
		if d.holdUntil.IsZero() {
			d.holdUntil = now.Add(progressHold)
		}
		if !now.Before(d.holdUntil) {
			d.suppressed, d.suppressID, d.suppressPass = true, d.runID, d.pass
			d.clear()
			return 0, false
		}
	}
	return d.shown, true
}
