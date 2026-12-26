//go:build ctrldiag

package executor

import (
	"os"
	"strings"
	"testing"

	"github.com/yanmad27/supcua-v2/diag"
)

type physDriver struct {
	*fakeDriver
	held, known bool
}

func (d *physDriver) Physical(uint16) (bool, bool) { return d.held, d.known }

// settle logs what Physical answered and whether it knew, once per pass.
func TestSettleLogsWhatPhysicalAnswered(t *testing.T) {
	path, err := diag.Start(diag.Config{Dirs: []string{t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	n := newNeutraliser(nil, ModCtrl, &physDriver{fakeDriver: &fakeDriver{}, held: false, known: true})
	n.settle([]uint16{0xA2}, true) // injected down, the user does not hold it: one release, then agrees
	diag.Stop()
	b, _ := os.ReadFile(path)
	out := string(b)
	if c := strings.Count(out, "DECISION settle key=LCtrl physical-held=false known=true want=down"); c != 1 {
		t.Fatalf("first pass logged %d times:\n%s", c, out)
	}
	if !strings.Contains(out, "DECISION settle key=LCtrl physical-held=false known=true want=up") {
		t.Fatalf("second pass missing:\n%s", out)
	}
}
