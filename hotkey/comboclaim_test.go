package hotkey_test

// Exact fire counts for hook events and WM_HOTKEYs in stated interleavings, through the real engine and
// (stuck-modifier tests) the real executor and neutraliser. MODELLED: Windows' key state, its posting of
// WM_HOTKEY (key up before, exact modifiers down: MOD_NOREPEAT), a hook that can be blind (elevated
// window) or silently removed, the keyboard lock hook, and the listener, which reads only when told to.

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/yanmad27/supcua-v2/executor"
	"github.com/yanmad27/supcua-v2/hotkey"
	"github.com/yanmad27/supcua-v2/model"
)

const (
	kW = 0x57
	kR = 0x52
	kT = 0x54
)

type wkbd struct {
	t       *testing.T
	m       *hotkey.ModelEngine
	mu      sync.Mutex
	down    map[uint32]bool // Windows' key state
	dead    bool            // hook silently removed; a reinstall brings it back
	blind   bool            // elevated window in front; a reinstall changes nothing
	unread  bool            // ... and GetAsyncKeyState reads 0 (UIPI)
	locked  bool
	armed   map[uint16]bool
	repairs int
	sent    uint64 // what the hook's count must reach to have reported the last Send
	hidden  int    // our events the hook did not see
	wm      []int
	fires   []int
	combos  []wcombo

	during   func()                     // called while the engine replaces its hook
	inFlight func(vk uint32, down bool) // our event left its hook callback, Windows has not applied it
	applied  func()                     // runs once, right after the next event is applied
	point    func()                     // called wherever a user event may fall during a script run
}

type wcombo struct {
	id   int
	vk   uint32
	mods []string
}

func newWkbd(t *testing.T, combos ...wcombo) *wkbd {
	k := &wkbd{t: t, down: map[uint32]bool{}, combos: combos, point: func() {}}
	k.m = hotkey.NewModelEngine(k.reads, func() {
		if k.during != nil {
			k.during()
		}
		k.mu.Lock()
		k.dead = false
		k.repairs++
		k.mu.Unlock()
	}, nil)
	executor.SetHookWitness(k.m) // as main.go wires it
	t.Cleanup(func() { executor.SetHookWitness(nil); k.m.Close() })
	for _, c := range combos {
		err := k.m.Register(c.id, c.vk, model.Hotkey{Modifiers: c.mods, Key: "x"}, func(id int, _ uint64) {
			k.mu.Lock()
			k.fires = append(k.fires, id)
			k.mu.Unlock()
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return k
}

func ctrlR(t *testing.T) *wkbd { return newWkbd(t, wcombo{1, kR, []string{"ctrl"}}) }

func (k *wkbd) isDown(vk uint32) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.down[vk]
}

func (k *wkbd) reads(vk uint32) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.down[vk] && !k.unread
}

func (k *wkbd) hookSees() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return !k.dead && !k.blind
}

func (k *wkbd) downMods() (m []string) {
	for name, vks := range map[string][2]uint32{"ctrl": {0xA2, 0xA3}, "shift": {0xA0, 0xA1}, "alt": {0xA4, 0xA5}, "win": {0x5B, 0x5C}} {
		if k.isDown(vks[0]) || k.isDown(vks[1]) {
			m = append(m, name)
		}
	}
	slices.Sort(m)
	return
}

func (k *wkbd) key(vk uint32, down, ours bool) {
	if k.locked && !ours {
		held, _ := k.m.Physical(uint16(vk))
		if pass := !down && (k.armed[uint16(vk)] || held); !pass {
			k.m.Observe(vk, down, k.isDown(vk))
			return
		}
		delete(k.armed, uint16(vk))
	}
	if k.hookSees() {
		k.m.Hook(vk, down, ours, k.isDown)
		if ours && k.inFlight != nil {
			k.inFlight(vk, down)
		}
	} else if ours {
		k.hidden++
	}
	was := k.isDown(vk)
	k.mu.Lock()
	k.down[vk] = down
	k.mu.Unlock()
	if down && !was {
		mods := k.downMods()
		for _, c := range k.combos {
			if c.vk == vk && slices.Equal(c.mods, mods) {
				k.wm = append(k.wm, c.id)
			}
		}
	}
	if f := k.applied; f != nil {
		k.applied = nil
		f()
	}
}

