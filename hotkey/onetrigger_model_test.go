package hotkey_test

// One trigger per physical press, on macOS-runnable code.
//
// REAL: the combo engine (ordered stream, one dispatcher, ComboDetector, ordered fire queue),
// app.Controller (queue, pause, ToggleScriptFromHotkey), executor.Executor and the modifier
// neutraliser. MODELLED: the keyboard (logical key state, typematic hardware repeat), the hook
// (every event reaches the engine in order, tagged ours/user), the lock's observer and the router's
// callback. Windows proof: integration/hotkeycombo (listed in ci.yml).

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yanmad27/supcua-v2/app"
	"github.com/yanmad27/supcua-v2/executor"
	"github.com/yanmad27/supcua-v2/model"
)

const (
	vkLCtrl  = 0xA2
	vkRCtrl  = 0xA3
	vkLShift = 0xA0
)

type mkbd struct {
	mu       sync.Mutex
	down     map[uint16]bool // logical key state
	phys     map[uint16]bool
	lastPhys uint16
	pressAt  map[uint16]time.Time
	locked   bool
	t0       time.Time
	b        backend
	singles  map[uint16]func() // single-key hotkeys: fired by the listener's WM_HOTKEY path, not by the engine
	starts   map[string][]int
	ends     map[string][]int
	typed    []string
	done     chan struct{}
}

func vkOf(name string) (uint16, bool) {
	name = strings.ToLower(name)
	switch {
	case len(name) == 1 && name[0] >= 'a' && name[0] <= 'z':
		return uint16(name[0] - 32), true
	case name == "f9":
		return 0x78, true
	case name == "ctrl" || name == "lctrl":
		return vkLCtrl, true
	case name == "shift" || name == "lshift":
		return vkLShift, true
	}
	return 0, false
}

func (k *mkbd) ms() int { return int(time.Since(k.t0) / time.Millisecond) }

// eventLocked applies one key event. src: "user", "hw" (typematic) or "script".
func (k *mkbd) eventLocked(vk uint16, up bool, src string) {
	if k.locked && src != "script" {
		k.b.observe(uint32(vk), !up, k.down[vk]) // swallowed by the lock; its observer reports it
		return
	}
	k.b.event(uint32(vk), !up, src == "script", func(v uint32) bool { return k.down[uint16(v)] })
	k.down[vk] = !up
}

func (k *mkbd) marker(name string) bool {
	switch {
	case strings.HasPrefix(name, "m:"):
		k.starts[name[2:]] = append(k.starts[name[2:]], k.ms())
	case strings.HasPrefix(name, "x:"):
		k.ends[name[2:]] = append(k.ends[name[2:]], k.ms())
	default:
		return false
	}
	return true
}

type msim struct{ k *mkbd }

func (s *msim) MoveMouse(x, y int) error { return nil }
func (s *msim) GetCursorPos() (int, int) { return 0, 0 }
func (s *msim) MouseLeftDown()           {}
func (s *msim) MouseLeftUp()             {}
func (s *msim) MouseRightDown()          {}
func (s *msim) MouseRightUp()            {}
func (s *msim) KeyDown(n string) error {
	s.k.mu.Lock()
	defer s.k.mu.Unlock()
	if s.k.marker(n) {
		return nil
	}
	if vk, ok := vkOf(n); ok {
		s.k.typed = append(s.k.typed, fmt.Sprintf("%s@%d", n, s.k.ms()))
		s.k.eventLocked(vk, false, "script")
	}
	return nil
}
func (s *msim) KeyUp(n string) error {
	if vk, ok := vkOf(n); ok {
		s.k.mu.Lock()
		s.k.eventLocked(vk, true, "script")
		s.k.mu.Unlock()
	}
	return nil
}
func (s *msim) LockMouse()      {}
func (s *msim) UnlockMouse()    {}
func (s *msim) LockKeyboard()   {}
func (s *msim) UnlockKeyboard() {}
func (s *msim) UnlockAll()      {}

type mdrv struct{ k *mkbd }

