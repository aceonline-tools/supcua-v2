//go:build windows

package hotkeycombo

import (
	"runtime"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

var (
	user32             = syscall.NewLazyDLL("user32.dll")
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	pRegisterClassEx   = user32.NewProc("RegisterClassExW")
	pCreateWindowEx    = user32.NewProc("CreateWindowExW")
	pDefWindowProc     = user32.NewProc("DefWindowProcW")
	pGetMessage        = user32.NewProc("GetMessageW")
	pTranslateMessage  = user32.NewProc("TranslateMessage")
	pDispatchMessage   = user32.NewProc("DispatchMessageW")
	pSetForeground     = user32.NewProc("SetForegroundWindow")
	pGetForeground     = user32.NewProc("GetForegroundWindow")
	pGetKeyState       = user32.NewProc("GetKeyState")
	pGetAsyncKeyState  = user32.NewProc("GetAsyncKeyState")
	pSendInput         = user32.NewProc("SendInput")
	pShowWindow        = user32.NewProc("ShowWindow")
	pPostMessage       = user32.NewProc("PostMessageW")
	pPostQuitMessage   = user32.NewProc("PostQuitMessage")
	pGetModuleHandle   = kernel32.NewProc("GetModuleHandleW")
	receiverClassName  = syscall.StringToUTF16Ptr("SupcuaComboReceiver")
	registerClassOnce  sync.Once
	receivers          sync.Map // hwnd -> *receiver
	receiverWndProcPtr = syscall.NewCallback(receiverWndProc)
)

const (
	wmDestroy    = 0x0002
	wmClose      = 0x0010
	wmKeyDown    = 0x0100
	wmChar       = 0x0102
	wmSysKeyDown = 0x0104
	wmSysChar    = 0x0106

	vkShift, vkCtrl, vkAlt        = 0x10, 0x11, 0x12
	vkLShift, vkLCtrl, vkLAlt     = 0xA0, 0xA2, 0xA4
	vkF9, vkF10, vkF11, vkLetterA = 0x78, 0x79, 0x7A, 0x41
	vkR, vkT, vkY                 = 0x52, 0x54, 0x59
)

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type msgStruct struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
	private uint32
}

// event is one keyboard message the receiver saw, with the modifier state of its input queue at
// the moment of delivery.
type event struct {
	msg              uint32
	code             uintptr // virtual key (WM_KEYDOWN/WM_SYSKEYDOWN) or character (WM_CHAR/WM_SYSCHAR)
	ctrl, shift, alt bool
}

type receiver struct {
	hwnd uintptr
	mu   sync.Mutex
	evs  []event
	done chan struct{}
}

func keyDownNow(vk uintptr) bool {
	r, _, _ := pGetKeyState.Call(vk)
	return int16(r) < 0
}

// asyncKeyDown reports the physical-queue state of one exact key (GetAsyncKeyState), which does
// not depend on which thread has processed the input, unlike keyDownNow (GetKeyState).
func asyncKeyDown(vk uintptr) bool {
	r, _, _ := pGetAsyncKeyState.Call(vk)
	return int16(r) < 0
}

func receiverWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch uint32(msg) {
	case wmKeyDown, wmSysKeyDown, wmChar, wmSysChar:
		if v, ok := receivers.Load(hwnd); ok {
			r := v.(*receiver)
			r.mu.Lock()
			r.evs = append(r.evs, event{uint32(msg), wParam, keyDownNow(vkCtrl), keyDownNow(vkShift), keyDownNow(vkAlt)})
			r.mu.Unlock()
		}
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, msg, wParam, lParam)
	return r
}

