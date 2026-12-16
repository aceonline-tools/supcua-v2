//go:build windows

package executor

import (
	"testing"
	"unsafe"
)

// INPUT on amd64: DWORD type @0, union @8 (aligned to 8), sizeof 40. KEYBDINPUT: wVk @8, wScan @10,
// dwFlags @12, time @16, dwExtraInfo @24. MOUSEINPUT: dx @8, dy @12, mouseData @16, dwFlags @20,
// time @24, dwExtraInfo @32.
func TestInputStructLayoutMatchesWin32(t *testing.T) {
	var k keyboardINPUT
	var m mouseINPUT
	got := []uintptr{
		unsafe.Sizeof(k), unsafe.Offsetof(k.wVk), unsafe.Offsetof(k.wScan), unsafe.Offsetof(k.dwFlags), unsafe.Offsetof(k.time), unsafe.Offsetof(k.extraInfo),
		unsafe.Sizeof(m), unsafe.Offsetof(m.dx), unsafe.Offsetof(m.mouseData), unsafe.Offsetof(m.dwFlags), unsafe.Offsetof(m.time), unsafe.Offsetof(m.extraInfo),
	}
	want := []uintptr{40, 8, 10, 12, 16, 24, 40, 8, 16, 20, 24, 32}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("layout[%d] = %d, want %d (all: %v)", i, got[i], want[i], got)
		}
	}
}