func (d *mdrv) Held(mask executor.ModMask) (out []uint16) {
	d.k.mu.Lock()
	defer d.k.mu.Unlock()
	if mask&executor.ModCtrl != 0 {
		for _, v := range []uint16{vkLCtrl, vkRCtrl} {
			if d.k.down[v] {
				out = append(out, v)
			}
		}
	}
	return
}
func (d *mdrv) Send(ev []executor.RawEvent) error {
	d.k.mu.Lock()
	defer d.k.mu.Unlock()
	for _, e := range ev {
		if e.Key != "" && d.k.marker(e.Key) {
			continue
		}
		vk := e.VK
		if vk == 0 {
			var ok bool
			if vk, ok = vkOf(e.Key); !ok {
				continue
			}
			if !e.Up {
				d.k.typed = append(d.k.typed, fmt.Sprintf("%s@%d", e.Key, d.k.ms()))
			}
		}
		if vk == 0xE8 {
			continue
		}
		d.k.eventLocked(vk, e.Up, "script")
	}
	return nil
}
func (d *mdrv) Physical(vk uint16) (held, known bool) { return d.k.b.physical(vk) }
func (d *mdrv) DownKeys() []uint16                    { return nil }
func (d *mdrv) ArmRelease([]uint16)                   {}
func (d *mdrv) ClearRelease()                         {}

// typer builds a script that types keys. "mod+key" is a stroke with that modifier, "waitN" pauses.
func typer(id, trig, mods string, typed ...string) model.Script {
	acts := []model.Action{{Type: model.ActionKeyDown, Key: "m:" + id}}
	for _, key := range typed {
		switch {
		case strings.HasPrefix(key, "wait"):
			var w int
			fmt.Sscanf(key, "wait%d", &w)
			acts = append(acts, model.Action{Type: model.ActionDelay, DelayMs: w})
		case strings.Contains(key, "+"):
			i := strings.Index(key, "+")
			acts = append(acts, model.Action{Type: model.ActionKeyPress, Keys: []model.KeyStroke{{Key: key[i+1:], Mods: []string{key[:i]}}}})
		default:
			acts = append(acts, model.Action{Type: model.ActionKeyPress, Key: key})
		}
	}
	acts = append(acts, model.Action{Type: model.ActionKeyDown, Key: "x:" + id})
	s := model.Script{ID: id, Name: id, Enabled: true, RunMode: model.RunModeOnce, Actions: acts, HotkeyMode: model.HotkeyModeToggle}
	s.ToggleHotkey = &model.Hotkey{Key: trig}
	if mods != "" {
		s.ToggleHotkey.Modifiers = strings.Split(mods, ",")
	}
	return s
}

type ustep struct {
	at   int
	what string // ctrl+down ctrl+up shift+down shift+up down:<k> up:<k> lock:on lock:off
}

func tap(at, dur int, key string) []ustep {
	return []ustep{{at, "down:" + key}, {at + dur, "up:" + key}}
}
func hold(from, to int) []ustep { return []ustep{{from, "ctrl+down"}, {to, "ctrl+up"}} }
func steps(parts ...[]ustep) (out []ustep) {
	for _, p := range parts {
		out = append(out, p...)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].at < out[j-1].at; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return
}

type scen struct {
	name       string
	delayMs    int
	keyPressMs int
	repeatMs   int // typematic delay
	pauseFrom  int // typematic stops this long after the press ...
	pauseTo    int // ... and resumes this long after it (0: never pauses)
	windowMs   int
	scripts    []model.Script
	steps      []ustep
	// expected: callbacks (the engine's fires) and runs per script id
	wantCallbacks int
	wantRuns      map[string]int
}

