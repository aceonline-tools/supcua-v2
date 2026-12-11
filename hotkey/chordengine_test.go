package hotkey

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yanmad27/supcua-v2/model"
)

const (
	vkLCtl, vkLShf, vkLAl = 0xA2, 0xA0, 0xA4
	vkKeyW                = 0x57
)

type fakeTransport struct {
	installs, uninstalls atomic.Int32
	fail                 error
}

func (f *fakeTransport) install(*chordEngine) error {
	if f.fail != nil {
		return f.fail
	}
	f.installs.Add(1)
	return nil
}
func (f *fakeTransport) uninstall() { f.uninstalls.Add(1) }

type engRig struct {
	e     *chordEngine
	snaps atomic.Int32
	held  atomic.Pointer[[]uint32]
	mu    sync.Mutex
	fired []int
}

func newEngRig(t *testing.T) *engRig {
	r := &engRig{}
	r.e = newChordEngine(&fakeTransport{}, func() []uint32 {
		r.snaps.Add(1)
		if p := r.held.Load(); p != nil {
			return *p
		}
		return nil
	})
	r.e.dispatch = func(id int, _ uint64, cb HotkeyCallback) {
		r.mu.Lock()
		r.fired = append(r.fired, id)
		r.mu.Unlock()
	}
	return r
}

// add registers without starting the dispatcher goroutine, so tests drive drain() deterministically.
func (r *engRig) add(t *testing.T, mods ...string) int {
	id := r.e.nextID
	r.e.nextID++
	if err := r.e.det.Add(id, model.Hotkey{Modifiers: mods}); err != nil {
		t.Fatal(err)
	}
	r.e.callbacks[id] = func(int, uint64) {}
	return id
}

func (r *engRig) feed(evs ...ChordEvent) {
	for _, ev := range evs {
		r.e.push(ev)
	}
	r.e.drain()
}

func (r *engRig) take() []int {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.fired
	r.fired = nil
	return out
}

func kd(vk uint32) ChordEvent { return ChordEvent{VK: vk, Down: true} }
func ku(vk uint32) ChordEvent { return ChordEvent{VK: vk} }

func TestEngineFiresOnRelease(t *testing.T) {
	r := newEngRig(t)
	id := r.add(t, "lctrl", "lshift")
	r.feed(kd(vkLCtl), kd(vkLShf), ku(vkLShf), ku(vkLCtl))
	if got := r.take(); len(got) != 1 || got[0] != id {
		t.Fatalf("fired %v, want [%d]", got, id)
	}
}

func TestQueueOverflowInvalidatesAndResets(t *testing.T) {
	r := newEngRig(t)
	r.add(t, "lctrl", "lshift")
	r.e.limit = 2
	// the third event (LShift up) is lost; the final release alone must not fire
	r.feed(kd(vkLCtl), kd(vkLShf), ku(vkLShf), ku(vkLCtl))
	if r.e.resets.Load() != 1 {
		t.Fatalf("resets %d, want 1 (Reset after the overflow Invalidate)", r.e.resets.Load())
	}
	if got := r.take(); len(got) != 0 {
		t.Fatalf("fired %v after overflow", got)
	}
	r.e.limit = chordQueueLimit
	r.feed(kd(vkLCtl), kd(vkLShf), ku(vkLShf), ku(vkLCtl))
	if got := r.take(); len(got) != 1 {
		t.Fatalf("detector did not recover after overflow: %v", got)
	}
}

func TestOverflowSnapshotWithModifiersHeldStaysDirtyUntilNeutral(t *testing.T) {
	r := newEngRig(t)
	r.add(t, "lctrl", "lshift")
	r.e.limit = 1
	held := []uint32{vkLCtl, vkLShf}
	r.held.Store(&held)
	r.feed(kd(vkLCtl), kd(vkLShf)) // second one overflows
	r.e.limit = chordQueueLimit
	r.feed(ku(vkLShf), ku(vkLCtl))
	if got := r.take(); len(got) != 0 {
		t.Fatalf("fired %v for a gesture that began before the resync", got)
	}
}

func TestRegistrationCountInstallsAndUninstallsHooks(t *testing.T) {
	ft := &fakeTransport{}
	e := newChordEngine(ft, func() []uint32 { return nil })
	hk := model.Hotkey{Modifiers: []string{"lctrl", "lshift"}}
	cb := func(int, uint64) {}
	if ft.installs.Load() != 0 {
		t.Fatal("hook installed before any registration")
	}
	a, err := e.register(hk, cb)
	if err != nil || !IsChordID(a) {
		t.Fatalf("register: id %d err %v", a, err)
	}
	b, _ := e.register(model.Hotkey{Modifiers: []string{"lctrl", "lalt"}}, cb)
	if ft.installs.Load() != 1 {
		t.Fatalf("installs %d after two registrations, want 1", ft.installs.Load())
	}
	if !e.unregister(a) || ft.uninstalls.Load() != 0 {
		t.Fatalf("hook removed with a binding left (uninstalls %d)", ft.uninstalls.Load())
	}
	if !e.unregister(b) || ft.uninstalls.Load() != 1 {
		t.Fatalf("hook not removed with no bindings (uninstalls %d)", ft.uninstalls.Load())
	}
	if e.unregister(b) {
		t.Fatal("double unregister reported success")
	}
	if _, err := e.register(hk, cb); err != nil || ft.installs.Load() != 2 {
		t.Fatalf("re-register did not reinstall: %v installs %d", err, ft.installs.Load())
	}
	e.unregister(e.nextID - 1)
}