// overtake is a user key-down whose hook callback runs while our event is in flight; Windows applies it
// right after ours.
func (k *wkbd) overtake(vk uint32) {
	k.m.Hook(vk, true, false, k.isDown)
	k.applied = func() {
		blind := k.blind
		k.blind = true // its callback already ran
		k.user(int(vk))
		k.blind = blind
	}
}

func (k *wkbd) user(evs ...int) { // positive: down, negative: up
	for _, v := range evs {
		k.key(uint32(max(v, -v)), v > 0, false)
	}
}
func (k *wkbd) script(evs ...int) {
	for _, v := range evs {
		k.key(uint32(max(v, -v)), v > 0, true)
	}
}

// pass is one pass of the listener loop.
func (k *wkbd) pass() bool {
	return k.m.Listen(func() (int, bool) {
		if len(k.wm) == 0 {
			return 0, false
		}
		id := k.wm[0]
		k.wm = k.wm[1:]
		return id, true
	})
}

// listen runs the listener until its queue is empty, plus the pass that finds it empty.
func (k *wkbd) listen() {
	k.m.Settle() // the loop runs every 10 ms: some pass comes after everything sent so far
	for k.pass() {
	}
	k.m.Settle()
}

func (k *wkbd) want(what string, ids ...int) {
	k.t.Helper()
	k.listen()
	k.mu.Lock()
	defer k.mu.Unlock()
	if !slices.Equal(k.fires, ids) {
		k.t.Fatalf("%s: fired %v, want %v", what, k.fires, ids)
	}
}

const (
	ctrl  = 0xA2
	rctrl = 0xA3
	shift = 0xA0
	r     = kR
	w     = kW
)

func TestClaim_FastPressesReachTheDispatcherBeforeTheirWM(t *testing.T) {
	k := ctrlR(t)
	k.user(ctrl, r, -r, r) // down, up, down, then WM, WM
	k.want("two fast presses", 1, 1)
	k.user(-r, r, -r, r, -r, -ctrl) // the listener is late: every key is up again when it reads
	k.want("late listener", 1, 1, 1, 1)
}

func TestClaim_ReleasedCtrlUnseenThenPlainKey(t *testing.T) { // defect 1
	k := ctrlR(t)
	k.user(ctrl, r, -r)
	k.want("Ctrl+R", 1)
	k.blind = true
	k.user(-ctrl)
	k.blind = false
	k.user(r, -r)
	k.want("plain R after an unseen Ctrl-up", 1)
	k.user(ctrl, r, -r)
	k.want("Ctrl+R again", 1, 1)
}

func TestClaim_CtrlPressedUnseen(t *testing.T) { // its mirror
	k := ctrlR(t)
	k.blind = true
	k.user(ctrl)
	k.blind = false
	k.user(r)
	k.want("Ctrl-down never seen", 1)
	k.user(r, r, -r, r)
	k.want("then as usual", 1, 1)
}

func TestClaim_HookSilentlyRemoved(t *testing.T) { // defect 2
	k := ctrlR(t)
	k.user(ctrl)
	k.dead = true
	k.user(r, -r)
	k.want("a short tap with the hook gone", 1)
	if k.repairs != 1 || k.dead {
		t.Fatalf("the missed press must bring the hook back once: %d", k.repairs)
	}
	k.user(r, r, r, -r, r)
	k.want("after the recovery", 1, 1, 1)
	if k.repairs != 1 {
		t.Fatalf("seen presses must not reinstall: %d", k.repairs)
	}
}

func TestClaim_HookGoneHoldWhileTheScriptTypesTheKey(t *testing.T) {
	k := ctrlR(t)
	k.user(ctrl)
	k.dead = true
	k.user(r)
	k.want("backup", 1)
	k.script(-ctrl, r, ctrl, -r) // the script it started types r: MOD_NOREPEAT no longer holds
	k.user(r, r)
	k.want("hardware repeats", 1)
	k.script(-ctrl, r, ctrl, -r)
	k.user(r, -r, r)
	k.want("one more real press", 1, 1)
}

