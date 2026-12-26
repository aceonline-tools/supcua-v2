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
)

// These run the diagnostic build's log against real hooks and real SendInput.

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

func TestDiagNormalComboRunWritesTheExpectedSequence(t *testing.T) {
	requireIntegration(t)
	read, stop := diagStart(t)
	rcv := newReceiver(t)
	releaseModifiersOnExit(t)
	g := newRig(t, rcv, typeA("diag", ctrlShiftF9, nil))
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
		`LIVENESS hook=alive`,
		`DECISION settle key=LCtrl physical-held=true known=true`,
		`RUN-END reason=done`,
		`HOOK src=combo key=LShift up .*marker=none`,
		`SNAPSHOT at=run-end\+500ms`,
	)
	// the hook sees our own batch (marker=ours) while SendInput runs, so these come between the BEFORE lines and the settle
	requireOrdered(t, out,
		`INJECT-BEFORE path=batch-restore key=LCtrl down`,
		`HOOK src=combo key=LCtrl up .*marker=ours`,
		`MEM reason=hook-our-event`,
		`HOOK src=combo key=LCtrl down .*marker=ours`,
		`DECISION settle key=LCtrl`,
	)
	if !strings.Contains(out, "SNAPSHOT at=run-end windows=") {
		t.Error("no snapshot at run end")
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "#") {
			continue // the file header explains LONG-DOWN
		}
		for _, bad := range []string{"LONG-DOWN", "DROPPED", "SLOW-HOOK", "hook=BLIND"} {
			if strings.Contains(l, bad) {
				t.Errorf("unexpected %s in a normal run: %s", bad, l)
			}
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