func run(t *testing.T, sc scen) *mkbd {
	t.Helper()
	k := &mkbd{down: map[uint16]bool{}, phys: map[uint16]bool{}, pressAt: map[uint16]time.Time{}, done: make(chan struct{}),
		starts: map[string][]int{}, ends: map[string][]int{}}
	k.t0 = time.Now()
	ex := executor.NewExecutor(&msim{k}, nil, sc.keyPressMs)
	ex.SetModifierDriver(&mdrv{k})
	c := app.NewController(ex, nil, nil, nil)
	c.SetInterScriptDelay(func() time.Duration { return time.Duration(sc.delayMs) * time.Millisecond })
	k.b = newBackend(func(vk uint32) bool {
		k.mu.Lock()
		defer k.mu.Unlock()
		return k.down[uint16(vk)]
	}, c.HotkeyEpoch)
	var cb atomic.Int32
	k.singles = map[uint16]func(){}
	for i, s := range sc.scripts {
		s := s
		vk, _ := vkOf(s.ToggleHotkey.Key)
		fire := func(_ int, epoch uint64) {
			cb.Add(1)
			c.ToggleScriptFromHotkey(s, epoch)
		}
		if len(s.ToggleHotkey.Modifiers) == 0 {
			k.singles[vk] = func() { go fire(0, c.HotkeyEpoch()) }
			continue
		}
		k.b.register(i+1, uint32(vk), *s.ToggleHotkey, fire)
	}
	repeat := func(vk uint16, pressed time.Time) {
		time.Sleep(time.Duration(sc.repeatMs) * time.Millisecond)
		for {
			select {
			case <-k.done:
				return
			default:
			}
			k.mu.Lock()
			still := k.phys[vk] && k.lastPhys == vk && k.pressAt[vk].Equal(pressed) // typematic repeats the last key only
			el := int(time.Since(pressed) / time.Millisecond)
			if still && !(sc.pauseTo > 0 && el >= sc.pauseFrom && el < sc.pauseTo) {
				k.eventLocked(vk, false, "hw")
			}
			k.mu.Unlock()
			if !still {
				return
			}
			time.Sleep(33 * time.Millisecond)
		}
	}
	for _, st := range sc.steps {
		time.Sleep(time.Until(k.t0.Add(time.Duration(st.at) * time.Millisecond)))
		k.mu.Lock()
		switch st.what {
		case "ctrl+down":
			k.phys[vkLCtrl] = true
			k.eventLocked(vkLCtrl, false, "user")
		case "ctrl+up":
			k.phys[vkLCtrl] = false
			k.eventLocked(vkLCtrl, true, "user")
		case "shift+down":
			k.phys[vkLShift] = true
			k.eventLocked(vkLShift, false, "user")
		case "shift+up":
			k.phys[vkLShift] = false
			k.eventLocked(vkLShift, true, "user")
		case "lock:on":
			k.locked = true
			k.b.setBlocked(true)
		case "lock:off":
			k.locked = false
			k.b.setBlocked(false)
		default:
			if strings.HasPrefix(st.what, "down:") {
				vk, _ := vkOf(st.what[5:])
				now := time.Now()
				was := k.phys[vk]
				k.phys[vk], k.lastPhys, k.pressAt[vk] = true, vk, now
				k.eventLocked(vk, false, "user")
				if f := k.singles[vk]; f != nil && !was {
					f()
				}
				go repeat(vk, now)
			} else if strings.HasPrefix(st.what, "up:") {
				vk, _ := vkOf(st.what[3:])
				k.phys[vk] = false
				k.eventLocked(vk, true, "user")
			}
		}
		k.mu.Unlock()
	}
	time.Sleep(time.Until(k.t0.Add(time.Duration(sc.windowMs) * time.Millisecond)))
	c.StopRunningScript()
	close(k.done)
	k.b.close()
	k.mu.Lock()
	defer k.mu.Unlock()
	t.Logf("%s: callbacks=%d starts=%v typed=%v", sc.name, cb.Load(), k.starts, k.typed)
	if int(cb.Load()) != sc.wantCallbacks {
		t.Errorf("%s: callbacks=%d, want %d", sc.name, cb.Load(), sc.wantCallbacks)
	}
	for _, s := range sc.scripts {
		if got, want := len(k.starts[s.ID]), sc.wantRuns[s.ID]; got != want {
			t.Errorf("%s: runs of %s = %d, want %d", sc.name, s.ID, got, want)
		}
	}
	return k
}

func one(id, trig string, typed ...string) model.Script { return typer(id, trig, "ctrl", typed...) }

func base(name string) scen {
	return scen{name: name, delayMs: 100, keyPressMs: 10, repeatMs: 500, windowMs: 1500}
}

// A held key fires once however long it is held, and a script typing the same key changes nothing.
func TestOneTrigger_HeldKeyFiresOnce(t *testing.T) {
	cases := []struct {
		name           string
		typed          []string
		holdMs         int
		pauseF, pauseT int
	}{
		{"3 s hold with repeats", []string{"a"}, 3000, 0, 0},
		{"repeats stop and resume after 2 s", []string{"a"}, 3200, 600, 2600},
		{"own key once", []string{"r"}, 1200, 0, 0},
		{"own key five times over 500 ms", []string{"r", "wait100", "r", "wait100", "r", "wait100", "r", "wait100", "r"}, 1200, 0, 0},
		{"Shift+r", []string{"shift+r"}, 1200, 0, 0},
		{"upper-case R", []string{"R"}, 1200, 0, 0},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sc := base(tc.name)
			sc.windowMs, sc.pauseFrom, sc.pauseTo = tc.holdMs+1200, tc.pauseF, tc.pauseT
			sc.scripts = []model.Script{one("R", "r", tc.typed...)}
			sc.steps = steps(hold(0, tc.holdMs+200), tap(50, tc.holdMs, "r"))
			sc.wantCallbacks, sc.wantRuns = 1, map[string]int{"R": 1}
			run(t, sc)
		})
	}
}