func TestClaim_ScriptTypedKeyUpIsNotARelease(t *testing.T) {
	k := ctrlR(t)
	k.user(ctrl, r)
	k.want("press", 1)
	k.script(-r)
	k.user(r) // the repeat posts another WM_HOTKEY
	if len(k.wm) != 1 {
		t.Fatalf("the model must post it: %v", k.wm)
	}
	k.want("repeat after a script key-up", 1)
	k.script(-r)
	k.user(r, r, r)
	k.want("and again", 1)
}

// The hook sees the script's key-up and is gone before the hardware repeat: that WM_HOTKEY has no claim,
// but the stream explains it. It explains one: the next is a press again.
func TestClaim_HookGoneAfterAScriptKeyUp(t *testing.T) {
	k := ctrlR(t)
	k.user(ctrl, r)
	k.want("press", 1)
	k.script(-r)
	k.user(ctrl) // any later event, so no claim is left over
	k.listen()
	k.dead = true
	k.user(r)
	k.want("repeat, unseen", 1)
	k.blind = true
	k.user(-r, r)
	k.want("next press, unseen", 1, 1)
}

// A script types the held key and the hardware repeat overtakes its key-down on the way into Windows.
func TestClaim_RepeatOvertakesTheScriptsKeyDown(t *testing.T) {
	k := ctrlR(t)
	k.user(ctrl, r)
	k.want("press", 1)
	k.script(-r)
	k.m.Hook(r, true, true, k.isDown)  // our key-down: its hook callback returned, not applied yet
	k.m.Hook(r, true, false, k.isDown) // the repeat still samples R as up
	k.want("hold", 1)
}

func TestClaim_RecoveryPreservesHeldKeys(t *testing.T) { // defect 3
	k := ctrlR(t)
	k.user(ctrl, r)
	k.want("press", 1)
	k.script(-ctrl, r, ctrl, -r) // R reads up although it is held
	k.m.Recover()
	k.user(r)
	k.want("repeat after a recovery", 1)
	k.user(-r, r)
	k.want("next press", 1, 1)
}

func TestClaim_UnseenPressReadAfterARecovery(t *testing.T) { // defect 4a
	k := ctrlR(t)
	k.user(ctrl)
	k.dead = true
	k.user(r, -r)
	k.m.Recover()
	k.want("WM read after the recovery", 1)
	k.dead = true
	k.user(r, -r)
	k.m.Recover()
	k.user(r, -r) // one unseen and one seen press, both WM_HOTKEYs late
	k.want("unseen then seen", 1, 1, 1)
}

func TestClaim_SeenPressReadDuringARecovery(t *testing.T) { // defect 4b
	k := ctrlR(t)
	k.user(ctrl, r) // fired by the hook
	k.m.Settle()
	k.during = func() { k.pass() }
	k.m.Recover()
	k.during = nil
	k.want("its WM_HOTKEY read during the recovery", 1)
	k.user(-r, r)
	k.want("next press", 1, 1)
}

func TestClaim_RepeatsLeaveNoCredit(t *testing.T) {
	k := ctrlR(t)
	k.user(ctrl, r)
	for i := 0; i < 50; i++ {
		k.user(r)
	}
	k.want("hold", 1)
	k.user(-r)
	k.want("hold", 1)
	k.blind = true
	for i := 0; i < 5; i++ {
		k.user(r, -r)
		k.listen()
	}
	k.want("every press after a long hold", 1, 1, 1, 1, 1, 1)

	k = ctrlR(t) // the hook dies in the middle of a hold: at most one press is lost
	k.user(ctrl, r)
	for i := 0; i < 50; i++ {
		k.user(r)
	}
	k.want("hold", 1)
	k.blind = true
	k.user(-r)
	for i := 0; i < 5; i++ {
		k.user(r, -r)
		k.listen()
	}
	if n := len(k.fires); n < 5 || n > 6 {
		t.Fatalf("fired %d, want 6 or one lost", n)
	}
}

