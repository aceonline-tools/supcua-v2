//go:build windows && supcua_integration

package modonly

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// fgSampler samples the foreground window every 20 ms from the moment it is started until stop() is
// called, so a transient shell window during injection is seen, not only one that outlives it.
type fgSampler struct {
	quit chan struct{}
	done chan struct{}
	mu   sync.Mutex
	seen map[string]*fgSeen
	once sync.Once
}

type fgSeen struct {
	n     int
	first time.Duration
}

func startFGSampler(t *testing.T, rcv uintptr) *fgSampler {
	s := &fgSampler{quit: make(chan struct{}), done: make(chan struct{}), seen: map[string]*fgSeen{}}
	t0 := time.Now()
	sample := func() {
		hwnd, c, e := foregroundInfo()
		if hwnd == rcv {
			return
		}
		k := fmt.Sprintf("%s/%s(hwnd=%#x)", c, e, hwnd)
		s.mu.Lock()
		if s.seen[k] == nil {
			s.seen[k] = &fgSeen{first: time.Since(t0)}
		}
		s.seen[k].n++
		s.mu.Unlock()
	}
	sample()
	t.Cleanup(func() { s.stop() })
	go func() {
		defer close(s.done)
		for {
			select {
			case <-s.quit:
				return
			case <-time.After(20 * time.Millisecond):
				sample()
			}
		}
	}()
	return s
}

// stop ends sampling (idempotent; also registered as a cleanup so a t.Fatalf mid-probe cannot leak the goroutine) and reports whether the foreground ever left the receiver, plus a description of
// each distinct foreground window seen (class/exe, first sample offset from injection start, count).
func (s *fgSampler) stop() (changed bool, desc string) {
	s.once.Do(func() { close(s.quit) })
	<-s.done
	s.mu.Lock()
	defer s.mu.Unlock()
	var list []string
	for k, v := range s.seen {
		list = append(list, fmt.Sprintf("%s@+%dms×%d", k, v.first.Milliseconds(), v.n))
	}
	sort.Strings(list)
	return len(list) > 0, strings.Join(list, ",")
}

// winChord is a probed chord: the Win key plus the other modifiers, in a fixed relative order.
type winChord struct {
	name   string
	mods   []string
	win    uint16
	others []uint16
}

// seq builds the key events: the Win key pressed first or last, released first or last.
func (c winChord) seq(pressWinFirst, releaseWinFirst bool) []keyEv {
	press := append([]uint16{}, c.others...)
	if pressWinFirst {
		press = append([]uint16{c.win}, press...)
	} else {
		press = append(press, c.win)
	}
	rel := append([]uint16{}, c.others...)
	if releaseWinFirst {
		rel = append([]uint16{c.win}, rel...)
	} else {
		rel = append(rel, c.win)
	}
	var evs []keyEv
	for _, vk := range press {
		evs = append(evs, dn(vk))
	}
	for _, vk := range rel {
		evs = append(evs, up(vk))
	}
	return evs
}