// Another key pressed meanwhile (typematic moves to it and stops repeating R): still one trigger.
func TestOneTrigger_AnotherKeyPressedMeanwhile(t *testing.T) {
	sc := base("another key meanwhile")
	sc.windowMs = 2500
	sc.scripts = []model.Script{one("R", "r", "a")}
	sc.steps = steps(hold(0, 2000), tap(50, 1500, "r"), tap(300, 100, "k"), tap(900, 100, "k"))
	sc.wantCallbacks, sc.wantRuns = 1, map[string]int{"R": 1}
	run(t, sc)
}

func TestOneTrigger_RetapGivesOneTriggerEach(t *testing.T) {
	sc := base("re-tap and fast taps")
	sc.windowMs = 2500
	sc.scripts = []model.Script{one("R", "r", "r")}
	sc.steps = steps(hold(0, 1800), tap(50, 80, "r"), tap(500, 20, "r"), tap(540, 20, "r"))
	sc.wantCallbacks, sc.wantRuns = 3, map[string]int{"R": 3}
	run(t, sc)
}

// Ctrl+R and Ctrl+Shift+R both bound: one press fires exactly one of them; Ctrl after the key fires nothing.
func TestOneTrigger_CtrlRAndCtrlShiftR(t *testing.T) {
	sc := base("Ctrl+R and Ctrl+Shift+R")
	sc.windowMs = 2500
	sc.scripts = []model.Script{one("A", "r", "a"), typer("B", "r", "ctrl,shift", "b")}
	sc.steps = steps(hold(0, 1800), tap(50, 40, "r"), []ustep{{300, "shift+down"}}, tap(350, 40, "r"), []ustep{{600, "shift+up"}}, tap(650, 40, "r"))
	sc.wantCallbacks, sc.wantRuns = 3, map[string]int{"A": 2, "B": 1}
	run(t, sc)
	sc = base("Ctrl pressed after the key")
	sc.scripts = []model.Script{one("A", "r", "a")}
	sc.steps = steps(tap(50, 400, "r"), hold(200, 1000), tap(600, 60, "r"))
	sc.wantCallbacks, sc.wantRuns = 1, map[string]int{"A": 1} // R held first, Ctrl added later: no fire; the later press fires
	run(t, sc)
}

// A combo run typing another bound combo's key: Ctrl is lifted, so Ctrl+T does not fire. A script
// that sends Ctrl+T, or an empty-mask script typing t under the user's Ctrl, starts Ctrl+T once, as
// in v1.19.1. With the user holding T (already triggered) the script's t or Ctrl+T adds no trigger.
func TestOneTrigger_ScriptTypesAnotherBoundKey(t *testing.T) {
	two := func(typed ...string) []model.Script {
		return []model.Script{one("R", "r", typed...), one("T", "t", "a")}
	}
	cases := []struct {
		name       string
		scripts    []model.Script
		st         []ustep
		cbs        int
		runs       map[string]int
		keyPressMs int
	}{
		{"t x3 under held Ctrl", two("t", "wait50", "t", "wait50", "t"), steps(hold(0, 600), tap(50, 100, "r")), 1, map[string]int{"R": 1, "T": 0}, 10},
		{"t held 600 ms per key", two("t", "t"), steps(hold(0, 600), tap(50, 100, "r")), 1, map[string]int{"R": 1, "T": 0}, 600},
		{"script sends Ctrl+T (v1.19.1: R once, T once)", two("ctrl+t"), steps(hold(0, 300), tap(50, 60, "r")), 2, map[string]int{"R": 1, "T": 1}, 10},
		{"empty-mask F9 script types t under Ctrl (v1.19.1: F once, T once)", []model.Script{typer("F", "f9", "", "wait250", "t"), one("T", "t", "a")},
			steps(tap(0, 60, "f9"), hold(150, 700)), 2, map[string]int{"F": 1, "T": 1}, 10},
		{"user holds T, script types t", two("wait100", "t", "wait100", "t", "wait100", "t"), steps(hold(0, 1600), tap(20, 1200, "t"), tap(60, 80, "r")), 2, map[string]int{"R": 1, "T": 1}, 10},
		{"user holds T, script sends Ctrl+T", two("wait100", "ctrl+t", "wait100", "ctrl+t"), steps(hold(0, 1600), tap(20, 1200, "t"), tap(60, 80, "r")), 2, map[string]int{"R": 1, "T": 1}, 10},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sc := base(tc.name)
			sc.keyPressMs, sc.windowMs = tc.keyPressMs, 2600
			sc.scripts, sc.steps, sc.wantCallbacks, sc.wantRuns = tc.scripts, tc.st, tc.cbs, tc.runs
			run(t, sc)
		})
	}
}

