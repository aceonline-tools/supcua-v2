package bridge

import (
	"strings"
	"testing"
	"time"
)

func TestMainHideStateMachine(t *testing.T) {
	var m mainHide
	m.capture(true)
	if !m.hide() || m.hide() {
		t.Fatal("a visible main is hidden exactly once")
	}
	if !m.restore() || m.restore() {
		t.Fatal("a hidden main is restored exactly once")
	}
	for _, visible := range []bool{false} { // minimized (iconic) and tray-hidden both report not visible
		m.capture(visible)
		if m.hide() || m.restore() {
			t.Fatal("a minimized or tray-hidden main must never be hidden or revealed")
		}
	}
}

func logCount(e *edRig, s string) int {
	e.h.mu.Lock()
	defer e.h.mu.Unlock()
	n := 0
	for _, l := range e.h.log {
		if l == s {
			n++
		}
	}
	return n
}

func TestEditorHidesMainOnlyWhenVisibleAndRestoresAfterClose(t *testing.T) {
	for _, visible := range []bool{true, false} {
		e := newEdRig(t, edScript("a"))
		e.h.visible = visible
		e.openAll(t, "a")
		want := 0
		if visible {
			want = 1
		}
		if got := logCount(e, "hideMain"); got != want {
			t.Fatalf("visible=%v hideMain=%d want %d: %v", visible, got, want, e.h.log)
		}
		if visible && !e.h.order("show", "hideMain") {
			t.Fatalf("main must be hidden after the editor is shown: %v", e.h.log)
		}
		e.b.win.CloseRequested(e.gen)
		e.mustCall(t, "editor.closeDecision", `{"sessionId":"`+e.sid+`","decision":"discard"}`)
		if got := logCount(e, "revealMain"); got != want {
			t.Fatalf("visible=%v revealMain=%d want %d: %v", visible, got, want, e.h.log)
		}
		if visible && !e.h.order("hideMain", "revealMain") {
			t.Fatalf("restore after hide: %v", e.h.log)
		}
		e.waitDone(t)
	}
}

func TestEditorFocusedOpenDoesNotHideMainTwice(t *testing.T) {
	e := newEdRig(t, edScript("a"))
	e.openAll(t, "a")
	e.mustCall(t, "editor.openWindow", `{"id":"a"}`)
	if got := logCount(e, "hideMain"); got != 1 {
		t.Fatalf("hideMain=%d: %s", got, strings.Join(e.h.log, ","))
	}
}

func TestEditorShutdownDoesNotRevealMain(t *testing.T) {
	e := newEdRig(t, edScript("a"))
	e.openAll(t, "a")
	e.b.BeginShutdown(time.Second, func() {})
	e.b.win.forceForShutdown()
	e.waitDone(t)
	if logCount(e, "hideMain") != 1 || logCount(e, "revealMain") != 0 {
		t.Fatalf("shutdown must not flash main back: %v", e.h.log)
	}
}
