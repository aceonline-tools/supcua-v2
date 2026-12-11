package hotkey

import (
	"errors"
	"reflect"
	"testing"

	"github.com/yanmad27/supcua-v2/model"
)

const (
	vLCtrl, vRCtrl   = 0xA2, 0xA3
	vLShift, vRShift = 0xA0, 0xA1
	vLAlt, vRAlt     = 0xA4, 0xA5
	vLWin            = 0x5B
	vF9, vLeft, vA   = 0x78, 0x25, 0x41
)

func hk(key string, mods ...string) model.Hotkey { return model.Hotkey{Modifiers: mods, Key: key} }

func TestNormalizeChord(t *testing.T) {
	ok := []struct{ in, want []string }{
		{[]string{"LShift", "lctrl"}, []string{"lctrl", "lshift"}},
		{[]string{"shift", "ctrl"}, []string{"ctrl", "shift"}},
		{[]string{"ralt", "rshift"}, []string{"ralt", "rshift"}},
		{[]string{"lctrl", "shift", "alt"}, []string{"lctrl", "alt", "shift"}},
	}
	for _, c := range ok {
		got, err := NormalizeChord(hk("", c.in...), false)
		if err != nil || !reflect.DeepEqual(got.Modifiers, c.want) || got.Key != "" {
			t.Errorf("%v: got %v %v", c.in, got, err)
		}
	}
	bad := []struct {
		mods []string
		want error
	}{
		{[]string{"lctrl"}, ErrChordTooFew},
		{[]string{"lctrl", "rctrl"}, ErrChordSameFamily},
		{[]string{"ctrl", "lctrl"}, ErrChordSameFamily},
		{[]string{"ctrl", "ctrl"}, ErrChordSameFamily},
		{[]string{"ctrl", "bogus"}, ErrChordUnknown},
		{[]string{"ctrl", "win"}, ErrChordWinDisabled},
		{[]string{"lwin", "lshift"}, ErrChordWinDisabled},
	}
	for _, c := range bad {
		if _, err := NormalizeChord(hk("", c.mods...), false); !errors.Is(err, c.want) {
			t.Errorf("%v: err %v want %v", c.mods, err, c.want)
		}
	}
	if _, err := NormalizeChord(hk("", "ctrl", "win"), true); err != nil {
		t.Errorf("win allowed: %v", err)
	}
}

func TestOverlap(t *testing.T) {
	cases := []struct {
		a, b model.Hotkey
		want bool
	}{
		{hk("", "ctrl", "shift"), hk("", "lctrl", "lshift"), true},
		{hk("", "ctrl", "shift"), hk("", "ctrl", "shift"), true},
		{hk("", "lctrl", "lshift"), hk("", "lshift", "lctrl"), true},
		{hk("", "lctrl", "lshift"), hk("", "rctrl", "rshift"), false},
		{hk("", "lctrl", "shift"), hk("", "rctrl", "lshift"), false},
		{hk("", "ctrl", "shift"), hk("", "ctrl", "alt", "shift"), false},
		{hk("", "lctrl", "lshift"), hk("rctrl"), false},
		{hk("", "lctrl", "lshift"), hk("lctrl"), true},
		{hk("", "lctrl", "lshift"), hk("ctrl"), true},
		{hk("", "lctrl", "lshift"), hk("lalt"), false},
		{hk("", "lctrl", "lshift"), hk("f9", "ctrl", "shift"), false},
		{hk("", "lctrl", "lshift"), hk("lctrl", "shift"), false},
		{hk("f9", "ctrl"), hk("f9", "ctrl"), false},
	}
	for _, c := range cases {
		if got := Overlap(c.a, c.b); got != c.want {
			t.Errorf("Overlap(%v,%v)=%v", c.a, c.b, got)
		}
		if got := Overlap(c.b, c.a); got != c.want {
			t.Errorf("Overlap(%v,%v)=%v (swapped)", c.b, c.a, got)
		}
	}
	cc := NewConflictChecker()
	if !cc.Conflicts(hk("f9", "ctrl"), hk("F9", "CTRL")) || cc.Conflicts(hk("f9", "ctrl"), hk("f8", "ctrl")) {
		t.Error("Conflicts must include equality")
	}
}

type step struct {
	vk       uint32
	down     bool
	mouse    bool
	injected bool
	fire     []int
}

