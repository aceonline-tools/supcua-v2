package webview

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"github.com/yanmad27/supcua-v2/diag"
	"golang.org/x/sys/windows"
)

// ErrCaptureActive: only one keyboard capture can run at a time.
var ErrCaptureActive = errors.New("a keyboard capture is already active")

var (
	procSetWindowsHookExW   = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx      = user32.NewProc("CallNextHookEx")
	procGetAsyncKeyState    = user32.NewProc("GetAsyncKeyState")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procPostThreadMessageW  = user32.NewProc("PostThreadMessageW")
)

type kbdllhookstruct struct {
	vkCode      uint32
	scanCode    uint32
	flags       uint32
	time        uint32
	dwExtraInfo uintptr
}

type keySession struct {
	isActive func() bool
	onKey    func(KeyEvent) bool
	hook     atomic.Uintptr
	tracker  *keyTracker
}

var (
	activeKeySession atomic.Pointer[keySession]
	keyHookOnce      sync.Once
	keyHookCallback  uintptr // created exactly once per process (NewCallback slots are never freed)
)

func keyHookProc(nCode int, wParam, lParam uintptr) uintptr {
	t0 := diag.Now()
	s := activeKeySession.Load()
	if s == nil {
		r, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
		return r
	}
	if nCode >= 0 {
		k := (*kbdllhookstruct)(ptrFrom(lParam))
		res := s.tracker.process(k.vkCode, wParam, s.isActive(), asyncDownVK, asyncDownVK)
		swallow := res.SwallowAlt
		if res.Emit && s.onKey(res.Event) {
			swallow = true
		}
		if wParam >= 0x100 && wParam <= 0x105 {
			v := diag.VPassOther
			if swallow && !res.Pass {
				v = diag.VSwallowed
			}
			diag.Decide(diag.SrcCapture, v, k.vkCode, k.scanCode, k.flags, k.dwExtraInfo, wParam == 0x101 || wParam == 0x105, false)
		}
		if swallow && !res.Pass {
			if p := keySwallowObserver.Load(); p != nil && k.flags&0x10 == 0 && wParam >= 0x100 && wParam <= 0x105 {
				(*p)(k.vkCode, k.scanCode, k.flags, wParam == 0x100 || wParam == 0x104)
			}
			diag.Slow(diag.SrcCapture, t0)
			return 1
		}
	}
	r, _, _ := procCallNextHookEx.Call(s.hook.Load(), uintptr(nCode), wParam, lParam)
	diag.Slow(diag.SrcCapture, t0)
	return r
}

func asyncDownVK(vk uint32) bool { return asyncDown(uintptr(vk)) }

func asyncDown(vk uintptr) bool {
	s, _, _ := procGetAsyncKeyState.Call(vk)
	return uint16(s)&0x8000 != 0
}

// StartKeyCapture installs a WH_KEYBOARD_LL hook on its own locked thread (T_CAPTURE) with
// its own message pump, so the hook answers inside LowLevelHooksTimeout even if the UI
// thread is busy. isActive gates events (e.g. host window is foreground); onKey runs on the
// hook thread, must not block, and returns true to swallow the key. Alt is always swallowed
// while active. stop unhooks and waits for the thread (2 s bound); it is idempotent.
func StartKeyCapture(isActive func() bool, onKey func(KeyEvent) bool) (stop func(), err error) {
	return startObservedCapture(isActive, onKey, false)
}

// StartKeyCaptureWithAlt is StartKeyCapture that also delivers Alt key events (VK_LMENU/VK_RMENU,
// down and up) to onKey, for recorders that must see a bare Alt tap. Alt is swallowed regardless.
func StartKeyCaptureWithAlt(isActive func() bool, onKey func(KeyEvent) bool) (stop func(), err error) {
	return startObservedCapture(isActive, onKey, true)
}

// captureObserver is told when a key capture session starts (true) and ends (false). Capture
// swallows keys before legacy hotkeys see them, so the hotkey layer treats it as input-blocked.
var captureObserver atomic.Pointer[func(on bool)]

// SetCaptureObserver registers the capture start/end observer (nil clears it).
func SetCaptureObserver(fn func(on bool)) {
	if fn == nil {
		captureObserver.Store(nil)
		return
	}
	captureObserver.Store(&fn)
}

