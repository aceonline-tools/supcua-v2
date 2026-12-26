package hotkey

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yanmad27/supcua-v2/model"
)

type comboTT struct {
	fail       error
	reinstalls atomic.Int32
	installs   atomic.Int32
	uninstalls atomic.Int32
}

func (f *comboTT) install(*comboEngine) error {
	if f.fail != nil {
		return f.fail
	}
	f.installs.Add(1)
	return nil
}
func (f *comboTT) reinstall() error { f.reinstalls.Add(1); return f.fail }
func (f *comboTT) uninstall() error { f.uninstalls.Add(1); return nil }

type comboRig struct {
	e     *comboEngine
	tt    *comboTT
	held  atomic.Pointer[[]uint32]
	epoch atomic.Uint64
	mu    sync.Mutex
	fired []int
	eps   []uint64
	win   [256]bool // Windows' key state, test goroutine only
}

func newComboRig(t *testing.T, size int) *comboRig {
	r := &comboRig{tt: &comboTT{}}
	r.e = newComboEngineSized(r.tt, func() []uint32 {
		if p := r.held.Load(); p != nil {
			return *p
		}
		return nil
	}, size)
	r.e.epoch = r.epoch.Load
	r.e.fire = func(id int, ep uint64, cb HotkeyCallback) { cb(id, ep) }
	t.Cleanup(r.e.close)
	return r
}

func (r *comboRig) bind(t *testing.T, id int, vk uint32, mods ...string) {
	t.Helper()
	cb := func(id int, ep uint64) {
		r.mu.Lock()
		r.fired, r.eps = append(r.fired, id), append(r.eps, ep)
		r.mu.Unlock()
	}
	if err := r.e.register(id, vk, model.Hotkey{Modifiers: mods, Key: "x"}, cb); err != nil {
		t.Fatal(err)
	}
}

// settle returns once the dispatcher processed everything queued before it.
func (r *comboRig) settle() { _ = r.e.call(&comboCtl{kind: cctlUnregister, id: -1}) }

func (r *comboRig) user(vk uint32, down bool) { r.key(ComboEvent{VK: vk, Down: down}) }
func (r *comboRig) ours(vk uint32, down bool) { r.key(ComboEvent{VK: vk, Down: down, Ours: true}) }
func (r *comboRig) key(ev ComboEvent) {
	ev.Held = sampleHeld(ev.VK, func(vk uint32) bool { return r.win[vk] })
	r.e.push(ev)
	r.win[ev.VK] = ev.Down
}

// swallowed is a physical event a lock hook ate: Windows' state does not change.
func (r *comboRig) swallowed(vk uint32, down bool) {
	ev := ComboEvent{VK: vk, Down: down}
	if r.win[vk] {
		ev.Held = heldSelf
	}
	r.e.observe(ev)
}
func (r *comboRig) wm(id int) { r.e.hotkey(id, r.e.barrier(), r.epoch.Load()) }
func (r *comboRig) count() int {
	r.settle()
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.fired)
}

func TestComboEngine_LiveFiresFromTheStreamInOrder(t *testing.T) {
	r := newComboRig(t, 64)
	r.bind(t, 1, kR, "ctrl")
	r.bind(t, 2, kT, "ctrl")
	r.user(cLCtrl, true)
	r.epoch.Store(7)
	r.user(kR, true)
	r.settle()
	r.epoch.Store(8)
	r.user(kT, true)
	r.user(kR, true)
	if r.count() != 2 || r.fired[0] != 1 || r.fired[1] != 2 || r.eps[0] != 7 || r.eps[1] != 8 {
		t.Fatalf("fired %v epochs %v, want [1 2] stamped at the event", r.fired, r.eps)
	}
}