func newReceiver(t *testing.T) *receiver {
	t.Helper()
	r := &receiver{done: make(chan struct{})}
	ready := make(chan uintptr, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(r.done)
		inst, _, _ := pGetModuleHandle.Call(0)
		registerClassOnce.Do(func() {
			wc := wndClassEx{wndProc: receiverWndProcPtr, instance: inst, className: receiverClassName, background: 6}
			wc.size = uint32(unsafe.Sizeof(wc))
			pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
		})
		title := syscall.StringToUTF16Ptr("supcua combo receiver")
		const wsOverlappedWindow, wsVisible = 0x00CF0000, 0x10000000
		hwnd, _, _ := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(receiverClassName)), uintptr(unsafe.Pointer(title)),
			wsOverlappedWindow|wsVisible, 100, 100, 480, 240, 0, 0, inst, 0)
		if hwnd != 0 {
			r.hwnd = hwnd
			receivers.Store(hwnd, r)
			pShowWindow.Call(hwnd, 5)
		}
		ready <- hwnd
		if hwnd == 0 {
			return
		}
		var m msgStruct
		for {
			ret, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(ret) <= 0 {
				return
			}
			pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
			pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	if hwnd := <-ready; hwnd == 0 {
		t.Fatal("CreateWindowEx failed: no usable window station on this runner")
	}
	t.Cleanup(func() {
		pPostMessage.Call(r.hwnd, wmClose, 0, 0)
		select {
		case <-r.done:
		case <-time.After(2 * time.Second):
		}
		receivers.Delete(r.hwnd)
	})
	r.takeForeground(t)
	return r
}

// takeForeground makes the receiver the foreground window, which is where SendInput keystrokes and
// RegisterHotKey presses land. A tap of Alt first lifts the foreground-lock restriction.
func (r *receiver) takeForeground(t *testing.T) {
	t.Helper()
	for i := 0; i < 30; i++ {
		if fg, _, _ := pGetForeground.Call(); fg == r.hwnd {
			return
		}
		sendKeys(keyEv{vkLAlt, false}, keyEv{vkLAlt, true})
		pSetForeground.Call(r.hwnd)
		time.Sleep(100 * time.Millisecond)
	}
	fg, _, _ := pGetForeground.Call()
	t.Fatalf("receiver could not become the foreground window (foreground=%#x receiver=%#x): this runner has no interactive desktop for focus-dependent tests", fg, r.hwnd)
}

func (r *receiver) snapshot() []event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]event(nil), r.evs...)
}

// chars returns the WM_CHAR/WM_SYSCHAR codes received.
func (r *receiver) chars() []uintptr {
	var out []uintptr
	for _, e := range r.snapshot() {
		if e.msg == wmChar || e.msg == wmSysChar {
			out = append(out, e.code)
		}
	}
	return out
}

// keyDowns returns the key-down events of vk.
func (r *receiver) keyDowns(vk uintptr) []event {
	var out []event
	for _, e := range r.snapshot() {
		if (e.msg == wmKeyDown || e.msg == wmSysKeyDown) && e.code == vk {
			out = append(out, e)
		}
	}
	return out
}

type keyInput struct {
	typ       uint32
	_         uint32
	vk        uint16
	scan      uint16
	flags     uint32
	time      uint32
	_2        uint32
	extraInfo uint64
	_3        uint32
}

type keyEv struct {
	vk uint16
	up bool
}

func dn(vk uint16) keyEv { return keyEv{vk, false} }
func up(vk uint16) keyEv { return keyEv{vk, true} }

// sendKeys injects the events one SendInput call each, in order, with a short gap so the hotkey
// listener and the input queue see each transition.
func sendKeys(evs ...keyEv) {
	for _, e := range evs {
		in := keyInput{typ: 1, vk: e.vk}
		if e.up {
			in.flags = 0x0002
		}
		pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
		time.Sleep(15 * time.Millisecond)
	}
}

func tap(vk uint16) { sendKeys(dn(vk), up(vk)) }

// anyModifierDown reports every Ctrl/Alt/Shift/Win virtual key GetAsyncKeyState still sees down.
func anyModifierDown() []uintptr {
	var down []uintptr
	for _, vk := range []uintptr{0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5, 0x5B, 0x5C, 0x10, 0x11, 0x12} {
		if r, _, _ := pGetAsyncKeyState.Call(vk); int16(r) < 0 {
			down = append(down, vk)
		}
	}
	return down
}