func TestRegisterRejectsNonChordAndInstallFailure(t *testing.T) {
	ft := &fakeTransport{}
	e := newChordEngine(ft, func() []uint32 { return nil })
	if _, err := e.register(model.Hotkey{Modifiers: []string{"ctrl"}, Key: "f9"}, nil); err == nil {
		t.Fatal("combo accepted as chord")
	}
	ft.fail = ErrChordUnsupported
	if _, err := e.register(model.Hotkey{Modifiers: []string{"lctrl", "lshift"}}, func(int, uint64) {}); err == nil {
		t.Fatal("install failure not reported")
	}
	if len(e.callbacks) != 0 || e.installed {
		t.Fatal("failed install left state behind")
	}
}

func TestMuteInvalidatesResetsAndDropsFires(t *testing.T) {
	r := newEngRig(t)
	r.add(t, "lctrl", "lshift")
	r.e.setMuted(true)
	r.e.drain()
	if r.e.resets.Load() != 1 {
		t.Fatalf("mute did not Reset(snapshot): %d", r.e.resets.Load())
	}
	r.feed(kd(vkLCtl), kd(vkLShf), ku(vkLShf), ku(vkLCtl))
	if got := r.take(); len(got) != 0 {
		t.Fatalf("fired while muted: %v", got)
	}
	// a gesture begun while muted must not fire after the unmute
	r.feed(kd(vkLCtl), kd(vkLShf))
	r.e.setMuted(false)
	r.feed(ku(vkLShf), ku(vkLCtl))
	if got := r.take(); len(got) != 0 {
		t.Fatalf("gesture spanning the unmute fired: %v", got)
	}
	if r.e.resets.Load() != 2 {
		t.Fatalf("unmute did not Reset(snapshot): %d", r.e.resets.Load())
	}
	r.feed(kd(vkLCtl), kd(vkLShf), ku(vkLShf), ku(vkLCtl))
	if got := r.take(); len(got) != 1 {
		t.Fatalf("no recovery after unmute: %v", got)
	}
}

func TestBlockedBehavesLikeMute(t *testing.T) {
	r := newEngRig(t)
	r.add(t, "lctrl", "lshift")
	r.e.setBlocked(true)
	r.feed(kd(vkLCtl), kd(vkLShf), ku(vkLShf), ku(vkLCtl))
	if got := r.take(); len(got) != 0 {
		t.Fatalf("fired while blocked: %v", got)
	}
	r.e.setBlocked(true) // nests
	r.e.setBlocked(false)
	if r.e.active() {
		t.Fatal("nested block released early")
	}
	r.e.setBlocked(false)
	r.e.drain()
	if r.e.resets.Load() < 2 {
		t.Fatalf("block transitions must Reset(snapshot): %d", r.e.resets.Load())
	}
	r.feed(kd(vkLCtl), kd(vkLShf), ku(vkLShf), ku(vkLCtl))
	if got := r.take(); len(got) != 1 {
		t.Fatalf("no recovery after block: %v", got)
	}
}

func TestStaleHeldKeyIsCorrectedAtGestureStart(t *testing.T) {
	r := newEngRig(t)
	r.add(t, "lctrl", "lshift")
	held := []uint32{vkKeyW}
	r.held.Store(&held)
	r.feed(kd(vkKeyW)) // W down seen; its key-up is then lost (elevated window had focus)
	r.held.Store(nil)
	r.feed(kd(vkLCtl), kd(vkLShf), kd(vkKeyW), ku(vkKeyW), ku(vkLShf), ku(vkLCtl))
	if got := r.take(); len(got) != 0 {
		t.Fatalf("fresh W after a stale one did not cancel: %v", got)
	}
}

func TestHeldKeyStillPhysicallyDownDoesNotTaint(t *testing.T) {
	r := newEngRig(t)
	id := r.add(t, "lctrl", "lshift")
	held := []uint32{vkKeyW}
	r.held.Store(&held)
	r.feed(kd(vkKeyW))
	r.feed(kd(vkLCtl), kd(vkLShf), kd(vkKeyW), ku(vkLShf), ku(vkLCtl))
	if got := r.take(); len(got) != 1 || got[0] != id {
		t.Fatalf("held W tainted the gesture: %v", got)
	}
}

func TestDispatchRunsOffTheCaller(t *testing.T) {
	e := newChordEngine(&fakeTransport{}, func() []uint32 { return nil })
	done := make(chan struct{})
	e.dispatch(1, 0, func(int, uint64) { close(done) })
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("callback not run")
	}
}

func TestSidedModifierVK(t *testing.T) {
	cases := []struct{ vk, scan, flags, want uint32 }{
		{0x10, 0x2A, 0, 0xA0}, {0x10, 0x36, 0, 0xA1}, {0x10, 0, 0, 0xA0},
		{0x11, 0x1D, 0, 0xA2}, {0x11, 0x1D, 1, 0xA3},
		{0x12, 0x38, 0, 0xA4}, {0x12, 0x38, 1, 0xA5},
		{0xA2, 0x1D, 1, 0xA2}, {0x57, 0x11, 0, 0x57}, {0x5B, 0, 1, 0x5B},
	}
	for _, c := range cases {
		if got := SidedModifierVK(c.vk, c.scan, c.flags); got != c.want {
			t.Errorf("vk %#x scan %#x flags %d: got %#x want %#x", c.vk, c.scan, c.flags, got, c.want)
		}
	}
}

func TestSnapshotVKsSkipsMouseAndGenericModifiers(t *testing.T) {
	down := map[uint32]bool{0x01: true, 0x10: true, 0x11: true, 0xA2: true, 0x57: true}
	got := snapshotVKs(func(vk uint32) bool { return down[vk] })
	if len(got) != 2 || got[0] != 0x57 || got[1] != 0xA2 {
		t.Fatalf("snapshot %v", got)
	}
}
