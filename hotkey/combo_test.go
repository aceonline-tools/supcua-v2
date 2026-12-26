package hotkey

import (
	"testing"

	"github.com/yanmad27/supcua-v2/model"
)

const (
	cLCtrl, cRCtrl, cLShift, cLAlt = 0xA2, 0xA3, 0xA0, 0xA4
	kR, kT                         = 0x52, 0x54
)

func combo(mods ...string) model.Hotkey { return model.Hotkey{Modifiers: mods} }

// stream feeds events and returns the ids fired, in order.
type stream struct {
	d     *ComboDetector
	mods  modTrack
	win   map[uint32]bool // Windows' key state
	seq   uint64
	fired []int
}

func newStream(t *testing.T, binds map[int]struct {
	vk   uint32
	mods []string
}) *stream {
	d := NewComboDetector()
	for id, b := range binds {
		if err := d.Add(id, b.vk, combo(b.mods...)); err != nil {
			t.Fatal(err)
		}
	}
	return &stream{d: d, win: map[uint32]bool{}}
}

func (s *stream) user(vk uint32, down bool) { s.feed(ComboEvent{VK: vk, Down: down}) }
func (s *stream) ours(vk uint32, down bool) { s.feed(ComboEvent{VK: vk, Down: down, Ours: true}) }
func (s *stream) feed(ev ComboEvent) {
	s.seq++
	ev.Seq, ev.Held = s.seq, sampleHeld(ev.VK, func(vk uint32) bool { return s.win[vk] })
	s.mods.stamp(&ev)
	s.win[ev.VK] = ev.Down
	if id := s.d.Feed(ev, true); id != 0 {
		s.fired = append(s.fired, id)
	}
}

type bind = struct {
	vk   uint32
	mods []string
}

func TestComboDetector_OneFirePerPhysicalPress(t *testing.T) {
	s := newStream(t, map[int]bind{1: {kR, []string{"ctrl"}}})
	s.user(cLCtrl, true)
	s.user(kR, true)
	for i := 0; i < 50; i++ {
		s.user(kR, true) // auto-repeat, repeated downs
	}
	s.ours(kR, true) // a script types r ...
	s.ours(kR, false)
	s.user(kR, true) // ... and the repeat resumes
	if len(s.fired) != 1 {
		t.Fatalf("fired %v, want exactly one", s.fired)
	}
	s.user(kR, false)
	s.user(kR, true)
	s.user(kR, false)
	s.user(kR, true) // two very fast taps
	if len(s.fired) != 3 {
		t.Fatalf("fired %v, want one per real up+down", s.fired)
	}
}

func TestComboDetector_ExactModifiersAndOneBindingPerTransition(t *testing.T) {
	s := newStream(t, map[int]bind{1: {kR, []string{"ctrl"}}, 2: {kR, []string{"ctrl", "shift"}}})
	s.user(cLCtrl, true)
	s.user(kR, true)
	s.user(cLShift, true) // a modifier added later does not fire the held key
	s.user(kR, true)
	s.user(kR, false)
	s.user(kR, true)
	s.user(kR, false)
	s.user(cLShift, false)
	s.user(kR, true)
	if len(s.fired) != 3 || s.fired[0] != 1 || s.fired[1] != 2 || s.fired[2] != 1 {
		t.Fatalf("fired %v, want [1 2 1]: Ctrl+R, Ctrl+Shift+R, Ctrl+R, never two from one press", s.fired)
	}
}

func TestComboDetector_ModifierAfterTheKeyDoesNotFire(t *testing.T) {
	s := newStream(t, map[int]bind{1: {kR, []string{"ctrl"}}})
	s.user(kR, true)
	s.user(cLCtrl, true)
	s.user(kR, true)
	if len(s.fired) != 0 {
		t.Fatalf("fired %v", s.fired)
	}
}

func TestComboDetector_EitherSideMatches(t *testing.T) {
	s := newStream(t, map[int]bind{1: {kR, []string{"ctrl"}}})
	s.user(cRCtrl, true)
	s.user(kR, true)
	if len(s.fired) != 1 {
		t.Fatalf("right Ctrl must match: %v", s.fired)
	}
}

