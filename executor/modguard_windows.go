//go:build windows

package executor

import (
	"errors"
	"fmt"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	procGetAsyncKeyStateGuard = user32DLL.NewProc("GetAsyncKeyState")
	procGetMessageW           = user32DLL.NewProc("GetMessageW")
	guardKbdCB                = syscall.NewCallback(guardKbdProc)
	guardTarget               atomic.Pointer[ModifierGuard]
	guardHookUp               atomic.Bool
	guardProbe                = make(chan struct{}, 1)
	procPostThreadMessageW    = user32DLL.NewProc("PostThreadMessageW")
	procGetCurrentThreadID    = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")
)

const (
	wmQuit        = 0x0012
	probeDeadline = 50 * time.Millisecond
)

const (
	whKeyboardLL = 13
	wmKeyDown    = 0x0100
	wmKeyUp      = 0x0101
	wmSysKeyDown = 0x0104
	wmSysKeyUp   = 0x0105
)

// guardKbdProc is the always-on WH_KEYBOARD_LL callback of the modifier guard. It never blocks: it
// forwards the event to the guard (a mutex-protected ledger update; the hotkey dispatch it may
// trigger goes through a buffered channel) and swallows only what the guard decides to.
func guardKbdProc(nCode int, wParam, lParam uintptr) uintptr {
	if nCode >= 0 && (wParam == wmKeyDown || wParam == wmKeyUp || wParam == wmSysKeyDown || wParam == wmSysKeyUp) {
		kb := *(**kbdllhookstructExec)(unsafe.Pointer(&lParam))
		if kb.dwExtraInfo == injectMarker {
			if kb.vkCode == uint32(vkUnassigned) {
				select {
				case guardProbe <- struct{}{}:
				default:
				}
			}
		} else if g := guardTarget.Load(); g != nil {
			if g.HookEvent(uint16(kb.vkCode), wParam == wmKeyDown || wParam == wmSysKeyDown, false) {
				return 1
			}
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return r
}

type guardThread struct {
	tid  atomic.Uint32
	done chan struct{}
}

var guardCur atomic.Pointer[guardThread]

// startGuardHook installs the hook on its own locked thread and returns only once it is live (or
// failed). The thread pumps messages until stopGuardHook, then unhooks and invalidates the guard.
func startGuardHook() error {
	if guardHookUp.Load() {
		return nil
	}
	res := make(chan error, 1)
	th := &guardThread{done: make(chan struct{})}
	go func() {
		runtime.LockOSThread()
		defer close(th.done)
		h, _, err := procSetWindowsHookExW.Call(whKeyboardLL, guardKbdCB, 0, 0)
		if h == 0 {
			res <- fmt.Errorf("SetWindowsHookExW: %v", err)
			return
		}
		tid, _, _ := procGetCurrentThreadID.Call()
		th.tid.Store(uint32(tid))
		guardCur.Store(th)
		guardHookUp.Store(true)
		res <- nil
		var msg winMsg
		for {
			if r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0); int32(r) <= 0 {
				break
			}
		}
		procUnhookWindowsHookEx.Call(h)
		guardHookUp.Store(false)
		if g := guardTarget.Load(); g != nil {
			g.Invalidate()
		}
	}()
	return <-res
}

// stopGuardHook ends the hook thread (if any) and waits for it to unhook.
func stopGuardHook() {
	th := guardCur.Swap(nil)
	if th == nil {
		return
	}
	procPostThreadMessageW.Call(uintptr(th.tid.Load()), wmQuit, 0, 0)
	select {
	case <-th.done:
	case <-time.After(time.Second):
	}
}

// probeHook sends a tagged key-up of the unassigned key and requires the hook to observe it, which
// proves the hook is still installed and being called (Windows removes a hook that times out).
func probeHook() error {
	select {
	case <-guardProbe:
	default:
	}
	if n, err := sendBatch([]KeyEvent{{VK: vkUnassigned, Up: true}}); n != 1 {
		return fmt.Errorf("probe SendInput: %v", err)
	}
	t := time.NewTimer(probeDeadline)
	defer t.Stop()
	select {
	case <-guardProbe:
		return nil
	case <-t.C:
		return errors.New("hook did not observe the probe event")
	}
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
	install := func() error {
		if err := startGuardHook(); err != nil {
			return err
		}
		guardTarget.Store(g)
		g.Seed(osKeyDown)
		return nil
	}
	g = NewModifierGuardWith(GuardPlatform{
		Install:   install,
		Reinstall: func() error { stopGuardHook(); return install() },
		Probe:     probeHook,
		Send:      sendBatch,
	})
	return g
}
