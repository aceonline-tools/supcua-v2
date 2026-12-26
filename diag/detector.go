package diag

import (
	"fmt"
)

// StuckAfter is how long Windows may read a modifier as down while the hardware reads it up before
// the detector reports it, in microseconds.
const StuckAfter = 500_000

// Sample is one reading of the independent views, as 8-bit masks in the order of modifierVK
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

type lastInfo struct {
	set bool
	e   Entry
}

// Detector reads the entry stream (the hardware view is built from KRaw entries) and, given a
// Sample, reports a modifier Windows holds down that the hardware does not. It injects nothing.
type Detector struct {
	hw      uint32
	hwKnown uint32 // keys whose hardware reading is known: a real device event arrived since the start or the last loss
	rawT    int64
	rawSeen bool
	inject  [8]lastInfo // last INJECT-BEFORE per key
	after   Entry       // last INJECT-AFTER
	event   [8]lastInfo // last event of any source per key
	hookEv  [8]lastInfo // last event our combo hook saw per key
	rawEv   [8]lastInfo // last Raw Input event per key
	since   [8]int64
	pending [8]bool
	stuck   [8]uint8 // 0 none, 1 reported unproven, 2 reported proven
	stuckAt [8]int64
	run     bool
	lock    bool
}

// Feed updates the detector's memory with one entry, in stream order.
func (d *Detector) Feed(e Entry) {
	i := -1
	switch e.Kind {
	case KHook, KRaw, KSwallow, KInjBefore:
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
		case e.Kind == KRaw:
			d.rawEv[i] = lastInfo{true, e}
		}
		if e.Kind == KInjBefore {
			d.inject[i] = lastInfo{true, e}
		}
	}
	switch e.Kind {
	case KRaw:
		d.rawT, d.rawSeen = e.T, true
		if i >= 0 && e.Held { // a real device sent it
			d.hwKnown |= 1 << i
			if e.Up {
				d.hw &^= 1 << i
			} else {
				d.hw |= 1 << i
			}
		}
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

// Invalidate makes every hardware reading unknown: entries were lost, or Raw Input may have missed some.
func (d *Detector) Invalidate() { d.hwKnown = 0 }

// HW is the hardware view built so far.
func (d *Detector) HW() uint32 { return d.hw }

func fgText(f uint8) string { return [...]string{"unknown", "normal", "elevated"}[min(int(f), 2)] }

func (d *Detector) describe(l lastInfo) string {
	if !l.set {
		return "none"
	}
	e := l.e
	switch e.Kind {
	case KInjBefore:
		return fmt.Sprintf("inject path=%s %s t=%dus", e.Path, dir(e.Up), e.T)
	case KRaw:
		src := "no-device"
		if e.Held {
			src = "hardware"
		}
		return fmt.Sprintf("raw %s %s t=%dus", src, dir(e.Up), e.T)
	}
	return fmt.Sprintf("%s %s marker=%s t=%dus", e.Src, dir(e.Up), classText(e.Class), e.T)
}

// Tick checks every modifier at time now (microseconds, the timeline of the entries) and returns the
// STUCK, STUCK-UNPROVEN and STUCK-CLEARED lines (without seq and time) it owes. A modifier is STUCK
// (proven) only when the hardware reading of that key is known; with an unknown reading Windows' state
// cannot be told from a key the user really holds, so the line is STUCK-UNPROVEN.
func (d *Detector) Tick(now int64, s Sample) []string {
	var out []string
	if s.Fg != 1 { // an elevated or unreadable foreground window may hide keys from Raw Input
		d.hwKnown = 0
	}
	for i, vk := range modifierVK {
		bit := uint32(1) << i
		var kind uint8
		if s.Win&bit != 0 && d.hw&bit == 0 {
			kind = 1
			if d.hwKnown&bit != 0 {
				kind = 2
			}
		}
		if kind == 0 {
			if d.stuck[i] > 0 {
				cause := "no event seen: the state changed without one"
				if d.event[i].set && d.event[i].e.T >= d.stuckAt[i]-StuckAfter {
					cause = d.describe(d.event[i])
				}
				out = append(out, fmt.Sprintf("STUCK-CLEARED key=%s was=%s after=%dms cause=%s windows=%s hardware=%s",
					vkName(vk), [...]string{"", "unproven", "proven"}[d.stuck[i]], (now-d.stuckAt[i]+StuckAfter)/1000, cause, updown(s.Win&bit != 0), d.hwText(i)))
			}
			d.pending[i], d.stuck[i] = false, 0
			continue
		}
		if !d.pending[i] {
			d.pending[i], d.since[i] = true, now
		}
		if now-d.since[i] < StuckAfter || kind <= d.stuck[i] {
			continue
		}
		d.stuck[i], d.stuckAt[i] = kind, now
		raw := "never"
		if d.rawSeen {
			raw = fmt.Sprintf("%dms-ago", (now-d.rawT)/1000)
		}
		name, why := "STUCK", ""
		if kind == 1 {
			name = "STUCK-UNPROVEN"
			why = " why=hardware-reading-unknown(no real-device event for this key since the start, a lost entry or a foreground change; Windows may be right)"
		}
		out = append(out, fmt.Sprintf("%s key=%s windows=down hardware=%s for=%dms%s | hook-seen=%s hook-user-held=%s hook-logical=%s | last-injection=%s (last send: accepted=%d of=%d err=%d) | last-hook-event=%s | last-raw-event=%s | run=%t lock=%t foreground=%s raw-input-last-event=%s",
			name, vkName(vk), d.hwText(i), (now-d.since[i])/1000, why,
			updown(s.HookMirror&bit != 0), updown(s.HookUser&bit != 0), updown(s.HookLogical&bit != 0),
			d.describe(d.inject[i]), d.after.N, d.after.M, d.after.Err, d.describe(d.hookEv[i]), d.describe(d.rawEv[i]),
			d.run, d.lock, fgText(s.Fg), raw))
	}
	return out
}

// hwText is the hardware reading of key i: down, up (known) or unknown.
func (d *Detector) hwText(i int) string {
	switch {
	case d.hwKnown&(1<<i) == 0:
		return "unknown"
	case d.hw&(1<<i) != 0:
		return "down"
	}
	return "up(known)"
}

func updown(b bool) string {
	if b {
		return "down"
	}
	return "up"
}

// Snapshot is the line that sets the views side by side.
func (d *Detector) Snapshot(label string, s Sample) string {
	unknown := "none"
	switch u := ^d.hwKnown & 0xFF; u {
	case 0xFF:
		unknown = "all"
	case 0:
	default:
		unknown = maskText(u)
	}
	return fmt.Sprintf("SNAPSHOT at=%s windows=%s hook-seen=%s hook-user-held=%s hook-logical=%s hardware-down=%s hardware-unknown=%s foreground=%s",
		label, maskText(s.Win), maskText(s.HookMirror), maskText(s.HookUser), maskText(s.HookLogical), maskText(d.hw&d.hwKnown), unknown, fgText(s.Fg))
}
