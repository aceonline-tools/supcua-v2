//go:build windows && ctrldiag

package hotkeycombo

import (
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// startRawInputForTest registers this process for keyboard Raw Input with RIDEV_INPUTSINK on a hidden
// window, as the first diagnostic build did. It is test-only: the diagnostic exe uses no Raw Input, and
// TestDiagHookCallbacksWithAndWithoutRawInput compares the combo hook with and without it.
func startRawInputForTest(t *testing.T) (stop func()) {
	t.Helper()
	pRegisterRaw := user32.NewProc("RegisterRawInputDevices")
	pPostThreadMessage := user32.NewProc("PostThreadMessageW")
	pDestroyWindow := user32.NewProc("DestroyWindow")
	pUnregisterClass := user32.NewProc("UnregisterClassW")
	pGetCurrentThreadID := kernel32.NewProc("GetCurrentThreadId")
	type res struct {
		tid uint32
		err error
	}
	ready := make(chan res, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		hinst, _, _ := pGetModuleHandle.Call(0)
		name, _ := syscall.UTF16PtrFromString("supcuTestRawInput")
		wc := struct {
			size, style         uint32
			proc                uintptr
			clsExtra, wndExtra  int32
			inst, icon, cur, bg uintptr
			menu, class         *uint16
			iconSm              uintptr
		}{proc: syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
			r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
			return r
		}), inst: hinst, class: name}
		wc.size = uint32(unsafe.Sizeof(wc))
		if a, _, e := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); a == 0 {
			ready <- res{err: e}
			return
		}
		defer pUnregisterClass.Call(uintptr(unsafe.Pointer(name)), hinst)
		hwnd, _, e := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(name)), 0, 0x80000000, 0, 0, 0, 0, 0, 0, hinst, 0)
		if hwnd == 0 {
			ready <- res{err: e}
			return
		}
		defer pDestroyWindow.Call(hwnd)
		dev := struct {
			page, usage uint16
			flags       uint32
			target      uintptr
		}{1, 6, 0x100, hwnd} // keyboard, RIDEV_INPUTSINK
		if r, _, e := pRegisterRaw.Call(uintptr(unsafe.Pointer(&dev)), 1, unsafe.Sizeof(dev)); r == 0 {
			ready <- res{err: e}
			return
		}
		tid, _, _ := pGetCurrentThreadID.Call()
		ready <- res{tid: uint32(tid)}
		var msg [48]byte
		for {
			r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			pDispatchMessage.Call(uintptr(unsafe.Pointer(&msg[0])))
		}
		dev.flags, dev.target = 1, 0 // RIDEV_REMOVE
		pRegisterRaw.Call(uintptr(unsafe.Pointer(&dev)), 1, unsafe.Sizeof(dev))
	}()
	r := <-ready
	if r.err != nil {
		<-done
		t.Fatalf("Raw Input registration failed: %v", r.err)
	}
	return func() {
		pPostThreadMessage.Call(uintptr(r.tid), 0x0012, 0, 0) // WM_QUIT
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}
