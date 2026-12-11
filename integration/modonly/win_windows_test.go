//go:build windows && supcua_integration

package modonly

import (
	"strings"
	"testing"
	"time"
)

// TestModOnlyWinExperiment is an experiment, not a gate: it never fails on its outcome. It injects
// chords containing Win with the chord hook live and detects whether the Windows shell took the
// foreground (Start menu, search, ...). A positive control (a bare Win tap) shows whether the
// detection can see the Start menu on this runner. Read the WINEXP lines in the log.
func TestModOnlyWinExperiment(t *testing.T) {
	g := newRig(t)
	g.chord("lwin+lshift", "lwin", "lshift")
	g.chord("lctrl+lwin", "lctrl", "lwin")

	recover := func() {
		sendKeys(dn(vkEsc), up(vkEsc))
		time.Sleep(300 * time.Millisecond)
		if !g.rcv.tryForeground() {
			t.Log("WINEXP note: receiver could not regain foreground")
		}
	}
	probe := func(seq ...keyEv) (opened bool, class, exe string) {
		_, c0, e0 := foregroundInfo()
		sendKeys(seq...)
		time.Sleep(900 * time.Millisecond)
		hwnd, c1, e1 := foregroundInfo()
		opened = hwnd != g.rcv.hwnd || c1 != c0 || e1 != e0
		return opened, c1, e1
	}

	controlOpened, cc, ce := probe(dn(vkLWin), up(vkLWin))
	t.Logf("WINEXP control=bare-LWin-tap shellUI=%s fg=%s/%s", yn(controlOpened), cc, ce)
	recover()

	type run struct {
		name       string
		pressWin   string
		releaseWin string
		seq        []keyEv
	}
	var runs []run
	for _, c := range []struct {
		name string
		a, b uint16
		winA bool
	}{
		{"LWin+LShift", vkLWin, vkLShift, true},
		{"LCtrl+LWin", vkLCtrl, vkLWin, false},
	} {
		for _, pressWinFirst := range []bool{true, false} {
			for _, releaseWinFirst := range []bool{true, false} {
				win, other := c.b, c.a
				if c.winA {
					win, other = c.a, c.b
				}
				first, second := other, win
				if pressWinFirst {
					first, second = win, other
				}
				rel1, rel2 := other, win
				if releaseWinFirst {
					rel1, rel2 = win, other
				}
				r := run{name: c.name, pressWin: map[bool]string{true: "win-first", false: "win-last"}[pressWinFirst],
					releaseWin: map[bool]string{true: "win-first", false: "win-last"}[releaseWinFirst]}
				r.seq = []keyEv{dn(first), dn(second), up(rel1), up(rel2)}
				runs = append(runs, r)
			}
		}
	}
	anyOpened := false
	for _, r := range runs {
		opened, c, e := probe(r.seq...)
		anyOpened = anyOpened || opened
		t.Logf("WINEXP combo=%s press=%s release=%s shellUI=%s fg=%s/%s chordFired=%d",
			r.name, r.pressWin, r.releaseWin, yn(opened), c, e, g.count(strings.ToLower(r.name)))
		recover()
	}
	t.Logf("WINEXP VERDICT control=%s anyComboOpenedShellUI=%s safe_to_enable_win_chords=%s",
		yn(controlOpened), yn(anyOpened), yn(controlOpened && !anyOpened))
}

func yn(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
