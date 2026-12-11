package hotkey

import (
	"errors"
	"sort"
	"strings"
	"sync"

	"github.com/yanmad27/supcua-v2/model"
)

// Modifier-only ("chord") hotkeys: two or more modifier families and no main key, e.g.
// {"modifiers":["lctrl","lshift"],"key":""}. Platform independent: contract (this file's top half)
// and the firing state machine (ChordDetector, below).

// Modifier families in canonical order.
const (
	FamCtrl = iota
	FamAlt
	FamShift
	FamWin
	numFamilies
)

var familyNames = [numFamilies]string{"ctrl", "alt", "shift", "win"}

// ChordMod is one modifier token: its family and side (0 = either, 'l', 'r').
type ChordMod struct {
	Fam  int
	Side byte
}

func (m ChordMod) Name() string {
	if m.Side == 0 {
		return familyNames[m.Fam]
	}
	return string(m.Side) + familyNames[m.Fam]
}

var (
	ErrChordTooFew      = errors.New("modifier-only hotkey needs at least two modifier families")
	ErrChordSameFamily  = errors.New("modifier-only hotkey repeats a modifier family")
	ErrChordUnknown     = errors.New("unknown modifier")
	ErrChordWinDisabled = errors.New("modifier-only hotkeys with Win are not enabled")
)

// ParseModifierName parses "ctrl", "lctrl", "RShift", ... Unknown names report false.
func ParseModifierName(name string) (ChordMod, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	var side byte
	if len(n) > 1 && (n[0] == 'l' || n[0] == 'r') {
		if _, ok := parseFamily(n[1:]); ok {
			side, n = n[0], n[1:]
		}
	}
	fam, ok := parseFamily(n)
	if !ok {
		return ChordMod{}, false
	}
	return ChordMod{Fam: fam, Side: side}, true
}

func parseFamily(s string) (int, bool) {
	for i, n := range familyNames {
		if n == s {
			return i, true
		}
	}
	return 0, false
}

// IsChord reports whether hk has the modifier-only shape: an empty key with at least one modifier
// token. Whether it is valid is NormalizeChord's call. A legacy bare modifier (Key "rctrl", no
// Modifiers) and modifier+key combos are never chords.
func IsChord(hk model.Hotkey) bool {
	return strings.TrimSpace(hk.Key) == "" && len(hk.Modifiers) > 0
}

// ParseChordMods validates the token list of a chord and returns it in canonical family order.
func ParseChordMods(mods []string, allowWin bool) ([]ChordMod, error) {
	var byFam [numFamilies]*ChordMod
	n := 0
	for _, raw := range mods {
		m, ok := ParseModifierName(raw)
		if !ok {
			return nil, ErrChordUnknown
		}
		if byFam[m.Fam] != nil {
			return nil, ErrChordSameFamily
		}
		mm := m
		byFam[m.Fam] = &mm
		n++
	}
	if n < 2 {
		return nil, ErrChordTooFew
	}
	if byFam[FamWin] != nil && !allowWin {
		return nil, ErrChordWinDisabled
	}
	out := make([]ChordMod, 0, n)
	for _, m := range byFam {
		if m != nil {
			out = append(out, *m)
		}
	}
	return out, nil
}

// NormalizeChord validates hk as a chord and returns it with canonical order and lower-case names,
// sided/generic spelling preserved.
func NormalizeChord(hk model.Hotkey, allowWin bool) (model.Hotkey, error) {
	if !IsChord(hk) {
		return model.Hotkey{}, ErrChordTooFew
	}
	mods, err := ParseChordMods(hk.Modifiers, allowWin)
	if err != nil {
		return model.Hotkey{}, err
	}
	names := make([]string, len(mods))
	for i, m := range mods {
		names[i] = m.Name()
	}
	return model.Hotkey{Modifiers: names, Key: ""}, nil
}

func sideCompat(a, b byte) bool { return a == 0 || b == 0 || a == b }

// chordMods parses a stored chord leniently (win allowed): used by overlap and the detector.
func chordMods(hk model.Hotkey) ([]ChordMod, bool) {
	if !IsChord(hk) {
		return nil, false
	}
	m, err := ParseChordMods(hk.Modifiers, true)
	return m, err == nil
}

// bareModifier reports the modifier of a legacy single bare-modifier hotkey (Key "rctrl" / "ctrl",
// no Modifiers).
func bareModifier(hk model.Hotkey) (ChordMod, bool) {
	if len(hk.Modifiers) != 0 {
		return ChordMod{}, false
	}
	return ParseModifierName(hk.Key)
}

// Overlap reports whether one physical gesture could fire both a and b where HotkeysEqual would
// not say so: chord vs chord of the same families with side-compatible members, and a chord vs a
// legacy bare modifier that the chord contains. Combos with a main key never overlap a chord.
func Overlap(a, b model.Hotkey) bool {
	ca, aok := chordMods(a)
	cb, bok := chordMods(b)
	switch {
	case aok && bok:
		if len(ca) != len(cb) {
			return false
		}
		for i := range ca {
			if ca[i].Fam != cb[i].Fam || !sideCompat(ca[i].Side, cb[i].Side) {
				return false
			}
		}
		return true
	case aok:
		return chordContainsBare(ca, b)
	case bok:
		return chordContainsBare(cb, a)
	}
	return false
}