func d(vk uint32, fire ...int) step { return step{vk: vk, down: true, fire: fire} }
func u(vk uint32, fire ...int) step { return step{vk: vk, fire: fire} }
func md() step                      { return step{down: true, mouse: true} }
func mu() step                      { return step{mouse: true} }
func inj(s step) step               { s.injected = true; return s }

func TestChordDetector(t *testing.T) {
	cs := hk("", "lctrl", "lshift")
	gcs := hk("", "ctrl", "shift")
	cas := hk("", "lctrl", "lalt", "lshift")
	cases := []struct {
		name  string
		binds map[int]model.Hotkey
		pre   []uint32
		inval int // index of step before which Invalidate runs (-1 none)
		steps []step
	}{
		{"clean tap", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vLCtrl), d(vLShift), u(vLShift), u(vLCtrl, 1)}},
		{"release order irrelevant", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vLShift), d(vLCtrl), u(vLCtrl), u(vLShift, 1)}},
		{"ctrl+shift+F9", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vLCtrl), d(vLShift), d(vF9), u(vF9), u(vLShift), u(vLCtrl)}},
		{"ctrl+shift+arrow", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vLCtrl), d(vLShift), d(vLeft), u(vLeft), u(vLCtrl), u(vLShift)}},
		{"key held before gesture still fires", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vA), d(vLCtrl), d(vLShift), u(vLShift), u(vLCtrl, 1), u(vA)}},
		{"held key with repeats between the modifier downs fires", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vA), d(vLCtrl), d(vA), d(vLShift), d(vA), u(vLShift), u(vLCtrl, 1), u(vA)}},
		{"held key released during the gesture fires", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vA), d(vLCtrl), d(vLShift), u(vA), u(vLShift), u(vLCtrl, 1)}},
		{"held key released and pressed again cancels", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vA), d(vLCtrl), d(vLShift), u(vA), d(vA), u(vLShift), u(vLCtrl), u(vA)}},
		{"held key then a fresh other key cancels", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vA), d(vLCtrl), d(vLShift), d(vF9), u(vLShift), u(vLCtrl)}},
		{"injected fresh down cancels with a key held", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vA), d(vLCtrl), d(vLShift), inj(d(vF9)), u(vLShift), u(vLCtrl)}},
		{"3 mods cancels 2 (alt released first)", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vLCtrl), d(vLShift), d(vLAlt), u(vLAlt), u(vLShift), u(vLCtrl)}},
		{"3 mods cancels 2 (shift released first)", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vLCtrl), d(vLShift), d(vLAlt), u(vLShift), u(vLAlt), u(vLCtrl)}},
		{"3rd modifier first then others: no instant equals", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vLAlt), d(vLCtrl), d(vLShift), u(vLAlt), u(vLCtrl), u(vLShift)}},
		{"partial release and re-press fires once", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vLCtrl), d(vLShift), u(vLShift), d(vLShift), u(vLShift), u(vLCtrl, 1), d(vLCtrl), u(vLCtrl)}},
		{"pre-held key at start is not fresh", map[int]model.Hotkey{1: cs}, []uint32{vA}, -1, []step{d(vLCtrl), d(vLShift), u(vLShift), u(vLCtrl, 1), u(vA)}},
		{"release-first exact: generic, ctrl release order 1", map[int]model.Hotkey{1: gcs}, nil, -1, []step{d(vLCtrl), d(vRCtrl), d(vLShift), u(vRCtrl), u(vLShift), u(vLCtrl, 1)}},
		{"release-first exact: generic, ctrl release order 2", map[int]model.Hotkey{1: gcs}, nil, -1, []step{d(vLCtrl), d(vRCtrl), d(vLShift), u(vLCtrl), u(vLShift), u(vRCtrl, 1)}},
		{"both ctrl sides then shift is exact the moment shift goes down", map[int]model.Hotkey{1: gcs}, nil, -1, []step{d(vLCtrl), d(vRCtrl), d(vLShift), u(vLShift), u(vRCtrl), u(vLCtrl, 1)}},
		{"three-family generic reached via both sides", map[int]model.Hotkey{1: hk("", "ctrl", "alt", "shift")}, nil, -1, []step{d(vLCtrl), d(vRCtrl), d(vLAlt), d(vLShift), u(vRCtrl), u(vLAlt), u(vLShift), u(vLCtrl, 1)}},
		{"killed by an outside modifier stays dead when the set later matches on release", map[int]model.Hotkey{1: gcs}, nil, -1, []step{d(vLCtrl), d(vLAlt), d(vLShift), u(vLAlt), u(vLShift), u(vLCtrl)}},
		{"killed sided binding stays dead after the other side is released", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vLCtrl), d(vRCtrl), d(vLShift), u(vRCtrl), u(vLShift), u(vLCtrl)}},
		{"pre-held modifier at start", map[int]model.Hotkey{1: cs}, []uint32{vLCtrl}, -1, []step{d(vLShift), u(vLShift), u(vLCtrl), d(vLCtrl), d(vLShift), u(vLCtrl), u(vLShift, 1)}},
		{"invalidation mid-gesture", map[int]model.Hotkey{1: cs}, nil, 2, []step{d(vLCtrl), d(vLShift), u(vLShift), u(vLCtrl), d(vLCtrl), d(vLShift), u(vLShift), u(vLCtrl, 1)}},
		{"injected modifier does not arm", map[int]model.Hotkey{1: cs}, nil, -1, []step{inj(d(vLCtrl)), inj(d(vLShift)), inj(u(vLShift)), inj(u(vLCtrl))}},
		{"injected modifier does not join a gesture", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vLCtrl), inj(d(vLShift)), inj(u(vLShift)), u(vLCtrl)}},
		{"injected key cancels armed gesture", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vLCtrl), d(vLShift), inj(d(vF9)), inj(u(vF9)), u(vLShift), u(vLCtrl)}},
		{"injected key outside gesture ignored", map[int]model.Hotkey{1: cs}, nil, -1, []step{inj(d(vF9)), d(vLCtrl), d(vLShift), u(vLShift), u(vLCtrl, 1)}},
		{"mouse button cancels", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vLCtrl), d(vLShift), md(), mu(), u(vLShift), u(vLCtrl)}},
		{"mouse held before gesture still fires", map[int]model.Hotkey{1: cs}, nil, -1, []step{md(), d(vLCtrl), d(vLShift), u(vLShift), u(vLCtrl, 1), mu()}},
		{"fresh mouse down with a button held cancels", map[int]model.Hotkey{1: cs}, nil, -1, []step{md(), d(vLCtrl), d(vLShift), md(), u(vLShift), u(vLCtrl)}},
		{"repeats ignored", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vLCtrl), d(vLShift), d(vLShift), d(vLCtrl), u(vLShift), u(vLCtrl, 1)}},
		{"sided binding ignores other side", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vRCtrl), d(vRShift), u(vRShift), u(vRCtrl)}},
		{"generic matches either side", map[int]model.Hotkey{1: gcs}, nil, -1, []step{d(vRCtrl), d(vLShift), u(vLShift), u(vRCtrl, 1)}},
		{"generic: both ctrls stays alive", map[int]model.Hotkey{1: gcs}, nil, -1, []step{d(vLCtrl), d(vLShift), d(vRCtrl), u(vRCtrl), u(vLShift), u(vLCtrl, 1)}},
		{"sided: other ctrl kills", map[int]model.Hotkey{1: cs}, nil, -1, []step{d(vLCtrl), d(vLShift), d(vRCtrl), u(vRCtrl), u(vLShift), u(vLCtrl)}},
		{"ctrl+shift only fires on its own gesture", map[int]model.Hotkey{1: gcs, 2: cas}, nil, -1, []step{
			d(vLCtrl), d(vLShift), u(vLShift), u(vLCtrl, 1),
			d(vLCtrl), d(vLAlt), d(vLShift), u(vLShift), u(vLAlt), u(vLCtrl, 2),
		}},
		{"ctrl+alt+shift passing through ctrl+shift: only the 3-chord", map[int]model.Hotkey{1: gcs, 2: cas}, nil, -1, []step{
			d(vLCtrl), d(vLShift), d(vLAlt), u(vLAlt), u(vLShift), u(vLCtrl, 2),
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			det := NewChordDetector()
			for id, h := range c.binds {
				if err := det.Add(id, h); err != nil {
					t.Fatal(err)
				}
			}
			if c.pre != nil {
				det.Reset(c.pre)
			}
			for i, s := range c.steps {
				if i == c.inval {
					det.Invalidate()
				}
				got := det.Feed(ChordEvent{VK: s.vk, Down: s.down, Mouse: s.mouse, Injected: s.injected})
				if !reflect.DeepEqual(got, s.fire) && !(len(got) == 0 && len(s.fire) == 0) {
					t.Fatalf("step %d: fired %v, want %v", i, got, s.fire)
				}
			}
		})
	}
}

