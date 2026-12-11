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
	failUninstall        error
	installGate          chan struct{} // non-nil: install parks the dispatcher until it is closed
	installing           chan struct{}
}

func (f *fakeTransport) install(*chordEngine) error {
	if f.installGate != nil {
		close(f.installing)
		<-f.installGate
	}
	if f.fail != nil {
		return f.fail
	}
	f.installs.Add(1)
	return nil
}
func (f *fakeTransport) uninstall() error { f.uninstalls.Add(1); return f.failUninstall }

type engRig struct {
	e     *chordEngine
	ft    *fakeTransport
	snaps atomic.Int32
	held  atomic.Pointer[[]uint32]
	mu    sync.Mutex
	fired []int
}

// newEngRig builds an engine WITHOUT a dispatcher goroutine: tests step it with process(), which is
// exactly what the dispatcher does, so ordering is deterministic.
func newEngRig(size int) *engRig {
	r := &engRig{ft: &fakeTransport{}}
	r.e = newChordEngineSized(r.ft, func() []uint32 {
		r.snaps.Add(1)
		if p := r.held.Load(); p != nil {
			return *p
		}
		return nil
	}, size)
	r.e.clock = func() uint32 { return 0 }
	r.e.dispatch = func(id int, _ uint64, cb HotkeyCallback) {
		r.mu.Lock()
		r.fired = append(r.fired, id)
		r.mu.Unlock()
	}
	return r
}

func (r *engRig) do(c *chordCtl) chordReply {
	c.reply = make(chan chordReply, 1)
	r.e.process(chordMsg{ctl: c})
	return <-c.reply
}

func (r *engRig) add(t *testing.T, mods ...string) int {
	t.Helper()
	rep := r.do(&chordCtl{kind: ctlRegister, hk: model.Hotkey{Modifiers: mods}, cb: func(int, uint64) {}})
	if rep.err != nil {
		t.Fatal(rep.err)
	}
	return rep.id
}

func (r *engRig) ctl(k ctlKind, on bool) { r.e.process(chordMsg{ctl: &chordCtl{kind: k, on: on}}) }

func (r *engRig) feed(evs ...ChordEvent) {
	for _, ev := range evs {
		r.e.process(chordMsg{ev: ev})
	}
}

// pump drains the channel like the dispatcher does.
func (r *engRig) pump() {
	for {
		select {
		case m := <-r.e.in:
			r.e.process(m)
		default:
			return
		}
	}
}

func (r *engRig) take() []int {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.fired
	r.fired = nil
	return out
}

func kd(vk, at uint32) ChordEvent { return ChordEvent{VK: vk, Down: true, Time: at} }
func ku(vk, at uint32) ChordEvent { return ChordEvent{VK: vk, Time: at} }

func gesture(at uint32) []ChordEvent {
	return []ChordEvent{kd(vkLCtl, at), kd(vkLShf, at+10), ku(vkLShf, at+20), ku(vkLCtl, at+30)}
}

func TestEngineFiresOnRelease(t *testing.T) {
	r := newEngRig(64)
	id := r.add(t, "lctrl", "lshift")
	r.feed(gesture(100)...)
	if got := r.take(); len(got) != 1 || got[0] != id {
		t.Fatalf("fired %v, want [%d]", got, id)
	}
}

func TestQueueOverflowInvalidatesAndResets(t *testing.T) {
	r := newEngRig(2)
	r.add(t, "lctrl", "lshift")
	base := r.snaps.Load()
	for _, ev := range gesture(100) { // the channel holds 2: the last two events are lost
		r.e.push(ev)
	}
	if !r.e.overflow.Load() {
		t.Fatal("overflow flag not raised")
	}
	r.pump()
	if r.snaps.Load() != base+1 {
		t.Fatalf("resets %d, want 1 (Invalidate then Reset(snapshot))", r.snaps.Load()-base)
	}
	if got := r.take(); len(got) != 0 {
		t.Fatalf("fired %v after overflow", got)
	}
	r.feed(gesture(500)...)
	if got := r.take(); len(got) != 1 {
		t.Fatalf("no recovery after overflow: %v", got)
	}
}

