//go:build windows

package executor

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/yanmad27/supcua-v2/latency"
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

// probeMarker tags the liveness probe's event. The hook acknowledges and consumes it, so it never
// reaches the foreground application.
const probeMarker uintptr = 0x53555050

// guardEmergency offers a physical RCtrl pressed under the keyboard lock to the emergency toggle.
func guardEmergency() {
	if fn := emergencyToggle; fn != nil {
		latency.Mark(latency.Detect)
		go fn()
	}
}

// guardKbdProc is the single WH_KEYBOARD_LL callback of the app. It takes no controller lock and does
// not block: the probe is acknowledged on a channel, everything else goes through ModifierGuard.Pipeline
// (one short mutex; dispatch goes to a queue drained by another goroutine).
func guardKbdProc(nCode int, wParam, lParam uintptr) uintptr {
	if nCode >= 0 && (wParam == wmKeyDown || wParam == wmKeyUp || wParam == wmSysKeyDown || wParam == wmSysKeyUp) {
		kb := *(**kbdllhookstructExec)(unsafe.Pointer(&lParam))
		if kb.dwExtraInfo == probeMarker {
			select {
			case guardProbe <- struct{}{}:
			default:
			}
			return 1
		}
		if g := guardTarget.Load(); g != nil {
			ev := PhysEvent{
				VK:       uint16(kb.vkCode),
				Down:     wParam == wmKeyDown || wParam == wmSysKeyDown,
				Ours:     kb.dwExtraInfo == injectMarker,
				Injected: kb.flags&llkhfInjected != 0,
			}
			if g.Pipeline(ev, guardEmergency) {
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

// probeHook sends a tagged probe key-up and requires the hook to observe it, which proves the hook is
// still installed and being called (Windows removes a hook that times out).
func probeHook() error {
	select {
	case <-guardProbe:
	default:
	}
	in := keyboardINPUT{typ: inputTypeKeyboard, wVk: vkUnassigned, dwFlags: keyEventFlagKeyUp, extraInfo: uint64(probeMarker)}
	if n, _, err := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in)); n != 1 {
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
		if GuardKeyExtended(e.VK) {
			fl |= keyEventFlagExtendedKey
		}
		in[i] = keyboardINPUT{typ: inputTypeKeyboard, wVk: e.VK, wScan: mapVirtualKeyToScanCode(e.VK), dwFlags: fl, extraInfo: uint64(injectMarker)}
	}
	n, _, err := procSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	if int(n) != len(in) {
		return int(n), err
	}
	return int(n), nil
}

var (
	processGuard     *ModifierGuard
	processGuardOnce sync.Once
)

// NewModifierGuard returns the process-wide guard: tagged SendInput and the one low-level keyboard hook.
func NewModifierGuard() *ModifierGuard {
	processGuardOnce.Do(func() {
		install := func() error {
			if err := startGuardHook(); err != nil {
				return err
			}
			guardTarget.Store(processGuard)
			processGuard.Seed(osKeyDown)
			return nil
		}
		processGuard = NewModifierGuardWith(GuardPlatform{
			Install:   install,
			Reinstall: func() error { stopGuardHook(); return install() },
			Probe:     probeHook,
			Send:      sendBatch,
		})
	})
	return processGuard
}
