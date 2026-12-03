package elevation

import "testing"

func TestProcessIsStable(t *testing.T) {
	if Process() != Process() {
		t.Fatal("elevation must not change between reads")
	}
}