func TestOverflowSnapshotWithModifiersHeldStaysDirtyUntilNeutral(t *testing.T) {
	r := newEngRig(1)
	r.add(t, "lctrl", "lshift")
	held := []uint32{vkLCtl, vkLShf}
	r.held.Store(&held)
	r.e.push(kd(vkLCtl, 1))
	r.e.push(kd(vkLShf, 2)) // lost
	r.pump()
	r.held.Store(nil)
	r.feed(ku(vkLShf, 3), ku(vkLCtl, 4))
	if got := r.take(); len(got) != 0 {
		t.Fatalf("fired %v for a gesture that began before the resync", got)
	}
}

func TestRegistrationCountInstallsAndUninstallsHooks(t *testing.T) {
	r := newEngRig(64)
	if r.ft.installs.Load() != 0 {
		t.Fatal("hook installed before any registration")
	}
	a := r.add(t, "lctrl", "lshift")
	b := r.add(t, "lctrl", "lalt")
	if !IsChordID(a) || r.ft.installs.Load() != 1 {
		t.Fatalf("id %d installs %d, want chord id and 1 install", a, r.ft.installs.Load())
	}
	if rep := r.do(&chordCtl{kind: ctlUnregister, id: a}); rep.err != nil || r.ft.uninstalls.Load() != 0 {
		t.Fatalf("hook removed with a binding left (uninstalls %d, err %v)", r.ft.uninstalls.Load(), rep.err)
	}
	if rep := r.do(&chordCtl{kind: ctlUnregister, id: b}); rep.err != nil || r.ft.uninstalls.Load() != 1 {
		t.Fatalf("hook not removed with no bindings (uninstalls %d)", r.ft.uninstalls.Load())
	}
	if rep := r.do(&chordCtl{kind: ctlUnregister, id: b}); rep.err == nil {
		t.Fatal("double unregister reported success")
	}
	r.add(t, "lctrl", "lshift")
	if r.ft.installs.Load() != 2 {
		t.Fatalf("re-register did not reinstall: %d", r.ft.installs.Load())
	}
	r.do(&chordCtl{kind: ctlUnregisterAll})
	if r.ft.uninstalls.Load() != 2 {
		t.Fatalf("UnregisterAll left the hooks: %d", r.ft.uninstalls.Load())
	}
}

func TestRegisterFailureLeavesNothingBehind(t *testing.T) {
	r := newEngRig(64)
	rep := r.do(&chordCtl{kind: ctlRegister, hk: model.Hotkey{Modifiers: []string{"ctrl"}, Key: "f9"}, cb: nil})
	if rep.err == nil {
		t.Fatal("combo accepted as chord")
	}
	r.ft.fail = ErrChordUnsupported
	rep = r.do(&chordCtl{kind: ctlRegister, hk: model.Hotkey{Modifiers: []string{"lctrl", "lshift"}}, cb: func(int, uint64) {}})
	if rep.err == nil || len(r.e.callbacks) != 0 || r.e.installed {
		t.Fatalf("failed install left state behind: %v", rep.err)
	}
}

func TestMuteInvalidatesResetsAndDropsFires(t *testing.T) {
	r := newEngRig(64)
	r.add(t, "lctrl", "lshift")
	base := r.snaps.Load()
	r.ctl(ctlMute, true)
	if r.snaps.Load() != base+1 {
		t.Fatal("mute did not Reset(snapshot)")
	}
	r.feed(gesture(100)...)
	if got := r.take(); len(got) != 0 {
		t.Fatalf("fired while muted: %v", got)
	}
	r.feed(kd(vkLCtl, 200), kd(vkLShf, 210)) // begun while muted
	r.ctl(ctlMute, false)
	if r.snaps.Load() != base+2 {
		t.Fatal("unmute did not Reset(snapshot)")
	}
	r.feed(ku(vkLShf, 220), ku(vkLCtl, 230))
	if got := r.take(); len(got) != 0 {
		t.Fatalf("gesture spanning the unmute fired: %v", got)
	}
	r.feed(gesture(400)...)
	if got := r.take(); len(got) != 1 {
		t.Fatalf("no recovery after unmute: %v", got)
	}
}

