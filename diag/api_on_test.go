//go:build ctrldiag

package diag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStartRecordsThroughTheAPIWithoutOrdinaryKeys(t *testing.T) {
	dir := t.TempDir()
	path, err := Start(Config{Version: "1.2.3-diag", Dirs: []string{dir}, Marker: 0x53555043})
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, FileName) {
		t.Fatalf("path %s", path)
	}
	Hook(SrcCombo, 0xA2, 0x1D, 0, 0, false)
	Hook(SrcCombo, 0x57, 0x11, 0x00, 0x53555043, false) // an ordinary key: no code may survive
	Hook(SrcCombo, 0xA2, 0x1D, 0x10, 0x53555043, true)
	Decide(SrcLock, VSwallowed, 0x57, 0x11, 0, 0, false, false) // dropped entirely
	InjectBefore(PathPlain, 0x57, 0x11, 0, false, 0, 1)         // ordinary key: dropped
	InjectBefore(PathBatchLift, 0xA2, 0x1D, 2, true, 0, 3)
	InjectAfter(PathBatchLift, 3, 3, 0)
	RunBegin("once", FamCtrl)
	RunEnd(EndDone)
	Stop()
	b, _ := os.ReadFile(path)
	out := string(b)
	for _, want := range []string{"app=1.2.3-diag diag-build=yes", "HOOK src=combo key=LCtrl down", "marker=ours", "KEY src=combo other-key down marker=ours",
		"INJECT-BEFORE path=batch-lift key=LCtrl up", "INJECT-AFTER path=batch-lift accepted=3 of=3", "RUN-START mode=once trigger-mods=ctrl", "RUN-END reason=done", "SNAPSHOT at=run-end"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "0x57") || strings.Contains(out, "scan=11") || strings.Contains(out, "DECIDE") || strings.Contains(out, "path=plain") {
		t.Fatalf("an ordinary key leaked:\n%s", out)
	}
	if TakePath() != PathUnknown {
		t.Fatal("pending path not empty")
	}
	SetPath(PathSettle)
	if TakePath() != PathSettle || TakePath() != PathUnknown {
		t.Fatal("TakePath must read and clear")
	}
}
