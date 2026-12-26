package diag

import "fmt"

// LongDownAfter is how long Windows may read a modifier as down, with no script running, before the
// detector writes one LONG-DOWN line (microseconds).
const LongDownAfter = 2_000_000

// Sample is one reading of the views, as 8-bit masks in the order of modifierVK
// (LShift, RShift, LCtrl, RCtrl, LAlt, RAlt, LWin, RWin).
type Sample struct {
	Win         uint32 // GetAsyncKeyState
	HookMirror  uint32 // what the combo hook saw
	HookUser    uint32 // hook memory: held by the user
	HookLogical uint32 // hook memory: down in the event stream, scripts included
	Fg          uint8  // foreground window: 0 unknown, 1 normal, 2 elevated
}

func idx(vk uint16) int {
	for i, v := range modifierVK {
		if v == vk {
			return i
		}
	}
	return -1
}

func maskText(m uint32) string { return sidedText(int64(m)) }

func updown(b bool) string {
	if b {
		return "down"
	}
	return "up"
}

func fgText(f uint8) string { return [...]string{"unknown", "normal", "elevated"}[min(int(f), 2)] }

type lastInfo struct {
	set bool
	e   Entry
}

// Detector reads the entry stream and, given a Sample, reports a modifier Windows has read as down for
// long while no script runs. It claims nothing about the hardware and injects nothing.
type Detector struct {
	inject  [8]lastInfo // last INJECT-BEFORE per key
	after   Entry       // last INJECT-AFTER
	hookEv  [8]lastInfo // last event our combo hook saw per key
	event   [8]lastInfo // last hook, swallow or injection event per key
	since   [8]int64
	pending [8]bool
	long    [8]bool
	longAt  [8]int64
	run     bool
	lock    bool
}

// Feed updates the detector's memory with one entry, in stream order.
func (d *Detector) Feed(e Entry) {
	i := -1
	switch e.Kind {
	case KHook, KSwallow, KInjBefore:
		i = idx(e.VK)
		if i < 0 && e.Kind == KInjBefore { // a generic Shift/Ctrl/Alt acts on the left key
			i = idx(map[uint16]uint16{0x10: 0xA0, 0x11: 0xA2, 0x12: 0xA4}[e.VK])
		}
	}
	if i >= 0 {
		d.event[i] = lastInfo{true, e}
		switch {
		case e.Kind == KHook && e.Src == SrcCombo:
			d.hookEv[i] = lastInfo{true, e}
		case e.Kind == KInjBefore:
			d.inject[i] = lastInfo{true, e}
		}
	}
	switch e.Kind {
	case KInjAfter:
		d.after = e
	case KRun:
		d.run = e.Aux == RunBeginCode
	case KState:
		switch e.Aux {
		case StLockOn:
			d.lock = true
		case StLockOff:
			d.lock = false
		}
	}
}

func (d *Detector) describe(l lastInfo) string {
	if !l.set {
		return "none"
	}
	e := l.e
	if e.Kind == KInjBefore {
		return fmt.Sprintf("inject path=%s %s t=%dus", e.Path, dir(e.Up), e.T)
	}
	return fmt.Sprintf("%s %s marker=%s t=%dus", e.Src, dir(e.Up), classText(e.Class), e.T)
}

// Tick checks every modifier at time now (microseconds, the timeline of the entries) and returns the
// LONG-DOWN and LONG-DOWN-ENDED lines (without seq and time) it owes. A modifier counts only while no
// script runs; a user who simply holds a key for two seconds is reported too, and the line shows it.
func (d *Detector) Tick(now int64, s Sample) []string {
	var out []string
	for i, vk := range modifierVK {
		bit := uint32(1) << i
		down := s.Win&bit != 0
		switch {
		case !down:
			if d.long[i] {
				cause := "no event seen: the state changed without one"
				if l := d.event[i]; l.set && l.e.T >= d.longAt[i]-LongDownAfter {
					cause = d.describe(l)
				}
				out = append(out, fmt.Sprintf("LONG-DOWN-ENDED key=%s after=%dms ended-by=%s windows=up hook-seen=%s hook-user-held=%s hook-logical=%s",
					vkName(vk), (now-d.longAt[i]+LongDownAfter)/1000, cause,
					updown(s.HookMirror&bit != 0), updown(s.HookUser&bit != 0), updown(s.HookLogical&bit != 0)))
			}
			d.pending[i], d.long[i] = false, false
		case d.long[i]:
		case d.run:
			d.pending[i] = false // a script is running: its own keys are not a finding
		default:
			if !d.pending[i] {
				d.pending[i], d.since[i] = true, now
			}
			if now-d.since[i] >= LongDownAfter {
				d.long[i], d.longAt[i] = true, now
				out = append(out, fmt.Sprintf("LONG-DOWN key=%s windows=down for=%dms | hook-seen=%s hook-user-held=%s hook-logical=%s | last-hook-event=%s | last-injection=%s (last send: accepted=%d of=%d err=%d) | lock=%t foreground=%s",
					vkName(vk), (now-d.since[i])/1000,
					updown(s.HookMirror&bit != 0), updown(s.HookUser&bit != 0), updown(s.HookLogical&bit != 0),
					d.describe(d.hookEv[i]), d.describe(d.inject[i]), d.after.N, d.after.M, d.after.Err, d.lock, fgText(s.Fg)))
			}
		}
	}
	return out
}

// Snapshot is the line that sets the views side by side.
func (d *Detector) Snapshot(label string, s Sample) string {
	return fmt.Sprintf("SNAPSHOT at=%s windows=%s hook-seen=%s hook-user-held=%s hook-logical=%s foreground=%s",
		label, maskText(s.Win), maskText(s.HookMirror), maskText(s.HookUser), maskText(s.HookLogical), fgText(s.Fg))
}