func TestComboEngine_HookInstallFailureLeavesTheComboToWMHotkey(t *testing.T) {
	r := newComboRig(t, 64)
	r.tt.fail = errors.New("no hook")
	r.bind(t, 1, kR, "ctrl")
	if _, known := r.e.heldByUser(cLCtrl); known {
		t.Fatal("without a hook nothing is known about the user's hand")
	}
	r.epoch.Store(3)
	r.wm(1)
	r.wm(1)
	if r.count() != 2 || r.eps[0] != 3 {
		t.Fatalf("each WM_HOTKEY is one press without a hook: %v %v", r.fired, r.eps)
	}
	r.tt.fail = nil
	r.wm(1)
	if r.count() != 3 || r.tt.installs.Load() != 1 {
		t.Fatalf("a missed press installs the hook: fired %v installs %d", r.fired, r.tt.installs.Load())
	}
}

func TestComboEngine_FailedReinstallMakesTheUsersHandUnknown(t *testing.T) {
	r := newComboRig(t, 64)
	r.bind(t, 1, kR, "ctrl")
	r.user(cLCtrl, true)
	r.settle()
	if held, known := r.e.heldByUser(cLCtrl); !held || !known {
		t.Fatal("seen by the hook")
	}
	r.tt.fail = errors.New("no hook")
	_ = r.e.recover(nil)
	if _, known := r.e.heldByUser(cLCtrl); known {
		t.Fatal("no hook: the memory may be stale")
	}
	r.tt.fail = nil
	_ = r.e.recover(nil)
	if _, known := r.e.heldByUser(cLCtrl); !known {
		t.Fatal("the hook is back")
	}
}

func TestComboEngine_UnregisterSilencesAndReregisterWorks(t *testing.T) {
	r := newComboRig(t, 64)
	r.bind(t, 1, kR, "ctrl")
	r.bind(t, 2, kT, "ctrl")
	r.user(cLCtrl, true)
	r.e.unregister(1)
	if r.e.owns(1) {
		t.Fatal("unregistered id must not be driven")
	}
	r.user(kR, true)
	r.user(kR, false)
	if r.count() != 0 {
		t.Fatalf("unregistered combo fired %v", r.fired)
	}
	r.bind(t, 3, kR, "ctrl")
	r.user(kR, true)
	if r.count() != 1 || r.fired[0] != 3 {
		t.Fatalf("re-registered combo: %v", r.fired)
	}
	r.e.unregister(3)
	r.e.unregister(2)
	if r.tt.uninstalls.Load() != 1 {
		t.Fatal("the last binding removes the hook")
	}
}

func TestComboEngine_MuteFiresNothingButTracksState(t *testing.T) {
	r := newComboRig(t, 64)
	r.bind(t, 1, kR, "ctrl")
	r.user(cLCtrl, true)
	r.e.setMuted(true)
	r.user(kR, true) // pressed while muted: no fire
	r.e.setMuted(false)
	r.user(kR, true) // its repeat after the unmute must not fire either
	if r.count() != 0 {
		t.Fatalf("fired %v", r.fired)
	}
	r.user(kR, false)
	r.user(kR, true)
	if r.count() != 1 {
		t.Fatalf("fired %v", r.fired)
	}
}

// Lock and capture: physical events they swallow reach the stream through observe.
func TestComboEngine_LockKeepsKeyStateTrue(t *testing.T) {
	r := newComboRig(t, 64)
	r.bind(t, 1, kR, "ctrl")
	r.user(cLCtrl, true)
	r.user(kR, true) // fires
	r.e.setBlocked(true)
	r.swallowed(kR, false) // released during the lock (swallowed, observed)
	r.swallowed(kR, false) // a duplicate report is harmless
	r.e.setBlocked(false)
	r.user(kR, true) // the next press fires once
	if r.count() != 2 {
		t.Fatalf("release during the lock, next press: fired %v, want 2", r.fired)
	}
	r.e.setBlocked(true)
	r.swallowed(kR, true) // repeats swallowed by the lock, still held
	r.e.setBlocked(false)
	r.user(kR, true) // repeats resume after the lock
	if r.count() != 2 {
		t.Fatalf("held through the lock must not re-fire: %v", r.fired)
	}
}