// The listener is late and the hook goes blind: the repeats before hide one press, however many they were.
func TestClaim_RepeatsHideAtMostOnePress(t *testing.T) {
	for _, repeats := range []int{2, 50} {
		k := ctrlR(t)
		k.user(ctrl, r)
		k.want("press", 1)
		for i := 0; i < repeats; i++ {
			k.user(r)
		}
		k.blind = true
		k.user(-r, r, -r, r, -r)
		k.want(fmt.Sprintf("two unseen presses after %d repeats, one may be lost", repeats), 1, 1)
		if k.repairs != 1 {
			t.Fatalf("the other must repair the hook: %d", k.repairs)
		}
		k.blind = false
		k.user(r, -r)
		k.want("recovered", 1, 1, 1)
	}
}

// Repeats that sampled R as down while the script's key-up was in flight each post a WM_HOTKEY, and so do
// repeats that sampled Ctrl as up while the restore was. The hook saw them all.
func TestClaim_RepeatsOvertakingOurEventsDoNotFire(t *testing.T) {
	k := ctrlR(t)
	k.user(ctrl, r)
	k.want("press", 1)
	for i := 0; i < 3; i++ {
		k.inFlight = func(uint32, bool) { k.overtake(r) }
		k.script(-r)
		k.inFlight = nil
	}
	if len(k.wm) != 3 {
		t.Fatalf("the model must post them: %v", k.wm)
	}
	k.want("key-up in flight", 1)
	for i := 0; i < 3; i++ {
		k.script(-r, -ctrl)
		k.inFlight = func(uint32, bool) { k.overtake(r) }
		k.script(ctrl)
		k.inFlight = nil
	}
	if len(k.wm) != 3 {
		t.Fatalf("the model must post them: %v", k.wm)
	}
	k.want("restore in flight", 1)
}

func TestClaim_KeyUpUnseen(t *testing.T) {
	for _, unread := range []bool{false, true} {
		k := ctrlR(t)
		k.user(ctrl, r)
		k.want("press", 1)
		k.blind, k.unread = true, unread
		k.user(-r)
		k.blind, k.unread = false, false
		k.user(r)
		k.want("next press after an unseen key-up", 1, 1)
		k.user(r, r)
		k.want("its repeats", 1, 1)
		k.blind, k.unread = true, unread
		k.user(-r, r)
		k.listen()
		k.user(-r, r)
		k.listen()
		// the last repeat the hook saw may have posted a WM_HOTKEY: going blind may cost one press, not two
		if n := len(k.fires); n < 3 || n > 4 {
			t.Fatalf("unseen presses: fired %d, want 4 or one lost", n)
		}
	}
}

func TestClaim_ElevatedWindow(t *testing.T) {
	for _, unread := range []bool{false, true} {
		k := ctrlR(t)
		k.blind, k.unread = true, unread
		k.user(ctrl, r, r, r) // a hold posts one WM_HOTKEY
		k.want("hold", 1)
		k.user(-r, r, -r)
		k.want("press", 1, 1)
		k.user(-ctrl, ctrl, r)
		k.want("new Ctrl hold", 1, 1, 1)
		if k.repairs > 3 {
			t.Fatalf("%d reinstalls for 3 presses", k.repairs)
		}
		k.blind, k.unread = false, false
		k.user(r, r) // back in a normal window, still held
		k.want("repeats seen again", 1, 1, 1)
		k.user(-r, r, -r, -ctrl, r)
		k.want("one more press, then plain R", 1, 1, 1, 1)
	}
}

func TestClaim_TwoCombosOnOneKeyAndBothSides(t *testing.T) {
	k := newWkbd(t, wcombo{1, kR, []string{"ctrl"}}, wcombo{2, kR, []string{"ctrl", "shift"}})
	k.user(ctrl, r, -r, shift, r, -r, -shift, r, shift)
	k.want("seen", 1, 2, 1)
	k.user(-shift, -r)
	k.listen()
	k.blind = true
	k.user(r, -r, shift, r, -r)
	k.want("backup", 1, 2, 1, 1, 2)
	k.blind = false
	k.user(-shift, -ctrl, rctrl, r, -r, ctrl, -rctrl, r)
	k.want("right Ctrl, then a change of side", 1, 2, 1, 1, 2, 1, 1)
}

