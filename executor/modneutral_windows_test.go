//go:build windows

package executor

import "testing"

// Batch events for left Ctrl/Alt must not carry the extended bit (with it, scan 0x1D/0x38 names
// the right key); right keys and Win keep it. No desktop needed.
func TestBatchFlags(t *testing.T) {
	for _, tc := range []struct {
		vk   uint16
		want bool
	}{{0xA2, false}, {0xA4, false}, {0xA3, true}, {0xA5, true}, {0x5B, true}, {0xA0, false}, {0x41, false}} {
		for _, base := range []uint32{0, keyEventFlagKeyUp} {
			got := batchFlags(tc.vk, base)
			if ext := got&keyEventFlagExtendedKey != 0; ext != tc.want || got&keyEventFlagKeyUp != base {
				t.Errorf("vk %#x base %#x: flags %#x, want extended=%v", tc.vk, base, got, tc.want)
			}
		}
	}
}