func chordContainsBare(chord []ChordMod, other model.Hotkey) bool {
	bm, ok := bareModifier(other)
	if !ok {
		return false
	}
	for _, m := range chord {
		if m.Fam == bm.Fam && sideCompat(m.Side, bm.Side) {
			return true
		}
	}
	return false
}

// Conflicts is the full "one gesture could fire both" predicate: equality or overlap.
func (c *ConflictChecker) Conflicts(a, b model.Hotkey) bool {
	return c.HotkeysEqual(a, b) || Overlap(a, b)
}

// ErrChordUnsupported is what RegisterChord returns where the low-level hook transport is absent.
var ErrChordUnsupported = errors.New("modifier-only hotkeys are not available")

// ValidChord reports whether hk is a well-formed chord (Win allowed: whether Win is enabled is a
// validation policy, not a routing one).
func ValidChord(hk model.Hotkey) bool {
	_, ok := chordMods(hk)
	return ok
}

// ChordRegistry is the Manager seam for modifier-only bindings. The Windows Manager implements it
// on top of a ChordDetector fed by the low-level hook; modifier-only bindings never go through
// RegisterHotKey. Unregister (the Manager's existing one) releases the returned id.
type ChordRegistry interface {
	RegisterChord(hk model.Hotkey, cb HotkeyCallback) (int, error)
}

// ---- gesture state machine ----

// Virtual-key codes of the sided modifiers, as the low-level hook reports them.
var chordVKs = map[uint32]ChordMod{
	0xA2: {FamCtrl, 'l'}, 0xA3: {FamCtrl, 'r'},
	0xA4: {FamAlt, 'l'}, 0xA5: {FamAlt, 'r'},
	0xA0: {FamShift, 'l'}, 0xA1: {FamShift, 'r'},
	0x5B: {FamWin, 'l'}, 0x5C: {FamWin, 'r'},
}

// ChordEvent is one keyboard or mouse-button transition, in hook order. Mouse covers any button
// (VK is ignored). Generic modifier VKs (0x10-0x12) are not modifiers here: the hook reports sided
// codes only. Mouse movement and wheel are not events.
type ChordEvent struct {
	VK       uint32
	Down     bool
	Mouse    bool
	Injected bool
	Time     uint32 // LL hook event time in ms (GetTickCount domain); the engine uses it to age held keys
}

type chordBinding struct {
	id         int
	mods       []ChordMod
	alive, hit bool
}

// ChordDetector decides which modifier-only bindings fire from an ordered event stream. It is pure
// and safe for concurrent use; Feed returns ids and invokes nothing.
//
// A gesture runs from the first modifier down (nothing modifier-wise held) to the last modifier up.
// A binding fires once at that final release iff its modifier set was held exactly at some instant
// ("hit"), and it stayed "alive": no modifier outside its set went down, no key or mouse button went
// down during it (one already down when it began does not count, nor do its repeats and release; one
// released and pressed again does), no invalidation. Two same-family modifiers held at once
// (LCtrl+RCtrl) are an exact match for a generic binding of that family (`ctrl`), which matches any
// non-empty set of held sides, but never for a sided one (`lctrl`): the other side is an outside
// modifier and kills it.
type ChordDetector struct {
	// injectedAsPhysical makes injected events count as physical. Set only from _test files and the
	// supcua_integration-tagged seam; production code, config and flags cannot reach it.
	injectedAsPhysical bool

	mu       sync.Mutex
	bindings map[int]*chordBinding
	mods     map[uint32]bool // physical modifiers down
	keys     map[uint32]bool // non-modifier keys and mouse buttons down (mouse keyed by 0)
	mouse    int
	dirty    bool
}

func NewChordDetector() *ChordDetector {
	return &ChordDetector{bindings: map[int]*chordBinding{}, mods: map[uint32]bool{}, keys: map[uint32]bool{}}
}