func TestClaim_ScriptSendsAnotherCombo(t *testing.T) {
	k := newWkbd(t, wcombo{1, kR, []string{"ctrl"}}, wcombo{2, kT, []string{"ctrl"}})
	k.user(ctrl, r)
	k.want("press", 1)
	k.script(ctrl, kT, -kT, -ctrl, ctrl)
	k.want("the script's Ctrl+T starts it once", 1, 2)
	k.script(-ctrl, kT, ctrl, -kT)
	k.want("a neutralised t does not", 1, 2)
}

func TestClaim_BlockedPressesDoNotComeBack(t *testing.T) {
	for name, set := range map[string]func(*hotkey.ModelEngine, bool){"block": (*hotkey.ModelEngine).SetBlocked, "mute": (*hotkey.ModelEngine).SetMuted} {
		for _, blind := range []bool{false, true} {
			k := ctrlR(t)
			k.user(ctrl)
			k.listen()
			k.blind = blind
			set(k.m, true)
			k.user(r, -r)
			set(k.m, false) // its WM_HOTKEY is read only now
			k.want(fmt.Sprintf("%s, blind=%v", name, blind))
			k.user(r)
			k.want("the next press", 1)
		}
	}
	k := ctrlR(t) // swallowed by the lock hook: no WM_HOTKEY, no fire, the state stays true
	k.user(ctrl, r)
	k.want("press", 1)
	k.m.SetBlocked(true)
	k.locked = true
	k.user(-r, r, -r)
	k.locked = false
	k.m.SetBlocked(false)
	k.want("under the lock", 1)
	k.user(r)
	k.want("after it", 1, 1)
}

// A press landing inside a neutralising batch: Windows reads Ctrl up, the user holds it.
func TestClaim_PressInsideABatch(t *testing.T) {
	k := ctrlR(t)
	k.user(ctrl)
	k.script(-ctrl)
	k.user(r)
	k.script(0x41, ctrl, -0x41)
	k.want("between lift and restore", 1)
	k.user(-r, r)
	k.want("next", 1, 1)

	// The hook returned for our Ctrl event, but Windows has not applied it yet when R arrives.
	k = ctrlR(t)
	k.user(ctrl)
	k.script(-ctrl)
	k.m.Hook(ctrl, true, true, k.isDown) // the restore, still in flight
	k.m.Hook(r, true, false, k.isDown)   // R samples Ctrl as up
	k.down[ctrl], k.down[r] = true, true
	k.wm = append(k.wm, 1) // Windows applied Ctrl first, so it posts
	k.want("restore in flight", 1)
	if held, known := k.m.Physical(ctrl); !held || !known {
		t.Fatal("Ctrl is still the user's")
	}
	k.user(-r, r)
	k.want("next", 1, 1)
}

// Defect 1 again, with our own restore as the last thing the hook saw (a click under a held Ctrl).
func TestClaim_ReleasedCtrlUnseenAfterOurRestore(t *testing.T) {
	k := ctrlR(t)
	k.user(ctrl, r, -r)
	k.want("press", 1)
	k.script(-ctrl, ctrl)
	k.blind = true
	k.user(-ctrl)
	k.blind = false
	k.user(r, -r)
	k.want("plain R", 1)
	k.user(r, -r)
	k.want("plain R again", 1)
	if held, _ := k.m.Physical(ctrl); held {
		t.Fatal("the release is known by now")
	}
}

// A Ctrl only a script put down never counts as the user's, through the hook or through WM_HOTKEY.
func TestClaim_StuckCtrlDoesNotFire(t *testing.T) {
	for _, blind := range []bool{false, true} {
		k := ctrlR(t)
		k.user(ctrl, r, -r)
		k.want("press", 1)
		k.script(-ctrl)
		k.user(-ctrl)
		k.script(ctrl) // restored after the release
		k.blind = blind
		k.user(r, -r)
		k.want(fmt.Sprintf("plain R under a stuck Ctrl, blind=%v", blind), 1)
	}
}

// ---- Ctrl+W, release Ctrl during the run, then W alone ----

type simDrv struct{ k *wkbd }