func TestComboDetector_OurEvents(t *testing.T) {
	s := newStream(t, map[int]bind{1: {kT, []string{"ctrl"}}})
	// a neutralised t: Ctrl lifted around it, then restored
	s.user(cLCtrl, true)
	s.ours(cLCtrl, false)
	s.ours(kT, true)
	s.ours(cLCtrl, true)
	s.ours(kT, false)
	if len(s.fired) != 0 {
		t.Fatalf("a neutralised t fired %v", s.fired)
	}
	// a script that sends Ctrl+T itself under the user's Ctrl
	s.ours(kT, true)
	s.ours(kT, false)
	if len(s.fired) != 1 {
		t.Fatalf("a script's Ctrl+T must fire once: %v", s.fired)
	}
	// ... and again (its own up lets the next down fire)
	s.ours(kT, true)
	if len(s.fired) != 2 {
		t.Fatalf("fired %v", s.fired)
	}
	// our repeat while our key is down: nothing
	s.ours(kT, true)
	if len(s.fired) != 2 {
		t.Fatalf("our repeat fired %v", s.fired)
	}
}

func TestComboDetector_OurPressNeverChangesPhysicalState(t *testing.T) {
	s := newStream(t, map[int]bind{1: {kT, []string{"ctrl"}}})
	s.user(cLCtrl, true)
	s.ours(kT, true) // script first ...
	s.ours(kT, false)
	s.user(kT, true) // ... then the user: both fire
	if len(s.fired) != 2 {
		t.Fatalf("fired %v, want script then user", s.fired)
	}
	s.user(kT, false)
	s.user(kT, true) // user first, script after the release: both fire
	s.user(kT, false)
	s.ours(kT, true)
	if len(s.fired) != 4 {
		t.Fatalf("fired %v", s.fired)
	}
}

func TestComboDetector_UserHoldsTriggeredKeyWhileScriptSendsIt(t *testing.T) {
	s := newStream(t, map[int]bind{1: {kT, []string{"ctrl"}}})
	s.user(cLCtrl, true)
	s.user(kT, true)
	s.ours(kT, true)
	s.ours(kT, false)
	s.ours(cLCtrl, false) // Ctrl+T sent by a script that holds its own Ctrl
	s.ours(cLCtrl, true)
	s.ours(kT, true)
	s.ours(kT, false)
	s.user(kT, true) // repeat after the script's up
	if len(s.fired) != 1 {
		t.Fatalf("fired %v, want only the user's press", s.fired)
	}
	s.user(kT, false)
	s.ours(kT, true) // released: a script's press fires again
	if len(s.fired) != 2 {
		t.Fatalf("fired %v", s.fired)
	}
}

func TestComboDetector_ResetCountsHeldKeysAsHeld(t *testing.T) {
	s := newStream(t, map[int]bind{1: {kR, []string{"ctrl"}}})
	s.d.Reset([]uint32{cLCtrl, kR})
	s.mods.reset(comboMaskBit(cLCtrl))
	s.win[cLCtrl], s.win[kR] = true, true
	s.user(kR, true) // a repeat of a key that read down at the resync
	s.ours(kR, true)
	if len(s.fired) != 0 {
		t.Fatalf("a held key fired %v", s.fired)
	}
	s.user(kR, false)
	s.user(kR, true)
	if len(s.fired) != 1 {
		t.Fatalf("its next real up+down must fire: %v", s.fired)
	}
}

func TestComboDetector_OnlyComboShapes(t *testing.T) {
	d := NewComboDetector()
	if d.Add(1, kR, model.Hotkey{Key: "r"}) == nil {
		t.Fatal("a hotkey without modifiers is not a combo")
	}
	if d.Add(1, kR, combo("bogus")) == nil {
		t.Fatal("an unknown modifier must be refused")
	}
	if !IsCombo(model.Hotkey{Modifiers: []string{"ctrl"}, Key: "r"}) || IsCombo(model.Hotkey{Modifiers: []string{"ctrl", "shift"}}) || IsCombo(model.Hotkey{Key: "f9"}) {
		t.Fatal("IsCombo shapes")
	}
}