func TestComboEngine_BlockedUserEventsOnlyUpdateStateOursStillFire(t *testing.T) {
	r := newComboRig(t, 64)
	r.bind(t, 1, kT, "ctrl")
	r.user(cLCtrl, true)
	r.e.setBlocked(true)
	r.user(kT, true) // physical, while blocked: state only
	r.ours(kT, true) // a script's Ctrl+T under the lock: fires, as with WM_HOTKEY in v1.19.1
	r.ours(kT, false)
	r.e.setBlocked(false)
	if n := r.count(); n != 1 {
		t.Fatalf("fired %v, want only the script's press", r.fired)
	}
}

// A dropped event may be the script's key-up: a key known as held stays held although it reads up.
func TestComboEngine_OverflowKeepsHeldKeys(t *testing.T) {
	r := newComboRig(t, 4)
	r.bind(t, 1, kR, "ctrl")
	r.user(cLCtrl, true)
	r.user(kR, true)
	if r.count() != 1 {
		t.Fatalf("fired %v", r.fired)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	if err := r.e.register(2, kT, model.Hotkey{Modifiers: []string{"ctrl"}, Key: "t"}, func(int, uint64) { close(entered); <-release }); err != nil {
		t.Fatal(err)
	}
	r.user(kT, true) // its callback stalls the dispatcher
	<-entered
	for i := 0; i < 50; i++ {
		r.ours(0x41, i%2 == 0) // floods the 4-slot queue
	}
	r.ours(kR, true)
	r.ours(kR, false) // dropped
	close(release)
	r.settle()
	r.user(kR, true) // the hardware repeat
	if r.count() != 1 {
		t.Fatalf("the held key fired again after an overflow: %v", r.fired)
	}
	r.user(kR, false)
	r.user(kR, true)
	if r.count() != 2 {
		t.Fatalf("its next real press fires once: %v", r.fired)
	}
}

// The proof of life waits, bounded, for a report that comes late, and only once for one that never comes.
func TestComboEngine_ProofOfLife(t *testing.T) {
	r := newComboRig(t, 64)
	r.bind(t, 1, kR, "ctrl")
	r.user(cLCtrl, true)
	r.e.reportWait = time.Minute
	go r.e.push(ComboEvent{VK: 0x41, Down: true, Ours: true})
	if held, known := r.e.heldSince(cLCtrl, 1); !held || !known {
		t.Fatal("reported late, but reported")
	}
	r.e.reportWait = 0
	if held, known := r.e.heldSince(cLCtrl, 2); held || known {
		t.Fatal("not reported: nothing is known")
	}
	r.e.reportWait = time.Minute
	if _, known := r.e.heldSince(cLCtrl, 2); known { // must not wait a minute again
		t.Fatal("still not reported")
	}
	r.e.push(ComboEvent{VK: 0x41, Ours: true})
	if held, known := r.e.heldSince(cLCtrl, 2); held || !known {
		t.Fatal("the hook sees again, but the hand it remembered is forgotten until the next press")
	}
	r.user(cLCtrl, true)
	if held, known := r.e.heldSince(cLCtrl, 2); !held || !known {
		t.Fatal("pressed again")
	}
}

func TestFireQueue_OrderAndOwnership(t *testing.T) {
	var q fireQueue
	var mu sync.Mutex
	var got []int
	done := make(chan struct{})
	owned := map[int]bool{1: true, 2: false, 3: true}
	for _, id := range []int{1, 2, 3} {
		id := id
		q.push(fireItem{id: id, run: func(id int, _ uint64, _ HotkeyCallback) {
			mu.Lock()
			got = append(got, id)
			mu.Unlock()
			if id == 3 {
				close(done)
			}
		}, still: func(id int) bool { return owned[id] }})
	}
	<-done
	if len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("ran %v, want [1 3]: order kept, the disowned one skipped", got)
	}
}