func (d simDrv) Held(mask executor.ModMask) (out []uint16) {
	d.k.point()
	if mask&executor.ModCtrl != 0 {
		for _, v := range []uint16{ctrl, rctrl} {
			if d.k.isDown(uint32(v)) {
				out = append(out, v)
			}
		}
	}
	return
}
func (d simDrv) Physical(vk uint16) (held, known bool) {
	return d.k.m.ModifierHeldSince(uint32(vk), d.k.sent)
}
func (d simDrv) Send(evs []executor.RawEvent) error {
	d.k.sent = d.k.m.InjectedSeen()
	for _, e := range evs {
		if e.Mouse == 0 {
			d.k.sent++
		}
	}
	for _, e := range evs {
		vk := uint32(e.VK)
		if e.Key != "" {
			v, ok := vkOf(e.Key)
			if !ok {
				return fmt.Errorf("unknown key: %s", e.Key)
			}
			vk = uint32(v)
		}
		d.k.point() // before every event of the batch: with a low-level hook a batch is not atomic
		if e.Mouse == 0 {
			d.k.key(vk, !e.Up, true)
		}
	}
	d.k.point()
	return nil
}
func (d simDrv) DownKeys() (out []uint16) {
	for vk := uint32(8); vk < 0xFF; vk++ {
		if d.k.isDown(vk) {
			out = append(out, uint16(vk))
		}
	}
	return
}
func (d simDrv) ArmRelease(vks []uint16) {
	d.k.armed = map[uint16]bool{}
	for _, v := range vks {
		d.k.armed[v] = true
	}
}
func (d simDrv) ClearRelease() { d.k.armed = nil }

type simInput struct {
	msim
	k *wkbd
}

func (s *simInput) plain(n string, down bool) error {
	vk, ok := vkOf(n)
	if !ok {
		return fmt.Errorf("unknown key: %s", n)
	}
	s.k.point()
	s.k.key(uint32(vk), down, true)
	return nil
}
func (s *simInput) KeyDown(n string) error { return s.plain(n, true) }
func (s *simInput) KeyUp(n string) error   { return s.plain(n, false) }
func (s *simInput) MouseLeftDown()         { s.k.point() }
func (s *simInput) MouseLeftUp()           { s.k.point() }
func (s *simInput) LockKeyboard() {
	s.k.point()
	s.k.m.SetBlocked(true)
	s.k.locked = true
	s.k.point()
}
func (s *simInput) UnlockKeyboard() {
	s.k.point()
	if s.k.locked {
		s.k.locked = false
		s.k.m.SetBlocked(false)
	}
	s.k.point()
}
func (s *simInput) UnlockAll() { s.UnlockKeyboard() }

func press(key string, mods ...string) model.Action {
	return model.Action{Type: model.ActionKeyPress, Keys: []model.KeyStroke{{Key: key, Mods: mods}}}
}

var stuckScripts = map[string][]model.Action{
	"keys":              {press("a"), press("w"), {Type: model.ActionMouseLeftClick}},
	"own Ctrl+C":        {press("c", "ctrl"), press("a", "shift")},
	"holds Ctrl at end": {{Type: model.ActionKeyDown, Key: "ctrl"}, press("a")},
	"error":             {{Type: model.ActionKeyDown, Key: "ctrl"}, press("a"), press("nokey")},
	"lock_keyboard":     {press("a"), {Type: model.ActionLockKeyboard}, press("b"), {Type: model.ActionUnlockKeyboard}, press("c")},
	"lock to the end":   {{Type: model.ActionLockKeyboard}, press("b"), press("c", "ctrl")},
}

// runW presses Ctrl+W and runs actions as the run it starts; at the i-th point act(i) may move keys.
func runW(t *testing.T, actions []model.Action, act func(k *wkbd, i int, cancel func())) (k *wkbd, points int) {
	return runWOn(t, false, executor.ModCtrl, actions, act)
}

