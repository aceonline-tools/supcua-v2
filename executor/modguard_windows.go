//go:build windows

package executor

import (
	"fmt"
	"runtime"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	procGetAsyncKeyStateGuard = user32DLL.NewProc("GetAsyncKeyState")
	procGetMessageW           = user32DLL.NewProc("GetMessageW")
	guardKbdCB                = syscall.NewCallback(guardKbdProc)
	guardTarget               atomic.Pointer[ModifierGuard]
	guardHookUp               atomic.Bool
)

const (
	whKeyboardLL = 13
	wmKeyDown    = 0x0100
	wmKeyUp      = 0x0101
	wmSysKeyDown = 0x0104
	wmSysKeyUp   = 0x0105
)

// guardKbdProc is the always-on WH_KEYBOARD_LL callback of the modifier guard: it only forwards
// modifier events to the ledger and swallows nothing but the trigger modifiers it was told to.
func guardKbdProc(nCode int, wParam, lParam uintptr) uintptr {
	if nCode >= 0 && (wParam == wmKeyDown || wParam == wmKeyUp || wParam == wmSysKeyDown || wParam == wmSysKeyUp) {
		if g := guardTarget.Load(); g != nil {
			kb := *(**kbdllhookstructExec)(unsafe.Pointer(&lParam))
			if g.HookEvent(uint16(kb.vkCode), wParam == wmKeyDown || wParam == wmSysKeyDown, kb.dwExtraInfo == injectMarker) {
				return 1
			}
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return r
}

// startGuardHook installs the hook on its own locked thread and returns only once it is live (or
// failed). The thread then pumps messages for the life of the process.
func startGuardHook() error {
	if guardHookUp.Load() {
		return nil
	}
	res := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		h, _, err := procSetWindowsHookExW.Call(whKeyboardLL, guardKbdCB, 0, 0)
		if h == 0 {
			res <- fmt.Errorf("SetWindowsHookExW: %v", err)
			return
		}
		guardHookUp.Store(true)
		res <- nil
		var msg winMsg
		for {
			if r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0); int32(r) <= 0 {
				break
			}
		}
		guardHookUp.Store(false)
		procUnhookWindowsHookEx.Call(h)
	}()
	return <-res
}

func osKeyDown(vk uint16) bool {
	r, _, _ := procGetAsyncKeyStateGuard.Call(uintptr(vk))
	return int16(r) < 0
}

func sendBatch(batch []KeyEvent) (int, error) {
	in := make([]keyboardINPUT, len(batch))
	for i, e := range batch {
		fl := uint32(0)
		if e.Up {
			fl = keyEventFlagKeyUp
		}
		in[i] = keyboardINPUT{typ: inputTypeKeyboard, wVk: e.VK, wScan: mapVirtualKeyToScanCode(e.VK), dwFlags: extendedFlags(e.VK, fl), extraInfo: uint64(injectMarker)}
	}
	n, _, err := procSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	if int(n) != len(in) {
		return int(n), err
	}
	return int(n), nil
}

// NewModifierGuard is the production guard: tagged SendInput and the process-wide low-level hook.
func NewModifierGuard() *ModifierGuard {
	var g *ModifierGuard
	g = NewModifierGuardWith(GuardPlatform{
		Install: func() error {
			if err := startGuardHook(); err != nil {
				return err
			}
			guardTarget.Store(g)
			g.Seed(osKeyDown)
			return nil
		},
		Send:      sendBatch,
		StillDown: osKeyDown,
	})
	return g
}