func TestBlockedBehavesLikeMuteAndNests(t *testing.T) {
	r := newEngRig(64)
	r.add(t, "lctrl", "lshift")
	r.ctl(ctlBlock, true)
	r.ctl(ctlBlock, true)
	r.ctl(ctlBlock, false)
	r.feed(gesture(100)...)
	if got := r.take(); len(got) != 0 {
		t.Fatalf("fired with a block still open: %v", got)
	}
	r.ctl(ctlBlock, false)
	r.feed(gesture(300)...)
	if got := r.take(); len(got) != 1 {
		t.Fatalf("no recovery after block: %v", got)
	}
}

// A mute or block transition at every point of a batch: nothing fires across it.
func TestTransitionAtEveryPointOfABatchNeverFiresAcrossIt(t *testing.T) {
	for _, kind := range []ctlKind{ctlMute, ctlBlock} {
		g := gesture(100)
		for k := 0; k <= len(g); k++ {
			r := newEngRig(64)
			r.add(t, "lctrl", "lshift")
			for i, ev := range g {
				if i == k {
					r.ctl(kind, true)
				}
				r.feed(ev)
			}
			if k == len(g) {
				r.ctl(kind, true)
			}
			want := 0
			if k == len(g) {
				want = 1 // the whole gesture finished before the transition
			}
			if got := r.take(); len(got) != want {
				t.Errorf("kind %d, close at %d: fired %v, want %d", kind, k, got, want)
			}
		}
		for k := 0; k <= len(g); k++ { // opening transition at k, closed at the end
			r := newEngRig(64)
			r.add(t, "lctrl", "lshift")
			r.ctl(kind, true)
			for i, ev := range g {
				if i == k {
					r.ctl(kind, false)
				}
				r.feed(ev)
			}
			want := 0
			if k == 0 {
				want = 1 // the gesture began after the gate opened
			}
			if got := r.take(); len(got) != want {
				t.Errorf("kind %d, open at %d: fired %v, want %d", kind, k, got, want)
			}
		}
	}
}

func TestStaleHeldKeyIsAgedOutAtGestureStart(t *testing.T) {
	r := newEngRig(64)
	r.add(t, "lctrl", "lshift")
	// W down at t=0; its key-up is lost. The queued gesture comes much later with a fresh W.
	r.feed(kd(vkKeyW, 0))
	r.feed(kd(vkLCtl, 5000), kd(vkLShf, 5010), kd(vkKeyW, 5020), ku(vkKeyW, 5030), ku(vkLShf, 5040), ku(vkLCtl, 5050))
	if got := r.take(); len(got) != 0 {
		t.Fatalf("fresh W after a stale one did not cancel: %v", got)
	}
}

func TestStillRepeatingHeldKeyDoesNotTaint(t *testing.T) {
	r := newEngRig(64)
	id := r.add(t, "lctrl", "lshift")
	r.feed(kd(vkKeyW, 0), kd(vkKeyW, 4900)) // repeating
	r.feed(kd(vkLCtl, 5000), kd(vkLShf, 5010), kd(vkKeyW, 5020), ku(vkLShf, 5040), ku(vkLCtl, 5050))
	if got := r.take(); len(got) != 1 || got[0] != id {
		t.Fatalf("held, repeating W tainted the gesture: %v", got)
	}
}