// Add registers a chord under id. It never fires for a gesture already in progress.
func (d *ChordDetector) Add(id int, hk model.Hotkey) error {
	mods, err := ParseChordMods(hk.Modifiers, true)
	if err != nil || strings.TrimSpace(hk.Key) != "" {
		return ErrChordTooFew
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.bindings[id] = &chordBinding{id: id, mods: mods}
	return nil
}

func (d *ChordDetector) Remove(id int) {
	d.mu.Lock()
	delete(d.bindings, id)
	d.mu.Unlock()
}

// Invalidate marks the stream untrustworthy (event loss/overflow, lock or capture transition,
// mute/suspend change, hook restart): nothing fires until the modifiers are back to neutral. The
// held non-modifier set is kept as last known; M2 calls Reset(snapshot) right after, which replaces it.
func (d *ChordDetector) Invalidate() {
	d.mu.Lock()
	d.dirtyLocked()
	d.clearIfNeutralLocked()
	d.mu.Unlock()
}

// Reset reseeds the state from the keys really down now (startup, or after Invalidate). Modifiers
// held mean "not neutral" until they are all up. Non-modifier keys in the snapshot are pre-held, not
// fresh: they never cancel a gesture (their repeats and release are ignored).
func (d *ChordDetector) Reset(heldVKs []uint32) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.mods, d.keys, d.mouse = map[uint32]bool{}, map[uint32]bool{}, 0
	for _, vk := range heldVKs {
		if _, ok := chordVKs[vk]; ok {
			d.mods[vk] = true
		} else {
			d.keys[vk] = true
		}
	}
	d.dirtyLocked()
	d.clearIfNeutralLocked()
}

func (d *ChordDetector) dirtyLocked() {
	d.dirty = true
	for _, b := range d.bindings {
		b.alive = false
	}
}

func (d *ChordDetector) neutralLocked() bool {
	return len(d.mods) == 0
}

func (d *ChordDetector) clearIfNeutralLocked() {
	if d.dirty && d.neutralLocked() {
		d.dirty = false
	}
}

func (d *ChordDetector) killAllLocked() {
	for _, b := range d.bindings {
		b.alive = false
	}
}

// Feed processes one event and returns the ids that fire (ascending), if any.
func (d *ChordDetector) Feed(ev ChordEvent) []int {
	d.mu.Lock()
	defer d.mu.Unlock()
	injected := ev.Injected && !d.injectedAsPhysical
	mod, isMod := chordVKs[ev.VK]
	if ev.Mouse {
		isMod = false
	}
	switch {
	case isMod:
		if injected {
			return nil
		}
		if ev.Down {
			d.modDownLocked(ev.VK, mod)
			return nil
		}
		return d.modUpLocked(ev.VK)
	case ev.Down:
		if injected {
			if len(d.mods) > 0 {
				d.killAllLocked() // an injected fresh down cancels an armed physical gesture
			}
			return nil
		}
		if !ev.Mouse && d.keys[ev.VK] {
			return nil // auto-repeat of a key that is already down: not fresh
		}
		if ev.Mouse {
			d.mouse++
		} else {
			d.keys[ev.VK] = true
		}
		d.killAllLocked() // a fresh down while no gesture runs is harmless: alive is reset at gesture start
	default:
		if injected {
			return nil
		}
		if ev.Mouse {
			if d.mouse > 0 {
				d.mouse--
			}
		} else {
			delete(d.keys, ev.VK)
		}
		d.clearIfNeutralLocked()
	}
	return nil
}

func (d *ChordDetector) modDownLocked(vk uint32, m ChordMod) {
	if d.mods[vk] {
		return // auto-repeat
	}
	if len(d.mods) == 0 { // a new gesture begins
		born := !d.dirty // keys/buttons already down do not taint: only a fresh down does
		for _, b := range d.bindings {
			b.alive, b.hit = born, false
		}
	}
	d.mods[vk] = true
	for _, b := range d.bindings {
		if !b.alive {
			continue
		}
		covered := false
		for _, bm := range b.mods {
			if bm.Fam == m.Fam && sideCompat(bm.Side, m.Side) {
				covered = true
			}
		}
		if !covered {
			b.alive = false
			continue
		}
		if d.exactLocked(b) {
			b.hit = true
		}
	}
}

// exactLocked: the held modifiers equal the binding's set. A generic binding member matches any
// non-empty set of held sides of its family (LCtrl+RCtrl counts as "ctrl" held); a sided member
// matches only that side held alone. Every held family must be a member of the binding.
func (d *ChordDetector) exactLocked(b *chordBinding) bool {
	var held [numFamilies][]byte
	families := 0
	for vk := range d.mods {
		m := chordVKs[vk]
		if len(held[m.Fam]) == 0 {
			families++
		}
		held[m.Fam] = append(held[m.Fam], m.Side)
	}
	if families != len(b.mods) {
		return false
	}
	for _, bm := range b.mods {
		if len(held[bm.Fam]) == 0 {
			return false
		}
		for _, side := range held[bm.Fam] {
			if !sideCompat(bm.Side, side) {
				return false
			}
		}
	}
	return true
}

func (d *ChordDetector) modUpLocked(vk uint32) []int {
	if !d.mods[vk] {
		return nil
	}
	delete(d.mods, vk)
	if len(d.mods) > 0 {
		for _, b := range d.bindings {
			if b.alive && d.exactLocked(b) {
				b.hit = true // an exact match first reached on a release; hit stays sticky
			}
		}
		return nil
	}
	var fired []int
	if !d.dirty {
		for _, b := range d.bindings {
			if b.alive && b.hit {
				fired = append(fired, b.id)
			}
		}
		sort.Ints(fired)
	}
	d.killAllLocked()
	d.clearIfNeutralLocked()
	return fired
}