func runWOn(t *testing.T, blind bool, mask executor.ModMask, actions []model.Action, act func(k *wkbd, i int, cancel func())) (k *wkbd, points int) {
	k = newWkbd(t, wcombo{1, kW, []string{"ctrl"}})
	k.blind = blind
	k.user(ctrl, w)
	k.want("Ctrl+W", 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	busy := false
	k.point = func() {
		if busy {
			return
		}
		busy = true
		act(k, points, cancel)
		points++
		busy = false
	}
	ex := executor.NewExecutor(&simInput{k: k}, nil, 0)
	ex.SetModifierDriver(simDrv{k})
	_ = ex.ExecuteNeutralized(ctx, model.Script{ID: "w", Enabled: true, RunMode: model.RunModeOnce, Actions: actions}, nil, mask)
	k.point = func() {}
	return
}

func TestStuckCtrl_ReleasedAtEveryPointThenWAlone(t *testing.T) {
	for name, actions := range stuckScripts {
		for _, stop := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stop=%v", name, stop), func(t *testing.T) {
				for at, n := 0, 1; at < n; at++ {
					k, points := runW(t, actions, func(k *wkbd, i int, cancel func()) {
						if i == at {
							k.user(-ctrl, -w)
							if stop {
								cancel()
							}
						}
					})
					n = points
					if at >= points {
						break
					}
					if m := k.downMods(); len(m) != 0 {
						t.Errorf("released at point %d of %d: %v left down", at, points, m)
					}
					k.listen()
					before := len(k.fires)
					k.user(w, -w)
					k.listen()
					if len(k.fires) != before {
						t.Errorf("released at point %d of %d: W alone started the script", at, points)
					}
				}
			})
		}
	}
}

// Released and pressed again during the run, at every pair of points: the key state ends as the user's
// hand, and the next W is Ctrl+W.
func TestStuckCtrl_PressedAgainStaysUsable(t *testing.T) {
	for _, name := range []string{"keys", "own Ctrl+C", "holds Ctrl at end"} {
		t.Run(name, func(t *testing.T) {
			for up, n := 0, 1; up < n; up++ {
				for again := up; again < n; again++ {
					k, points := runW(t, stuckScripts[name], func(k *wkbd, i int, _ func()) {
						if i == up {
							k.user(-ctrl, -w)
						}
						if i == again {
							k.user(ctrl)
						}
					})
					n = points
					if up >= points || again >= points {
						continue
					}
					if !k.isDown(ctrl) {
						t.Fatalf("up at %d, down at %d of %d: the user's Ctrl was lifted", up, again, points)
					}
					k.listen()
					before := len(k.fires)
					k.user(w, -w)
					k.listen()
					if len(k.fires) != before+1 {
						t.Fatalf("up at %d, down at %d of %d: Ctrl+W fired %d times", up, again, points, len(k.fires)-before)
					}
				}
			}
		})
	}
}

// The next Ctrl+W overtakes the restore of a batch: it samples Ctrl as up, and the neutraliser compares
// the restore with the user's hand before the listener has read that press's WM_HOTKEY.
func TestStuckCtrl_PressOvertakesTheRestore(t *testing.T) {
	overtaken := false
	k, _ := runW(t, stuckScripts["keys"], func(k *wkbd, i int, _ func()) {
		if i == 0 {
			k.user(-w)
			k.inFlight = func(vk uint32, down bool) {
				if vk == ctrl && down && !overtaken {
					overtaken = true
					k.overtake(w)
				}
			}
		}
	})
	k.inFlight = nil
	if !overtaken {
		t.Fatal("no restore seen")
	}
	if held, known := k.m.Physical(ctrl); !held || !known || !k.isDown(ctrl) {
		t.Fatalf("the user still holds Ctrl: held=%v known=%v, Windows down=%v", held, known, k.isDown(ctrl))
	}
	k.want("that press fires once", 1, 1)
	k.user(-w, w)
	k.want("and the next in the same hold", 1, 1, 1)
}

func TestStuckCtrl_StillHeldKeepsWorking(t *testing.T) {
	for name, actions := range stuckScripts {
		k, _ := runW(t, actions, func(*wkbd, int, func()) {})
		if !k.isDown(ctrl) {
			t.Fatalf("%s: the held Ctrl was lifted", name)
		}
		k.listen()
		before := len(k.fires)
		k.user(-w, w)
		k.listen()
		if len(k.fires) != before+1 {
			t.Fatalf("%s: next Ctrl+W in the same hold fired %d times", name, len(k.fires)-before)
		}
	}
}
