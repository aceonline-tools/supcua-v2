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

// These run the diagnostic build's log against real hooks, real SendInput and the real Raw Input window.
// The test's own "user" keys are injected too, so the Raw Input view of them reads "no-device": that is the
// property the STUCK detector relies on, and it is checked first. If Windows reports injected input as a
// hardware device the tests fail on purpose: the detector would then be blind to a Ctrl held by injection.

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

func requireRawNoDevice(t *testing.T, read func() string, key string) {
	t.Helper()
	t.Helper()
	eventually(t, "a RAW line for the injected "+key+" (none means WM_INPUT never arrives)", 3*time.Second, func() bool { return strings.Contains(read(), "RAW key="+key+" down") })
	for _, l := range strings.Split(read(), "\n") {
		if strings.Contains(l, "RAW key="+key+" down") && strings.Contains(l, "source=hardware") {
			t.Fatalf("Raw Input reports SendInput as a hardware device (%s): the STUCK detector cannot tell injection from a real key", l)
		}
	}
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
	requireOrdered(t, out,
		`HOOK src=combo key=LCtrl down`,
		`HOOK src=combo key=LShift down`,
		`KEY src=combo other-key down`,
		`COMBO bound-hotkey-key fired-by-(?:hook|undecided-path) user-held=ctrl\+shift`,
		`RUN-START mode=once trigger-mods=ctrl\+shift`,
		`INJECT-BEFORE path=batch-lift key=LCtrl up`,
		`INJECT-BEFORE path=batch-restore key=LCtrl down`,
		`INJECT-AFTER path=batch accepted=\d+ of=\d+ err=0`,
		`HOOK src=combo key=LCtrl up .*marker=ours`,
		`RUN-END reason=done`,
		`HOOK src=combo key=LShift up .*marker=none`,
		`SNAPSHOT at=run-end\+500ms`,
	)
	for _, bad := range []string{"STUCK", "DROPPED", "SLOW-HOOK"} {
		if strings.Contains(out, bad) {
			t.Errorf("unexpected %s in a normal run", bad)
		}
	}
	if !regexp.MustCompile(`RAW key=LCtrl down`).MatchString(out) || !regexp.MustCompile(`RAW key=LShift up`).MatchString(out) {
		t.Fatal("no RAW lines arrived: the Raw Input window gets no WM_INPUT, so the hardware view is empty")
	}
	if !strings.Contains(out, "SNAPSHOT at=run-end windows=") {
		t.Error("no snapshot at run end")
	}
	if !strings.Contains(out, "MEM reason=hook-user-event") {
		t.Error("no memory change logged")
	}
	t.Logf("log:\n%s", out)
}

func TestDiagCtrlHeldOnlyByInjectionGivesOneStuckLine(t *testing.T) {
	requireIntegration(t)
	read, _ := diagStart(t)
	releaseModifiersOnExit(t)
	sendKeys(dn(vkLCtrl))
	requireRawNoDevice(t, read, "LCtrl")
	// Only injection holds Ctrl: Raw Input sees no real device for it, so the hardware reading is unknown and
	// the line must say so (a proven STUCK needs a real-device event, which a test cannot produce).
	const stuck = "STUCK-UNPROVEN key=LCtrl windows=down hardware=unknown"
	eventually(t, "the STUCK line", 5*time.Second, func() bool { return strings.Contains(read(), stuck) })
	always(t, "a single STUCK line while it stays down", 800*time.Millisecond, func() bool { return strings.Count(read(), stuck) == 1 })
	line := ""
	for _, l := range strings.Split(read(), "\n") {
		if strings.Contains(l, stuck) {
			line = l
		}
	}
	for _, want := range []string{"hook-seen=down", "hook-user-held=", "hook-logical=down", "last-injection=", "last-hook-event=", "last-raw-event=", "run=false", "foreground=", "raw-input-last-event="} {
		if !strings.Contains(line, want) {
			t.Errorf("STUCK line lacks %q: %s", want, line)
		}
	}
	sendKeys(up(vkLCtrl))
	eventually(t, "STUCK-CLEARED", 3*time.Second, func() bool { return strings.Contains(read(), "STUCK-CLEARED key=LCtrl") })
	t.Logf("log:\n%s", read())
}

func TestDiagStartStopStartKeepsRawInputWorking(t *testing.T) {
	requireIntegration(t)
	releaseModifiersOnExit(t)
	for round := 1; round <= 3; round++ {
		read, stop := diagStart(t)
		sendKeys(dn(vkLCtrl))
		requireRawNoDevice(t, read, "LCtrl")
		sendKeys(up(vkLCtrl))
		eventually(t, "the release as a RAW line", 3*time.Second, func() bool { return strings.Contains(read(), "RAW key=LCtrl up") })
		stop()
		if strings.Contains(read(), "rawinput-failed") {
			t.Fatalf("round %d: Raw Input failed to start again:\n%s", round, read())
		}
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
