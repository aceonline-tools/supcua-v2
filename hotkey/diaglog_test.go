//go:build ctrldiag

package hotkey

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yanmad27/supcua-v2/diag"
)

// Every change of the modifier memory is logged with its reason, and only when a bit changes.
func TestModTrackLogsEachChangeWithItsReason(t *testing.T) {
	dir := t.TempDir()
	path, err := diag.Start(diag.Config{Dirs: []string{dir}})
	if err != nil {
		t.Fatal(err)
	}
	var m modTrack
	m.stamp(&ComboEvent{VK: 0xA2, Down: true})                              // the user presses LCtrl
	m.stamp(&ComboEvent{VK: 0xA2, Down: true})                              // again: no bit changes, nothing logged
	m.stamp(&ComboEvent{VK: 0xA2, Down: false, Held: heldSelf, Ours: true}) // our lift: logical only
	m.stamp(&ComboEvent{VK: 0xA2, Down: true, Ours: true})                  // our restore
	m.learn(comboMaskBit(0xA0))                                             // an unseen LShift
	m.reset(0)
	m.reset(0) // no change
	m.stamp(&ComboEvent{VK: 0xA2, Down: true})
	m.forget()
	diag.Stop()
	b, _ := os.ReadFile(path)
	var mem []string
	for _, l := range strings.Split(string(b), "\n") {
		if strings.Contains(l, " MEM ") {
			mem = append(mem, l[strings.Index(l, "MEM"):])
		}
	}
	want := []string{
		"MEM reason=hook-user-event user-held=[]->[LCtrl] logical=[]->[LCtrl]",
		"MEM reason=hook-our-event user-held=[LCtrl]->[LCtrl] logical=[LCtrl]->[]",
		"MEM reason=hook-our-event user-held=[LCtrl]->[LCtrl] logical=[]->[LCtrl]",
		"MEM reason=learn user-held=[LCtrl]->[LShift,LCtrl] logical=[LCtrl]->[LShift,LCtrl]",
		"MEM reason=reset-from-snapshot user-held=[LShift,LCtrl]->[] logical=[LShift,LCtrl]->[]",
		"MEM reason=hook-user-event user-held=[]->[LCtrl] logical=[]->[LCtrl]",
		"MEM reason=forget-blind-hook user-held=[LCtrl]->[] logical=[LCtrl]->[]",
	}
	if strings.Join(mem, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(mem, "\n"), strings.Join(want, "\n"))
	}
	_ = filepath.Join
}
