//go:build windows && supcua_integration

package modonly

import (
	"strings"
	"testing"
	"time"
)

// TestModOnlyWinExperiment is an experiment, not a gate: it never fails on its outcome (only on a
// broken harness: SendInput refused, receiver without focus). It injects chords containing Win with
// the chord hook live (not swallowing) and watches whether the Windows shell takes the foreground
// (Start menu, search, ...), sampling the foreground window repeatedly over each probe. A positive
// control, a bare LWin tap, shows whether this runner can see the Start menu at all. Read the WINEXP
// lines; the final one is safe, unsafe or inconclusive:
//
//	safe          the control was detected AND every probe delivered its chord AND no shell UI was seen
//	unsafe        shell UI was seen in at least one probe
//	inconclusive  anything else (control not detected, a probe did not deliver, or focus was lost)
func TestModOnlyWinExperiment(t *testing.T) {
	g := newRig(t)
	g.registerControl()
	g.chord("lwin+lshift", "lwin", "lshift")
	g.chord("lctrl+lwin", "lctrl", "lwin")

	recover := func() bool {
		sendKeys(nil, dn(vkEsc), up(vkEsc))
		time.Sleep(300 * time.Millisecond)
		return g.rcv.tryForeground()
	}
	// probe injects seq and samples the foreground every 50 ms for 1 s.
	probe := func(seq ...keyEv) (opened bool, seen string) {
		if !g.rcv.tryForeground() {
			t.Fatal("receiver could not take the foreground before a probe")
		}
		sendKeys(t, seq...)
		seenSet := map[string]bool{}
		for i := 0; i < 20; i++ {
			hwnd, c, e := foregroundInfo()
			if hwnd != g.rcv.hwnd {
				opened = true
				seenSet[c+"/"+e] = true
			}
			time.Sleep(50 * time.Millisecond)
		}
		var list []string
		for k := range seenSet {
			list = append(list, k)
		}
		return opened, strings.Join(list, ",")
	}

	controlOpened, cseen := probe(dn(vkLWin), up(vkLWin))
	t.Logf("WINEXP control=bare-LWin-tap shellUI=%s fg=%q", yn(controlOpened), cseen)
	regained := recover()

	anyOpened, allDelivered := false, true
	for _, c := range []struct {
		name string
		win  uint16
		oth  uint16
	}{{"lwin+lshift", vkLWin, vkLShift}, {"lctrl+lwin", vkLWin, vkLCtrl}} {
		for _, pressWinFirst := range []bool{true, false} {
			for _, releaseWinFirst := range []bool{true, false} {
				first, second := c.oth, c.win
				if pressWinFirst {
					first, second = c.win, c.oth
				}
				rel1, rel2 := c.oth, c.win
				if releaseWinFirst {
					rel1, rel2 = c.win, c.oth
				}
				before := g.count(c.name)
				opened, seen := probe(dn(first), dn(second), up(rel1), up(rel2))
				delivered := g.count(c.name) - before
				anyOpened = anyOpened || opened
				allDelivered = allDelivered && delivered == 1
				t.Logf("WINEXP combo=%s press=%s release=%s delivered=%d shellUI=%s fg=%q",
					c.name, order(pressWinFirst), order(releaseWinFirst), delivered, yn(opened), seen)
				regained = recover() && regained
			}
		}
	}
	verdict := "inconclusive"
	switch {
	case anyOpened:
		verdict = "unsafe"
	case controlOpened && allDelivered && regained:
		verdict = "safe"
	}
	t.Logf("WINEXP VERDICT %s (control=%s allProbesDelivered=%s anyShellUI=%s focusAlwaysRegained=%s)",
		verdict, yn(controlOpened), yn(allDelivered), yn(anyOpened), yn(regained))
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