// keySwallowObserver receives every physical key event the capture hook swallows, so the combo
// hotkeys' key state stays true through a capture.
var keySwallowObserver atomic.Pointer[func(vk, scan, flags uint32, down bool)]

// SetKeySwallowObserver registers the swallowed-key observer (nil clears it).
func SetKeySwallowObserver(fn func(vk, scan, flags uint32, down bool)) {
	if fn == nil {
		keySwallowObserver.Store(nil)
		return
	}
	keySwallowObserver.Store(&fn)
}

func notifyCapture(on bool) {
	code := diag.StCaptureOff
	if on {
		code = diag.StCaptureOn
	}
	diag.State(diag.SrcCapture, code, 0)
	if p := captureObserver.Load(); p != nil {
		(*p)(on)
	}
}

func startObservedCapture(isActive func() bool, onKey func(KeyEvent) bool, emitAlt bool) (func(), error) {
	if activeKeySession.Load() != nil {
		return nil, ErrCaptureActive
	}
	notifyCapture(true)
	inner, err := startKeyCapture(isActive, onKey, emitAlt)
	if err != nil {
		notifyCapture(false)
		return nil, err
	}
	var once sync.Once
	return func() {
		inner()
		once.Do(func() { notifyCapture(false) })
	}, nil
}

func startKeyCapture(isActive func() bool, onKey func(KeyEvent) bool, emitAlt bool) (stop func(), err error) {
	keyHookOnce.Do(func() { keyHookCallback = newCallback(keyHookProc) })
	s := &keySession{isActive: isActive, onKey: onKey, tracker: newKeyTracker(asyncDownVK)}
	s.tracker.emitAlt = emitAlt
	if !activeKeySession.CompareAndSwap(nil, s) {
		return nil, ErrCaptureActive
	}
	type started struct {
		tid uint32
		err error
	}
	ready := make(chan started, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		h, _, e := procSetWindowsHookExW.Call(13, keyHookCallback, 0, 0) // WH_KEYBOARD_LL
		if h == 0 {
			diag.State(diag.SrcCapture, diag.StHookFailed, 0)
			ready <- started{err: e}
			return
		}
		diag.State(diag.SrcCapture, diag.StHookInstalled, 0)
		s.hook.Store(h)
		ready <- started{tid: windows.GetCurrentThreadId()}
		var msg win.MSG
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 { // WM_QUIT or error
				break
			}
		}
		procUnhookWindowsHookEx.Call(h)
	}()
	st := <-ready
	if st.err != nil {
		activeKeySession.Store(nil)
		<-done
		return nil, st.err
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			activeKeySession.Store(nil)
			procPostThreadMessageW.Call(uintptr(st.tid), 0x0012, 0, 0) // WM_QUIT
			select {
			case <-done:
			case <-time.After(2 * time.Second):
			}
		})
	}, nil
}

// CursorPos returns the current cursor position in screen pixels.
func CursorPos() (x, y int, ok bool) {
	var p win.POINT
	if !win.GetCursorPos(&p) {
		return 0, 0, false
	}
	return int(p.X), int(p.Y), true
}

// StartMousePick polls GetAsyncKeyState(vk) every 50 ms (the "P key" coordinate capture,
// parity with ui/script_edit_dialog.go registerPickHotkey) and calls onPick with the cursor
// position on every press. One goroutine per call, ended by stop (idempotent, waits for it).
func StartMousePick(vk uint32, active func() bool, onPick func(x, y int)) (stop func()) {
	quit := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(50 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-quit:
				return
			case <-t.C:
				mouseTick(vk, func(k uint32) bool {
					r, _, _ := procGetAsyncKeyState.Call(uintptr(k))
					return r&1 != 0 // pressed since last call
				}, active, CursorPos, onPick)
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(quit); <-done }) }
}

// ForegroundIs returns an isActive gate: true while hwnd() is the foreground window.
func ForegroundIs(hwnd func() uintptr) func() bool {
	return func() bool {
		fg, _, _ := procGetForegroundWindow.Call()
		return fg != 0 && fg == hwnd()
	}
}
