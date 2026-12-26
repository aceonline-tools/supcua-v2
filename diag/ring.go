package diag

import "sync/atomic"

// marker is the dwExtraInfo of the events this app injects (set by Start).
var marker atomic.Uintptr

// Kind is what an Entry records.
type Kind uint8

const (
	KStart     Kind = iota + 1
	KHook           // a modifier event a hook saw
	KKeyOther       // a non-modifier key event: no identity kept
	KInjBefore      // a modifier event about to go into SendInput
	KInjAfter       // the result of that SendInput
	KSwallow        // a hook decision on an event: swallowed or let through
	KRun            // run start / end
	KState          // hook, lock, capture, foreground changes
	KSlow           // a hook callback that took long
	KDecision       // a neutraliser decision that injects nothing
	KMem            // the hook's modifier memory changed
	KText           // a line the consumer wrote (LONG-DOWN, SNAPSHOT, DROPPED): N indexes its text
	KCombo          // a combo decision for a press of a bound hotkey key
	KLive           // did the hook report the batch just sent: N sent, M reported
)

// Src says who produced an entry.
type Src uint8

const (
	SrcNone Src = iota
	SrcCombo
	SrcLock
	SrcCapture
	SrcPreview
	SrcChord
	SrcDiag
)

// Path is the code path that injected an event.
type Path uint8

const (
	PathUnknown Path = iota
	PathPlain
	PathBatch // only a pending value: the driver names each event lift / input / restore
	PathBatchLift
	PathBatchInput
	PathBatchRestore
	PathScriptKey
	PathSettle
	PathFinish
)

// Verdict is a hook's decision on one event.
type Verdict uint8

const (
	VSwallowed Verdict = iota + 1
	VPassInjected
	VPassRelease // lock: first release of an armed key, or a key the user holds
	VPassOther
)

// Entry is one fixed-size record. Aux depends on Kind: Verdict, State, Decision, run code.
type Entry struct {
	Seq   uint64
	T     int64 // microseconds since the session start
	Kind  Kind
	Src   Src
	Path  Path
	Aux   uint8
	Up    bool
	Class uint8 // 0 extra info zero, 1 our marker, 2 another nonzero marker
	Held  bool  // Swallow: a modifier the user holds. Decision: Physical's answer
	Known bool  // Decision: Physical knew
	VK    uint16
	Scan  uint16
	Flags uint32
	N     int64 // count, duration in microseconds, modifier mask
	M     int64
	Err   uint32
}

var modifierVK = [...]uint16{0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5, 0x5B, 0x5C}

// IsModifier reports whether vk is a sided modifier or the generic Shift/Ctrl/Alt.
func IsModifier(vk uint16) bool {
	switch vk {
	case 0x10, 0x11, 0x12, 0x5B, 0x5C, 0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5:
		return true
	}
	return false
}

// sanitize is the one place that keeps ordinary keys out of the log: an event of a key that is not
// a modifier loses its code, scan and flags and becomes "other-key". Every producer goes through it.
func sanitize(e Entry) Entry {
	switch e.Kind {
	case KHook, KSwallow, KInjBefore:
		if !IsModifier(e.VK) {
			e.Kind = KKeyOther
			e.VK, e.Scan, e.Flags = 0, 0, 0
		}
	}
	return e
}

type slot struct {
	turn atomic.Uint64
	e    Entry
}

// ring is a bounded multi-producer single-consumer queue (Vyukov's sequence-slot design): put is a
// CAS loop and a copy, never blocks, never allocates; a full ring counts the lost entry.
type ring struct {
	slots   []slot
	mask    uint64
	tail    atomic.Uint64
	head    uint64 // consumer only
	dropped atomic.Uint64
}

func newRing(n int) *ring {
	if n < 2 || n&(n-1) != 0 {
		panic("diag: ring size must be a power of two")
	}
	r := &ring{slots: make([]slot, n), mask: uint64(n - 1)}
	for i := range r.slots {
		r.slots[i].turn.Store(uint64(i))
	}
	return r
}

// put stores e; its Seq is the slot position, so file order and seq agree, and stamp runs after the slot
// is won (times of concurrent producers may therefore differ by microseconds). It reports false when the
// ring is full.
func (r *ring) put(e Entry, stamp func() int64) bool {
	for {
		pos := r.tail.Load()
		s := &r.slots[pos&r.mask]
		d := int64(s.turn.Load()) - int64(pos)
		switch {
		case d == 0:
			if r.tail.CompareAndSwap(pos, pos+1) {
				e.Seq, e.T = pos+1, stamp()
				s.e = e
				s.turn.Store(pos + 1)
				return true
			}
		case d < 0:
			r.dropped.Add(1)
			return false
		}
	}
}

func (r *ring) pop() (Entry, bool) {
	s := &r.slots[r.head&r.mask]
	if s.turn.Load() != r.head+1 {
		return Entry{}, false
	}
	e := s.e
	s.turn.Store(r.head + r.mask + 1)
	r.head++
	return e, true
}

func classOf(extra uintptr) uint8 {
	switch {
	case extra == 0:
		return 0
	case extra == marker.Load():
		return 1
	}
	return 2
}