func TestChordInvalidateAndResetRecovery(t *testing.T) {
	tap := func(det *ChordDetector) []int {
		det.Feed(ChordEvent{VK: vLCtrl, Down: true})
		det.Feed(ChordEvent{VK: vLShift, Down: true})
		det.Feed(ChordEvent{VK: vLShift})
		return det.Feed(ChordEvent{VK: vLCtrl})
	}
	mk := func() *ChordDetector {
		det := NewChordDetector()
		det.Add(1, hk("", "lctrl", "lshift"))
		return det
	}
	det := mk()
	det.Feed(ChordEvent{VK: vA, Down: true})
	det.Invalidate()
	det.Reset([]uint32{vA})
	if got := tap(det); !reflect.DeepEqual(got, []int{1}) {
		t.Fatalf("W held across Invalidate+Reset: %v", got)
	}
	// repeats and the release of the seeded key never cancel
	det.Feed(ChordEvent{VK: vLCtrl, Down: true})
	det.Feed(ChordEvent{VK: vA, Down: true})
	det.Feed(ChordEvent{VK: vLShift, Down: true})
	det.Feed(ChordEvent{VK: vA})
	det.Feed(ChordEvent{VK: vLShift})
	if got := det.Feed(ChordEvent{VK: vLCtrl}); !reflect.DeepEqual(got, []int{1}) {
		t.Fatalf("seeded key repeat/release: %v", got)
	}

	// a lost W key-up corrected by a snapshot without W: a fresh W down cancels
	det = mk()
	det.Feed(ChordEvent{VK: vA, Down: true})
	det.Invalidate()
	det.Reset(nil)
	det.Feed(ChordEvent{VK: vLCtrl, Down: true})
	det.Feed(ChordEvent{VK: vLShift, Down: true})
	det.Feed(ChordEvent{VK: vA, Down: true})
	det.Feed(ChordEvent{VK: vLShift})
	if got := det.Feed(ChordEvent{VK: vLCtrl}); len(got) != 0 {
		t.Fatalf("fresh W after a corrected snapshot must cancel: %v", got)
	}

	// Invalidate mid-gesture: nothing fires until the modifiers are back to neutral, W still held
	det = mk()
	det.Feed(ChordEvent{VK: vA, Down: true})
	det.Feed(ChordEvent{VK: vLCtrl, Down: true})
	det.Feed(ChordEvent{VK: vLShift, Down: true})
	det.Invalidate()
	det.Feed(ChordEvent{VK: vLShift})
	if got := det.Feed(ChordEvent{VK: vLCtrl}); len(got) != 0 {
		t.Fatalf("invalidated gesture fired: %v", got)
	}
	if got := tap(det); !reflect.DeepEqual(got, []int{1}) {
		t.Fatalf("next gesture with W still held: %v", got)
	}
}

