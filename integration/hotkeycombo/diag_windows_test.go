//go:build windows && ctrldiag

package hotkeycombo

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/yanmad27/supcua-v2/diag"
	"github.com/yanmad27/supcua-v2/executor"
	"github.com/yanmad27/supcua-v2/model"
)

// These run the diagnostic build's log against real hooks and real SendInput. The diagnostic exe uses no
// Raw Input; one test registers for it, test-side only, to compare the combo hook with and without it.

func diagStart(t *testing.T) (read func() string, stop func()) {
	t.Helper()
	dir := t.TempDir()
	path, err := diag.Start(diag.Config{Version: "test-diag", Dirs: []string{dir}, Marker: executor.InjectMarker})
	if err != nil {
		t.Fatal(err)
	}
	var stopped bool
	stop = func() {
		if !stopped {
			stopped = true
			diag.Stop()
		}
	}
	t.Cleanup(stop)
	return func() string { b, _ := os.ReadFile(path); return string(b) }, stop
}

// diagRig is newRig wired as main.go wires it: the hook's memory answers Physical for the neutraliser.
func diagRig(t *testing.T, rcv *receiver, scripts ...model.Script) *rig {
	t.Helper()
	g := newRig(t, rcv, scripts...)
	executor.SetPhysicalModifiers(g.m.ModifierHeldByUser)
	t.Cleanup(func() { executor.SetPhysicalModifiers(nil) })
	return g
}

func TestDiagNormalComboRunWritesTheExpectedSequence(t *testing.T) {
	requireIntegration(t)
	read, stop := diagStart(t)
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	g := diagRig(t, rcv, typeA("diag", ctrlShiftF9, nil))
	sendKeys(dn(vkLCtrl), dn(vkLShift), dn(vkF9), up(vkF9))
	eventually(t, "combo hotkey callback", 3*time.Second, func() bool { return g.fired.Load() == 1 })
	eventually(t, "idle", 3*time.Second, func() bool { return idle(g) })
	sendKeys(up(vkLShift), up(vkLCtrl))
	assertNoModifierStuck(t)
	eventually(t, "the second run-end snapshot", 3*time.Second, func() bool { return strings.Contains(read(), "SNAPSHOT at=run-end+500ms") })
	stop()
	out := read()
	t.Logf("log:\n%s", out)
	requireOrdered(t, out,
		`HOOK src=combo key=LCtrl down .*marker=none`,
		`MEM reason=hook-user-event`,
		`HOOK src=combo key=LShift down`,
		`KEY src=combo other-key down`,
		`COMBO bound-hotkey-key fired-by-(?:hook|undecided-path) user-held=ctrl\+shift`,
		`RUN-START mode=once trigger-mods=ctrl\+shift`,
		`INJECT-BEFORE path=batch-lift key=LCtrl up`,
		`INJECT-BEFORE path=batch-restore key=LCtrl down`,
		`INJECT-AFTER path=batch accepted=\d+ of=\d+ err=0`,
		`HOOK src=combo key=LCtrl up .*marker=ours`,
		`MEM reason=hook-our-event`,
		`HOOK src=combo key=LCtrl down .*marker=ours`,
		`DECISION settle key=LCtrl physical-held=true known=true`,
		`RUN-END reason=done`,
		`HOOK src=combo key=LShift up .*marker=none`,
		`SNAPSHOT at=run-end\+500ms`,
	)
	if !strings.Contains(out, "SNAPSHOT at=run-end windows=") {
		t.Error("no snapshot at run end")
	}
	for _, bad := range []string{"LONG-DOWN", "DROPPED", "SLOW-HOOK"} {
		if strings.Contains(out, bad) {
			t.Errorf("unexpected %s in a normal run", bad)
		}
	}
}

func TestDiagCtrlHeldOnlyByInjectionGivesOneLongDownLine(t *testing.T) {
	requireIntegration(t)
	read, _ := diagStart(t)
	releaseModifiersOnExit(t)
	sendKeys(dn(vkLCtrl))
	const long = "LONG-DOWN key=LCtrl windows=down"
	eventually(t, "the LONG-DOWN line", 6*time.Second, func() bool { return strings.Contains(read(), long) })
	always(t, "a single LONG-DOWN line while it stays down", 800*time.Millisecond, func() bool { return strings.Count(read(), long) == 1 })
	line := ""
	for _, l := range strings.Split(read(), "\n") {
		if strings.Contains(l, long) {
			line = l
		}
	}
	for _, want := range []string{"hook-seen=", "hook-user-held=", "hook-logical=", "last-hook-event=", "last-injection=", "foreground="} {
		if !strings.Contains(line, want) {
			t.Errorf("LONG-DOWN line lacks %q: %s", want, line)
		}
	}
	sendKeys(up(vkLCtrl))
	eventually(t, "LONG-DOWN-ENDED", 3*time.Second, func() bool { return strings.Contains(read(), "LONG-DOWN-ENDED key=LCtrl") })
	t.Logf("log:\n%s", read())
}

func TestDiagStartStopStartWritesEachSession(t *testing.T) {
	requireIntegration(t)
	for round := 1; round <= 3; round++ {
		read, stop := diagStart(t)
		eventually(t, "the session start line", 2*time.Second, func() bool { return strings.Contains(read(), "SESSION-START") })
		stop()
	}
}

// The combo hook is counted with and without this process registered for Raw Input. Only a hook that sees
// nothing WITHOUT Raw Input fails the test; the other number is reported, not asserted.
func TestDiagHookCallbacksWithAndWithoutRawInput(t *testing.T) {
	requireIntegration(t)
	callbacks := regexp.MustCompile(`(?m)^seq=\d+ t=\d+us (?:HOOK|KEY) src=combo`)
	run := func(t *testing.T, withRaw bool) int {
		read, stop := diagStart(t)
		if withRaw {
			stopRaw := startRawInputForTest(t)
			defer stopRaw()
		}
		rcv := newReceiver(t)
		releaseModifiersOnExit(t)
		g := diagRig(t, rcv, typeA("cmp", ctrlShiftF9, nil))
		sendKeys(dn(vkLCtrl), dn(vkLShift), dn(vkF9), up(vkF9))
		eventually(t, "combo hotkey callback", 3*time.Second, func() bool { return g.fired.Load() == 1 })
		eventually(t, "idle", 3*time.Second, func() bool { return idle(g) })
		sendKeys(up(vkLShift), up(vkLCtrl))
		assertNoModifierStuck(t)
		eventually(t, "the second run-end snapshot", 3*time.Second, func() bool { return strings.Contains(read(), "SNAPSHOT at=run-end+500ms") })
		stop()
		return len(callbacks.FindAllString(read(), -1))
	}
	var without, with int
	t.Run("without-raw-input", func(t *testing.T) {
		without = run(t, false)
		if without == 0 {
			t.Fatal("the combo hook delivered no callback at all WITHOUT Raw Input: the hook of this build is blind on this machine")
		}
	})
	t.Run("with-raw-input", func(t *testing.T) { with = run(t, true) })
	t.Logf("HOOKCOUNT without-raw-input=%d with-raw-input=%d", without, with)
}

func requireOrdered(t *testing.T, out string, pats ...string) {
	t.Helper()
	pos := 0
	for _, p := range pats {
		loc := regexp.MustCompile(p).FindStringIndex(out[pos:])
		if loc == nil {
			t.Fatalf("missing (or out of order) %q after offset %d; log:\n%s", p, pos, out)
		}
		pos += loc[1]
	}
}