// A script's Ctrl+T and the user's Ctrl+T close together, in both orders: both fire (3 callbacks).
// "user first": the second T trigger meets the still-queued first one, which the duplicate rule collapses.
func TestOneTrigger_ScriptAndUserPressCloseTogether(t *testing.T) {
	mk := func(wait string) []model.Script {
		return []model.Script{one("R", "r", wait, "ctrl+t"), one("T", "t", "a")}
	}
	t.Run("script first", func(t *testing.T) {
		t.Parallel()
		sc := base("script first")
		sc.scripts = mk("wait0")
		sc.steps = steps(hold(0, 900), tap(20, 40, "r"), tap(400, 60, "t"))
		sc.wantCallbacks, sc.wantRuns = 3, map[string]int{"R": 1, "T": 2}
		run(t, sc)
	})
	t.Run("user first", func(t *testing.T) {
		t.Parallel()
		sc := base("user first")
		sc.scripts = mk("wait300")
		sc.steps = steps(hold(0, 900), tap(20, 40, "r"), tap(100, 60, "t"))
		sc.wantCallbacks, sc.wantRuns = 3, map[string]int{"R": 1, "T": 1}
		run(t, sc)
	})
}

// R, T, Y in one Ctrl hold: one run each, in press order, at least the configured delay apart.
func TestOneTrigger_SeveralCombosInOneCtrlHold(t *testing.T) {
	const delay = 120
	sc := base("R,T,Y in one Ctrl hold")
	sc.delayMs, sc.windowMs = delay, 2500
	sc.scripts = []model.Script{one("R", "r", "a", "wait40"), one("T", "t", "b", "wait40"), one("Y", "y", "c", "wait40")}
	sc.steps = steps(hold(0, 1000), tap(50, 40, "r"), tap(200, 40, "t"), tap(350, 40, "y"))
	sc.wantCallbacks, sc.wantRuns = 3, map[string]int{"R": 1, "T": 1, "Y": 1}
	k := run(t, sc)
	k.mu.Lock()
	defer k.mu.Unlock()
	ids := []string{"R", "T", "Y"}
	for i := 1; i < len(ids); i++ {
		prev, next := k.ends[ids[i-1]], k.starts[ids[i]]
		if len(prev) == 1 && len(next) == 1 && next[0]-prev[0] < delay-15 {
			t.Errorf("%s started %d ms after %s ended, configured delay %d ms", ids[i], next[0]-prev[0], ids[i-1], delay)
		}
		if len(prev) == 1 && len(next) == 1 && next[0] < prev[0] {
			t.Errorf("order broken: %s before %s", ids[i], ids[i-1])
		}
	}
}

// Lock: a release during the lock is observed, so the next press fires once; a key still held
// through the lock does not re-fire when its repeats resume.
func TestOneTrigger_LockKeepsKeyState(t *testing.T) {
	sc := base("release during the lock")
	sc.windowMs = 3000
	sc.scripts = []model.Script{one("R", "r", "a")}
	sc.steps = steps(hold(0, 2500), []ustep{{50, "down:r"}, {300, "lock:on"}, {400, "up:r"}, {600, "lock:off"}}, tap(900, 60, "r"))
	sc.wantCallbacks, sc.wantRuns = 2, map[string]int{"R": 2}
	run(t, sc)
	sc = base("held through the lock")
	sc.windowMs = 3500
	sc.scripts = []model.Script{one("R", "r", "a")}
	sc.steps = steps(hold(0, 3000), []ustep{{50, "down:r"}, {200, "lock:on"}, {1500, "lock:off"}, {2200, "up:r"}})
	sc.wantCallbacks, sc.wantRuns = 1, map[string]int{"R": 1}
	run(t, sc)
}
