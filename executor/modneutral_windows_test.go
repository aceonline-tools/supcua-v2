//go:build windows

package executor

import (
	"testing"
	"time"
	"unsafe"
)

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

// The keyboard-lock hook lets the release of a modifier through when its press reached Windows, in any
// run, and swallows every other physical key. No desktop needed.
func TestLockHookPassesReleaseOfHeldModifier(t *testing.T) {
	SetPhysicalModifiers(func(vk uint32) (bool, bool) { return vk == 0xA2, true })
	defer SetPhysicalModifiers(nil)
	swallowed := func(vk uint32, msg uintptr) bool {
		kbs := kbdllhookstructExec{vkCode: vk}
		return keyboardHookProc(0, msg, uintptr(unsafe.Pointer(&kbs))) == 1
	}
	if swallowed(0xA2, 0x0101) {
		t.Error("the held Ctrl's release was swallowed: Ctrl would stay down")
	}
	if !swallowed(0xA2, 0x0100) || !swallowed(0xA0, 0x0101) || !swallowed(0x41, 0x0101) {
		t.Error("other physical keys must stay swallowed")
	}
}

// plainKeyDuringSend is a witness that has another goroutine send a plain key while a batch is being counted.
type plainKeyDuringSend struct {
	t    *testing.T
	sent chan struct{}
}

func (w *plainKeyDuringSend) InjectedSeen() uint64 {
	go func() {
		sendKeyInput(vkDummy, 0, keyEventFlagKeyUp)
		close(w.sent)
	}()
	select {
	case <-w.sent:
		w.t.Error("a plain key was sent between the reading of the count and the batch")
	case <-time.After(50 * time.Millisecond):
	}
	return 0
}

func (w *plainKeyDuringSend) ConfirmInjected(uint64, int) bool {
	select {
	case <-w.sent:
		w.t.Error("a plain key was sent before the batch was confirmed")
	default:
	}
	return true
}

// A parallel plain run's key must not be counted as part of a batch. No desktop needed: whether Windows
// accepts the key-up of an unassigned key does not matter here.
func TestPlainKeyWaitsForTheBatchCheck(t *testing.T) {
	w := &plainKeyDuringSend{t: t, sent: make(chan struct{})}
	SetInjectionWitness(w)
	defer SetInjectionWitness(nil)
	if err := (winModifierDriver{}).Send([]RawEvent{{VK: vkDummy, Up: true}}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-w.sent:
	case <-time.After(5 * time.Second):
		t.Fatal("the plain key was never sent after the batch")
	}
}