func TestFenceBlocksFiresUntilResync(t *testing.T) {
	r := newEngRig(64)
	r.add(t, "lctrl", "lshift")
	r.ctl(ctlFence, false)
	r.feed(gesture(100)...)
	if got := r.take(); len(got) != 0 {
		t.Fatalf("fired while fenced: %v", got)
	}
	r.feed(gesture(300)...)
	if got := r.take(); len(got) != 0 {
		t.Fatalf("fired while fenced (second gesture): %v", got)
	}
	r.ctl(ctlResync, false)
	r.feed(gesture(500)...)
	if got := r.take(); len(got) != 1 {
		t.Fatalf("no fire after resync: %v", got)
	}
}

func TestPushDoesNotAllocate(t *testing.T) {
	r := newEngRig(8)
	ev := kd(vkLCtl, 1)
	if n := testing.AllocsPerRun(100, func() {
		r.e.push(ev)
		select {
		case <-r.e.in:
		default:
		}
	}); n != 0 {
		t.Fatalf("push allocated %v times with room in the channel", n)
	}
	for i := 0; i < 8; i++ {
		r.e.push(ev)
	}
	if n := testing.AllocsPerRun(100, func() { r.e.push(ev) }); n != 0 {
		t.Fatalf("overflow path allocated %v times", n)
	}
	if !r.e.overflow.Load() {
		t.Fatal("overflow flag not raised")
	}
}