// TestModOnlyWinExperiment is an experiment, not a gate: it never fails on its outcome (only on a
// broken harness: SendInput refused, receiver without focus, or a modifier left down at the end). It
// injects chords containing Win with the chord hook live (not swallowing) and watches whether the
// Windows shell takes the foreground (Start menu, search, ...). The foreground sampler runs
// concurrently from before the first injected event until 800 ms after the last. The probe set:
// LWin and RWin, each with LShift, LCtrl and LAlt (6 two-modifier chords), plus lctrl+lshift+lwin,
// each in all 4 press/release orders (Win first/last x Win released first/last): 28 probes, about
// 40 s. A positive control, a bare LWin tap, shows whether this runner can see the Start menu at all.
// Read the WINEXP lines; the final one is safe, unsafe or inconclusive:
//
//	safe          the control was detected AND every probe delivered its chord AND no shell UI was seen
//	              on any probe AND no modifier was left down after any probe
//	unsafe        shell UI was seen, or a modifier was left down, in at least one probe
//	inconclusive  anything else (control not detected, a probe did not deliver, or focus was lost)
//
// shellUI and fgChanged are the same signal: the foreground was, at any sample, not the receiver.
func TestModOnlyWinExperiment(t *testing.T) {
	g := newRig(t)
	g.registerControl()
	chords := []winChord{
		{"lwin+lshift", []string{"lwin", "lshift"}, vkLWin, []uint16{vkLShift}},
		{"lwin+lctrl", []string{"lwin", "lctrl"}, vkLWin, []uint16{vkLCtrl}},
		{"lwin+lalt", []string{"lwin", "lalt"}, vkLWin, []uint16{vkLAlt}},
		{"rwin+lshift", []string{"rwin", "lshift"}, vkRWin, []uint16{vkLShift}},
		{"rwin+lctrl", []string{"rwin", "lctrl"}, vkRWin, []uint16{vkLCtrl}},
		{"rwin+lalt", []string{"rwin", "lalt"}, vkRWin, []uint16{vkLAlt}},
		{"lctrl+lshift+lwin", []string{"lctrl", "lshift", "lwin"}, vkLWin, []uint16{vkLCtrl, vkLShift}},
	}
	for _, c := range chords {
		g.chord(c.name, c.mods...)
	}

	recover := func() bool {
		sendKeys(nil, dn(vkEsc), up(vkEsc))
		time.Sleep(300 * time.Millisecond)
		return g.rcv.tryForeground()
	}
	// probe starts the sampler before the first event, injects seq, keeps sampling for 800 ms after
	// the last event, and checks the modifier state before any recovery step touches it.
	probe := func(seq ...keyEv) (changed bool, seen string, stuck []uint16) {
		if !g.rcv.tryForeground() {
			t.Fatal("receiver could not take the foreground before a probe")
		}
		s := startFGSampler(t, g.rcv.hwnd)
		sendKeys(t, seq...)
		time.Sleep(800 * time.Millisecond)
		changed, seen = s.stop()
		return changed, seen, modsDown()
	}

	anyOpened, allDelivered, anyStuck := false, true, false
	stuckStr := func(v []uint16) string {
		if len(v) == 0 {
			return "none"
		}
		return fmt.Sprintf("%#x", v)
	}

	controlOpened, cseen, cstuck := probe(dn(vkLWin), up(vkLWin))
	anyStuck = anyStuck || len(cstuck) != 0
	t.Logf("WINEXP control=bare-LWin-tap shellUI=%s fgChanged=%s fg=%q modsDown=%s", yn(controlOpened), yn(controlOpened), cseen, stuckStr(cstuck))
	regained := recover()

	for _, c := range chords {
		for _, pressWinFirst := range []bool{true, false} {
			for _, releaseWinFirst := range []bool{true, false} {
				before := g.count(c.name)
				opened, seen, stuck := probe(c.seq(pressWinFirst, releaseWinFirst)...)
				delivered := g.count(c.name) - before
				anyOpened = anyOpened || opened
				anyStuck = anyStuck || len(stuck) != 0
				allDelivered = allDelivered && delivered == 1
				t.Logf("WINEXP combo=%s press=%s release=%s delivered=%d shellUI=%s fgChanged=%s fg=%q modsDown=%s",
					c.name, order(pressWinFirst), order(releaseWinFirst), delivered, yn(opened), yn(opened), seen, stuckStr(stuck))
				regained = recover() && regained
			}
		}
	}
	verdict := "inconclusive"
	switch {
	case anyOpened || anyStuck:
		verdict = "unsafe"
	case controlOpened && allDelivered && regained:
		verdict = "safe"
	}
	t.Logf("WINEXP VERDICT %s (control=%s allProbesDelivered=%s anyShellUI=%s anyStuckModifier=%s focusAlwaysRegained=%s)",
		verdict, yn(controlOpened), yn(allDelivered), yn(anyOpened), yn(anyStuck), yn(regained))
}

func order(winFirst bool) string {
	if winFirst {
		return "win-first"
	}
	return "win-last"
}

func yn(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