func TestChordInjectedAsPhysical(t *testing.T) {
	det := NewChordDetector()
	det.InjectedAsPhysical = true
	det.Add(1, hk("", "lctrl", "lshift"))
	ev := func(vk uint32, down bool) []int { return det.Feed(ChordEvent{VK: vk, Down: down, Injected: true}) }
	ev(vLCtrl, true)
	ev(vLShift, true)
	ev(vLShift, false)
	if got := ev(vLCtrl, false); !reflect.DeepEqual(got, []int{1}) {
		t.Fatalf("got %v", got)
	}
	ev(vLCtrl, true)
	ev(vLShift, true)
	ev(vF9, true)
	ev(vF9, false)
	ev(vLShift, false)
	if got := ev(vLCtrl, false); len(got) != 0 {
		t.Fatalf("injected key must cancel when treated as physical: %v", got)
	}
}

func TestChordRemoveAndMidGestureAdd(t *testing.T) {
	det := NewChordDetector()
	det.Feed(ChordEvent{VK: vLCtrl, Down: true})
	det.Add(1, hk("", "lctrl", "lshift"))
	det.Feed(ChordEvent{VK: vLShift, Down: true})
	det.Feed(ChordEvent{VK: vLShift})
	if got := det.Feed(ChordEvent{VK: vLCtrl}); len(got) != 0 {
		t.Fatalf("binding added mid-gesture must not fire: %v", got)
	}
	det.Remove(1)
	det.Feed(ChordEvent{VK: vLCtrl, Down: true})
	det.Feed(ChordEvent{VK: vLShift, Down: true})
	det.Feed(ChordEvent{VK: vLShift})
	if got := det.Feed(ChordEvent{VK: vLCtrl}); len(got) != 0 {
		t.Fatalf("removed binding fired: %v", got)
	}
}