// The dispatcher goroutine for real, under -race: producers, mute toggles and a binding churn.
func TestDispatcherGoroutineUnderConcurrency(t *testing.T) {
	ft := &fakeTransport{}
	e := newChordEngine(ft, func() []uint32 { return nil })
	var fired atomic.Int32
	e.dispatch = func(int, uint64, HotkeyCallback) { fired.Add(1) }
	defer e.close()
	id, err := e.register(model.Hotkey{Modifiers: []string{"lctrl", "lshift"}}, func(int, uint64) {})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := uint32(0); i < 200; i++ {
			for _, ev := range gesture(i * 100) {
				e.push(ev)
			}
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			e.setMuted(true)
			e.setMuted(false)
			e.setBlocked(true)
			e.setBlocked(false)
		}
	}()
	wg.Wait()
	if !e.unregister(id) || ft.uninstalls.Load() != 1 {
		t.Fatal("unregister did not remove the hook")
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

func TestRepeatWindowMs(t *testing.T) {
	cases := []struct{ delay, speed, want uint32 }{
		{0, 31, 433}, {1, 31, 683}, {3, 31, 1183}, {1, 0, 1050}, {3, 0, 1200}, {9, 99, 1183},
	}
	for _, c := range cases {
		if got := repeatWindowMs(c.delay, c.speed); got != c.want {
			t.Errorf("delay %d speed %d: got %d want %d", c.delay, c.speed, got, c.want)
		}
	}
}

func TestMaskBitsAndMouseSwap(t *testing.T) {
	if chordMaskBit(0xA2) != 1<<2 || chordMaskBit(0x01) != 1<<8 || chordMaskBit(0x06) != 1<<12 || chordMaskBit(0x57) != 0 {
		t.Fatal("mask bits")
	}
	if swapMouseBits(1<<8) != 1<<9 || swapMouseBits(1<<9|1<<2) != 1<<8|1<<2 || swapMouseBits(1<<10) != 1<<10 {
		t.Fatal("swap")
	}
}

// ---- supervisor ----

type supRig struct {
	e         *chordEngine
	s         *chordSupervisor
	mirror    atomic.Uint32
	async     atomic.Uint32
	live      atomic.Bool
	reinstall atomic.Int32
	failNext  atomic.Bool
	health    atomic.Value
}

func newSupRig(t *testing.T) *supRig {
	g := &supRig{}
	g.live.Store(true)
	g.e = newChordEngine(&fakeTransport{}, func() []uint32 { return nil })
	g.e.dispatch = func(int, uint64, HotkeyCallback) {}
	g.s = &chordSupervisor{
		e: g.e, tick: 5 * time.Millisecond, backoffMin: 10 * time.Millisecond, backoffMax: 40 * time.Millisecond,
		mirror: g.mirror.Load, async: g.async.Load, seq: func() uint64 { return 0 }, live: g.live.Load,
		reinstall: func(stop <-chan struct{}) error {
			g.reinstall.Add(1)
			if g.failNext.Load() {
				return errChordEngineClosed
			}
			return nil
		},
	}
	g.health.Store("")
	fn := func(r string) { g.health.Store(r) }
	g.e.health.Store(&fn)
	t.Cleanup(func() { g.s.stop(); g.e.close() })
	return g
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestSupervisorStopIsBoundedWhileRecoveryIsParked(t *testing.T) {
	g := newSupRig(t)
	g.live.Store(false)
	parked, release := make(chan struct{}), make(chan struct{})
	g.s.beforeReinstall = func() { close(parked); <-release }
	g.s.start()
	<-parked
	done := make(chan struct{})
	go func() { g.s.stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(chordStopTimeout + time.Second):
		t.Fatal("stop hung with the watchdog parked right before the re-install")
	}
	close(release)
	time.Sleep(50 * time.Millisecond)
	if n := g.reinstall.Load(); n != 0 {
		t.Fatalf("re-install ran %d times after shutdown began", n)
	}
}

func TestSupervisorFencesBeforeReinstallAndStaysFencedOnFailure(t *testing.T) {
	g := newSupRig(t)
	var fired atomic.Int32
	g.e.dispatch = func(int, uint64, HotkeyCallback) { fired.Add(1) }
	if _, err := g.e.register(model.Hotkey{Modifiers: []string{"lctrl", "lshift"}}, func(int, uint64) {}); err != nil {
		t.Fatal(err)
	}
	g.failNext.Store(true)
	g.live.Store(false)
	g.s.start()
	waitFor(t, "unavailable report", func() bool { return g.health.Load() == ReasonChordHookUnavailable })
	for _, ev := range gesture(100) {
		g.e.push(ev)
	}
	time.Sleep(60 * time.Millisecond)
	if fired.Load() != 0 {
		t.Fatal("fired while the hooks were unavailable")
	}
	if g.reinstall.Load() < 2 {
		t.Fatalf("no retry with backoff: %d attempts", g.reinstall.Load())
	}
	g.failNext.Store(false)
	waitFor(t, "recovery report", func() bool { return g.health.Load() == "" })
	for _, ev := range gesture(1000) {
		g.e.push(ev)
	}
	waitFor(t, "fire after resync", func() bool { return fired.Load() == 1 })
}

func TestSupervisorDetectsMouseHookLossAlone(t *testing.T) {
	g := newSupRig(t)
	g.async.Store(1 << 8) // left button down according to the OS; the mouse hook saw nothing
	g.s.start()
	waitFor(t, "recovery of a mouse-only loss", func() bool { return g.reinstall.Load() >= 1 })

	h := newSupRig(t)
	h.mirror.Store(1<<8 | 1<<2)
	h.async.Store(1<<8 | 1<<2)
	h.s.start()
	time.Sleep(60 * time.Millisecond)
	if h.reinstall.Load() != 0 {
		t.Fatal("re-installed with matching state")
	}
}

// ---- control ordering, fence acknowledgment, lifetime ownership, backoff ----

func TestOverflowAppliesControlsInFIFOOrder(t *testing.T) {
	r := newEngRig(8)
	r.add(t, "lctrl", "lshift")
	r.e.in <- chordMsg{ctl: &chordCtl{kind: ctlBlock, on: true}}
	r.e.push(kd(vkLCtl, 1))
	r.e.in <- chordMsg{ctl: &chordCtl{kind: ctlBlock, on: false}}
	r.e.overflow.Store(true)
	r.pump()
	if r.e.blocked != 0 {
		t.Fatalf("blocked = %d after a balanced block/unblock across an overflow, want 0", r.e.blocked)
	}
	r.feed(gesture(500)...)
	if got := r.take(); len(got) != 1 {
		t.Fatalf("fired %v after a balanced block pair, want one fire", got)
	}

	r.e.in <- chordMsg{ctl: &chordCtl{kind: ctlResync}}
	r.e.in <- chordMsg{ctl: &chordCtl{kind: ctlFence}}
	r.e.overflow.Store(true)
	r.pump()
	if !r.e.fenced {
		t.Fatal("an older Resync lifted a newer Fence during overflow recovery")
	}
	r.feed(gesture(900)...)
	if got := r.take(); len(got) != 0 {
		t.Fatalf("fired %v while fenced", got)
	}
}

func TestFenceIsAcknowledgedOnlyAfterTheDispatcherAppliedIt(t *testing.T) {
	g := newSupRig(t)
	ft := &fakeTransport{installGate: make(chan struct{}), installing: make(chan struct{})}
	g.e.transport = ft
	var release sync.Once
	t.Cleanup(func() { release.Do(func() { close(ft.installGate) }) })
	regDone := make(chan error, 1)
	go func() {
		_, err := g.e.register(model.Hotkey{Modifiers: []string{"lctrl", "lshift"}}, func(int, uint64) {})
		regDone <- err
	}()
	<-ft.installing // the dispatcher is parked
	g.live.Store(false)
	ticks := make(chan time.Time)
	g.s.ticks = ticks
	reached := make(chan struct{}, 8)
	g.s.beforeReinstall = func() { reached <- struct{}{} }
	g.s.start()
	ticks <- time.Time{}
	waitFor(t, "fence queued behind the parked dispatcher", func() bool { return len(g.e.in) == 1 })
	select { // the fence is queued but not applied: the recovery must still be waiting for its ack
	case <-reached:
		t.Fatal("re-install began while the dispatcher had not applied the fence")
	case <-time.After(100 * time.Millisecond):
	}
	release.Do(func() { close(ft.installGate) })
	if err := <-regDone; err != nil {
		t.Fatal(err)
	}
	waitFor(t, "re-install after the fence was applied", func() bool { return g.reinstall.Load() >= 1 })
}

func TestFenceWaitIsCancelledByStop(t *testing.T) {
	ft := &fakeTransport{installGate: make(chan struct{}), installing: make(chan struct{})}
	e := newChordEngine(ft, func() []uint32 { return nil })
	var release sync.Once
	t.Cleanup(func() { release.Do(func() { close(ft.installGate) }); e.close() })
	go func() { _, _ = e.register(model.Hotkey{Modifiers: []string{"lctrl", "lshift"}}, func(int, uint64) {}) }()
	<-ft.installing
	stop := make(chan struct{})
	res := make(chan error, 1)
	go func() { res <- e.fence(stop) }()
	close(stop)
	select {
	case err := <-res:
		if err == nil {
			t.Fatal("fence reported applied while the dispatcher was parked")
		}
	case <-time.After(time.Second):
		t.Fatal("fence wait not cancelled by stop")
	}
}

// fakeThread is a hook thread that exits on a successful quit request; failQuits makes that many
// requests fail to be sent first.
type fakeThread struct {
	exited    chan struct{}
	failQuits atomic.Int32
	quits     atomic.Int32
	once      sync.Once
}

func newFakeThread(failQuits int32) *fakeThread {
	th := &fakeThread{exited: make(chan struct{})}
	th.failQuits.Store(failQuits)
	return th
}

func (th *fakeThread) quit() bool {
	th.quits.Add(1)
	if th.failQuits.Add(-1) >= 0 {
		return false
	}
	th.once.Do(func() { close(th.exited) })
	return true
}

func TestHookLifetimeTimeoutBlocksTheNextInstallUntilExit(t *testing.T) {
	var l chordLifetime
	stuck := &fakeThread{exited: make(chan struct{})} // quit "succeeds" but the thread never exits
	stuckQuit := func() bool { stuck.quits.Add(1); return true }
	if err := l.begin(stuck.exited, stuckQuit, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if l.retire(10 * time.Millisecond) {
		t.Fatal("retire confirmed a hook thread that has not exited")
	}
	if err := l.begin(make(chan struct{}), nil, 10*time.Millisecond); err == nil {
		t.Fatal("a second hook lifetime started while the first was unconfirmed")
	}
	close(stuck.exited)
	second := newFakeThread(0)
	if err := l.begin(second.exited, second.quit, 10*time.Millisecond); err != nil {
		t.Fatalf("install refused after the old thread exited: %v", err)
	}
	if !l.retire(10 * time.Millisecond) {
		t.Fatal("retire did not confirm a thread that exited on quit")
	}
}

func TestFailedQuitPostIsRetriedByTheNextAttempt(t *testing.T) {
	var l chordLifetime
	th := newFakeThread(1) // the first quit post fails; the thread stays alive
	if err := l.begin(th.exited, th.quit, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if l.retire(10 * time.Millisecond) {
		t.Fatal("teardown confirmed although the quit post failed and the thread is alive")
	}
	next := newFakeThread(0)
	if err := l.begin(next.exited, next.quit, 50*time.Millisecond); err != nil {
		t.Fatalf("install still refused after the retried quit ended the old thread: %v", err)
	}
	if th.quits.Load() != 2 {
		t.Fatalf("quit sent %d times, want 2 (failed post, then the retry)", th.quits.Load())
	}
}

// lifeTransport is the engine-facing transport with a real chordLifetime over fake threads.
type lifeTransport struct {
	life    chordLifetime
	threads []*fakeThread
	failQ   int32
}

func (lt *lifeTransport) install(*chordEngine) error {
	th := newFakeThread(lt.failQ)
	if err := lt.life.begin(th.exited, th.quit, 10*time.Millisecond); err != nil {
		return err
	}
	lt.threads = append(lt.threads, th)
	return nil
}

func (lt *lifeTransport) uninstall() error {
	if !lt.life.retire(10 * time.Millisecond) {
		return errChordHookBusy
	}
	return nil
}

func TestUninstallTimeoutIsReportedUnavailableAndRegisterFails(t *testing.T) {
	r := newEngRig(64)
	lt := &lifeTransport{failQ: 1 << 20} // every quit post fails: the thread never exits
	r.e.transport = lt
	var health atomic.Value
	health.Store("")
	fn := func(s string) { health.Store(s) }
	r.e.health.Store(&fn)
	t.Cleanup(r.e.close)
	id := r.add(t, "lctrl", "lshift")
	r.do(&chordCtl{kind: ctlUnregister, id: id})
	waitFor(t, "unavailable report", func() bool { return health.Load() == ReasonChordHookUnavailable })
	hk := model.Hotkey{Modifiers: []string{"lctrl", "lshift"}}
	if rep := r.do(&chordCtl{kind: ctlRegister, hk: hk, cb: func(int, uint64) {}}); rep.err != errChordHookBusy {
		t.Fatalf("register while the old hook thread is alive: err %v, want errChordHookBusy", rep.err)
	}
	if len(lt.threads) != 1 {
		t.Fatalf("%d hook threads started, want 1", len(lt.threads))
	}
	lt.threads[0].failQuits.Store(0) // the next retried quit reaches the thread
	r.add(t, "lctrl", "lshift")
	waitFor(t, "cleared report", func() bool { return health.Load() == "" })
}

func TestHealthObserverNeverStallsTheDispatcher(t *testing.T) {
	lt := &lifeTransport{failQ: 1 << 20}
	e := newChordEngine(lt, func() []uint32 { return nil })
	e.dispatch = func(int, uint64, HotkeyCallback) {}
	block := make(chan struct{})
	entered := make(chan struct{}, 4)
	fn := func(string) {
		entered <- struct{}{}
		e.unregisterAll() // re-enters the engine
		<-block
	}
	e.health.Store(&fn)
	t.Cleanup(func() { close(block); e.close() })
	hk := model.Hotkey{Modifiers: []string{"lctrl", "lshift"}}
	within := func(what string, f func()) {
		t.Helper()
		done := make(chan struct{})
		go func() { f(); close(done) }()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatalf("%s stalled behind the health observer", what)
		}
	}
	var id int
	within("register", func() { id, _ = e.register(hk, func(int, uint64) {}) })
	within("unregister (reports unavailable)", func() { e.unregister(id) })
	<-entered
	within("dispatch after the report", func() { _, _ = e.register(hk, func(int, uint64) {}) })
}

func TestStaleSupervisorDoesNotClearUnavailable(t *testing.T) {
	for i := 0; i < 20; i++ { // resync after stop wins or loses its select at random; both must hold
		g := newSupRig(t)
		g.live.Store(false)
		entered := make(chan struct{}, 1)
		g.s.reinstall = func(<-chan struct{}) error {
			entered <- struct{}{}
			for !g.s.stopping.Load() {
				time.Sleep(time.Millisecond)
			}
			return nil // the abandoned recovery "succeeds" after stop
		}
		g.s.start()
		g.e.reportHealth(ReasonChordHookUnavailable) // e.g. an unconfirmed teardown
		waitFor(t, "report delivered", func() bool { return g.health.Load() == ReasonChordHookUnavailable })
		<-entered // the recovery is in flight when shutdown begins
		g.s.stop()
		time.Sleep(20 * time.Millisecond) // let a (wrong) report reach the observer
		g.e.close()
		if h := g.health.Load(); h != ReasonChordHookUnavailable {
			t.Fatalf("run %d: a stale supervisor cleared the report to %q", i, h)
		}
	}
}

func TestReinstallReplyIsMatchedToItsRequest(t *testing.T) {
	b := newChordReplyBox()
	old := b.next()
	b.answer(old, errChordHookBusy) // late answer to an abandoned request
	cur := b.next()
	if err := b.wait(cur, nil, 20*time.Millisecond); err != errChordReplyTimeout {
		t.Fatalf("took %v (the answer to request %d) as the answer to request %d", err, old, cur)
	}
	b.answer(cur, nil)
	if err := b.wait(cur, nil, time.Second); err != nil {
		t.Fatalf("answer to request %d: %v", cur, err)
	}
	if err := b.wait(b.next(), nil, 10*time.Millisecond); err != errChordReplyTimeout {
		t.Fatalf("unanswered request returned %v", err)
	}
}

func TestSupervisorBackoffAppliesWhileHooksLookLive(t *testing.T) {
	g := newSupRig(t)
	g.s.backoffMin, g.s.backoffMax = time.Minute, time.Minute
	ticks := make(chan time.Time)
	var clock atomic.Int64
	g.s.ticks = ticks
	g.s.now = func() time.Time { return time.Unix(0, clock.Load()) }
	tick := func(n int) { // unbuffered: the next send returns only after the previous tick was handled
		for i := 0; i < n; i++ {
			ticks <- time.Time{}
		}
	}
	g.async.Store(1) // persistent mismatch, hooks report live
	g.failNext.Store(true)
	g.s.start()
	tick(50)
	if n := g.reinstall.Load(); n != 1 {
		t.Fatalf("%d re-install attempts within one backoff period while live() stayed true, want 1", n)
	}
	g.async.Store(0) // the mismatch is gone, but the fence from the failed recovery is still up
	g.failNext.Store(false)
	clock.Add(int64(time.Minute))
	tick(2)
	if n := g.reinstall.Load(); n != 2 {
		t.Fatalf("%d re-install attempts after the backoff elapsed, want 2", n)
	}
	waitFor(t, "recovery report", func() bool { return g.health.Load() == "" })
}
