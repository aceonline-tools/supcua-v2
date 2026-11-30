package bridge

import (
	"errors"
	"testing"
	"time"
)

// UI.SetMainEnabled publishes the blur signal for every EnableMain operation.
// Prove the production controller reaches that operation on all teardown paths.
func TestMainBlurNativeSourceLifecycle(t *testing.T) {
	for _, path := range []string{"save", "discard", "close", "error-recovery", "session-closed", "shutdown", "watchdog"} {
		t.Run(path, func(t *testing.T) {
			e := newEdRig(t, edScript("a"))
			e.openAll(t, "a")
			if e.h.mainEnabled {
				t.Fatal("open must disable main / blur")
			}
			switch path {
			case "error-recovery":
				e.b.win.ProcessFailed(e.gen, 1)
			case "watchdog":
				e.b.win.CloseRequested(e.gen)
				e.clk.Advance(closeBase)
			case "save":
				e.b.win.CloseRequested(e.gen)
				e.mustCall(t, "editor.save", `{"sessionId":"`+e.sid+`","snapshotRev":1,"script":`+scriptJSON("a", "Saved")+`}`)
				e.mustCall(t, "editor.closeDecision", `{"sessionId":"`+e.sid+`","decision":"saved"}`)
			case "shutdown":
				e.b.BeginShutdown(time.Second, func() {})
				e.b.win.forceForShutdown()
			default:
				e.b.win.CloseRequested(e.gen)
				e.mustCall(t, "editor.closeDecision", `{"sessionId":"`+e.sid+`","decision":"discard"}`)
			}
			e.waitDone(t)
			if !e.h.mainEnabled {
				t.Fatal("close must enable main / clear blur")
			}
		})
	}
	t.Run("create failure", func(t *testing.T) {
		e := newEdRig(t, edScript("a"))
		e.h.createErr = errors.New("test")
		_, _ = e.call(t, "editor.openWindow", `{"id":"a"}`)
		if !e.h.mainEnabled {
			t.Fatal("create rollback must clear blur")
		}
	})
	t.Run("main renderer reset preserves live editor modality", func(t *testing.T) {
		e := newEdRig(t, edScript("a"))
		e.openAll(t, "a")
		e.b.ResetSession("processFailed")
		if e.h.mainEnabled {
			t.Fatal("reset of main must keep blur while separate editor remains open")
		}
		e.b.win.ProcessFailed(e.gen, 1)
		e.waitDone(t)
		if !e.h.mainEnabled {
			t.Fatal("subsequent editor recovery must clear blur")
		}
	})
}
