//go:build windows && supcua_integration

package modonly

import (
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/yanmad27/supcua-v2/hotkey"
	"github.com/yanmad27/supcua-v2/model"
)

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	kernel32          = syscall.NewLazyDLL("kernel32.dll")
	pRegisterClassEx  = user32.NewProc("RegisterClassExW")
	pCreateWindowEx   = user32.NewProc("CreateWindowExW")
	pDefWindowProc    = user32.NewProc("DefWindowProcW")
	pGetMessage       = user32.NewProc("GetMessageW")
	pTranslateMessage = user32.NewProc("TranslateMessage")
	pDispatchMessage  = user32.NewProc("DispatchMessageW")
	pSetForeground    = user32.NewProc("SetForegroundWindow")
	pGetForeground    = user32.NewProc("GetForegroundWindow")
	pGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")
	pSendInput        = user32.NewProc("SendInput")
	pShowWindow       = user32.NewProc("ShowWindow")
	pPostMessage      = user32.NewProc("PostMessageW")
	pPostQuitMessage  = user32.NewProc("PostQuitMessage")
	pGetClassName     = user32.NewProc("GetClassNameW")
	pGetWindowPID     = user32.NewProc("GetWindowThreadProcessId")
	pGetModuleHandle  = kernel32.NewProc("GetModuleHandleW")
	pOpenProcess      = kernel32.NewProc("OpenProcess")
	pCloseHandle      = kernel32.NewProc("CloseHandle")
	pQueryImageName   = kernel32.NewProc("QueryFullProcessImageNameW")

	className = syscall.StringToUTF16Ptr("SupcuaModOnlyReceiver")
	classOnce sync.Once
	wndProcCB = syscall.NewCallback(wndProc)
	rcvs      sync.Map
)

const (
	vkLShift, vkRShift = 0xA0, 0xA1
	vkLCtrl, vkRCtrl   = 0xA2, 0xA3
	vkLAlt, vkRAlt     = 0xA4, 0xA5
	vkLWin, vkRWin     = 0x5B, 0x5C
	vkW, vkF8, vkF9    = 0x57, 0x77, 0x78
	vkRight, vkEsc     = 0x27, 0x1B
)

var allModVKs = []uint16{vkLShift, vkRShift, vkLCtrl, vkRCtrl, vkLAlt, vkRAlt, vkLWin, vkRWin}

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

type receiver struct {
	hwnd  uintptr
	done  chan struct{}
	chars atomic.Int32
}

func wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch uint32(msg) {
	case 0x0102, 0x0106: // WM_CHAR, WM_SYSCHAR
		if v, ok := rcvs.Load(hwnd); ok {
			v.(*receiver).chars.Add(1)
		}
	case 0x0002: // WM_DESTROY
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, msg, wParam, lParam)
	return r
}

func requireIntegration(t *testing.T) {
	t.Helper()
	if os.Getenv("SUPCUA_INTEGRATION") != "1" {
		t.Skip("set SUPCUA_INTEGRATION=1 to run the SendInput / low-level hook integration tests")
	}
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
		classOnce.Do(func() {
			wc := wndClassEx{wndProc: wndProcCB, instance: inst, className: className, background: 6}
			wc.size = uint32(unsafe.Sizeof(wc))
			pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
		})
		title := syscall.StringToUTF16Ptr("supcua modonly receiver")
		hwnd, _, _ := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)),
			0x00CF0000|0x10000000, 100, 100, 480, 240, 0, 0, inst, 0)
		if hwnd != 0 {
			r.hwnd = hwnd
			rcvs.Store(hwnd, r)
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
		pPostMessage.Call(r.hwnd, 0x0010, 0, 0)
		select {
		case <-r.done:
		case <-time.After(2 * time.Second):
		}
		rcvs.Delete(r.hwnd)
	})
	if !r.tryForeground() {
		fg, _, _ := pGetForeground.Call()
		t.Fatalf("receiver could not become the foreground window (foreground=%#x receiver=%#x): no interactive desktop", fg, r.hwnd)
	}
	return r
}

func (r *receiver) tryForeground() bool {
	for i := 0; i < 30; i++ {
		if fg, _, _ := pGetForeground.Call(); fg == r.hwnd {
			return true
		}
		sendKeys(nil, dn(vkLAlt), up(vkLAlt))
		pSetForeground.Call(r.hwnd)
		time.Sleep(100 * time.Millisecond)
	}
	return false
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

// sendKeys injects the events one SendInput call each. With a non-nil t, every call must report that
// it injected exactly one event, otherwise the test fails (an ignored refusal would make a negative
// test pass for the wrong reason).
func sendKeys(t testing.TB, evs ...keyEv) {
	if t != nil {
		t.Helper()
	}
	for _, e := range evs {
		in := keyInput{typ: 1, vk: e.vk}
		if e.up {
			in.flags = 0x0002
		}
		if e.vk == vkRight || e.vk == vkRCtrl || e.vk == vkRAlt || e.vk == vkLWin || e.vk == vkRWin {
			in.flags |= 0x0001 // KEYEVENTF_EXTENDEDKEY
		}
		n, _, err := pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
		if n != 1 && t != nil {
			t.Fatalf("SendInput vk %#x up=%v injected %d events: %v", e.vk, e.up, n, err)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func modsDown() []uint16 {
	var out []uint16
	for _, vk := range append(append([]uint16{}, allModVKs...), 0x10, 0x11, 0x12) {
		if r, _, _ := pGetAsyncKeyState.Call(uintptr(vk)); int16(r) < 0 {
			out = append(out, vk)
		}
	}
	return out
}

// rig is a real hotkey.Manager (RegisterHotKey listener + chord hooks) with fire counters.
type rig struct {
	t   *testing.T
	m   *hotkey.Manager
	rcv *receiver
	mu  sync.Mutex
	cnt map[string]int
}

// newRig registers the cleanups BEFORE any key can go down. They run last-registered-first, so the
// neutral-state assertion runs first (it sees exactly what the scenario left behind), then the hooks
// are unregistered, then the release-everything recovery repairs whatever is still down.
func newRig(t *testing.T) *rig {
	t.Helper()
	requireIntegration(t)
	rcv := newReceiver(t)
	t.Cleanup(func() {
		for _, vk := range allModVKs {
			sendKeys(nil, up(vk))
		}
		sendKeys(nil, up(vkW), up(vkF8), up(vkF9), up(vkRight))
	})
	m := hotkey.NewManager()
	go m.ListenForHotkeys()
	m.SetChordInjectedAsPhysical(true)
	g := &rig{t: t, m: m, rcv: rcv, cnt: map[string]int{}}
	t.Cleanup(m.UnregisterAll)
	t.Cleanup(func() {
		if down := modsDown(); len(down) != 0 {
			t.Errorf("modifier VKs still down at the end of the scenario, before corrective cleanup: %#x", down)
		}
	})
	return g
}

func (g *rig) bump(name string) hotkey.HotkeyCallback {
	return func(int, uint64) {
		g.mu.Lock()
		g.cnt[name]++
		g.mu.Unlock()
	}
}

func (g *rig) count(name string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.cnt[name]
}

func (g *rig) chord(name string, mods ...string) {
	g.t.Helper()
	if _, err := g.m.RegisterChord(model.Hotkey{Modifiers: mods}, g.bump(name)); err != nil {
		g.t.Fatalf("RegisterChord %s: %v", name, err)
	}
}

func (g *rig) legacy(name string, mods []string, key string) {
	g.t.Helper()
	if _, err := g.m.Register(model.Hotkey{Modifiers: mods, Key: key}, g.bump(name)); err != nil {
		g.t.Fatalf("Register %s: %v", name, err)
	}
}

func (g *rig) waitCount(name string, want int) bool {
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if g.count(name) >= want {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func settle() { time.Sleep(450 * time.Millisecond) }

// focus requires the receiver to be the foreground window before a step.
func (g *rig) focus() {
	g.t.Helper()
	if !g.rcv.tryForeground() {
		g.t.Fatal("receiver lost the foreground")
	}
}

// send injects the events with the receiver verified as foreground first.
func (g *rig) send(evs ...keyEv) {
	g.t.Helper()
	g.focus()
	sendKeys(g.t, evs...)
}

// registerControl registers the positive control chord RCtrl+RShift (disjoint from every subject
// chord, which are left-sided) and proves the hook delivers it now. control() can be called again
// after a negative scenario: if the hook died meanwhile, the test fails.
func (g *rig) registerControl() {
	g.t.Helper()
	g.chord("control", "rctrl", "rshift")
	g.control()
}

func (g *rig) control() {
	g.t.Helper()
	before := g.count("control")
	g.send(dn(vkRCtrl), dn(vkRShift), up(vkRShift), up(vkRCtrl))
	if !g.waitCount("control", before+1) {
		g.t.Fatal("positive control RCtrl+RShift did not fire: the hook is not delivering")
	}
	settle()
}

// foregroundInfo reports the foreground window's class and executable base name.
func foregroundInfo() (hwnd uintptr, class, exe string) {
	hwnd, _, _ = pGetForeground.Call()
	buf := make([]uint16, 256)
	n, _, _ := pGetClassName.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 256)
	class = syscall.UTF16ToString(buf[:n])
	var pid uint32
	pGetWindowPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if h, _, _ := pOpenProcess.Call(0x1000, 0, uintptr(pid)); h != 0 {
		defer pCloseHandle.Call(h)
		pb := make([]uint16, 520)
		sz := uint32(len(pb))
		if ok, _, _ := pQueryImageName.Call(h, 0, uintptr(unsafe.Pointer(&pb[0])), uintptr(unsafe.Pointer(&sz))); ok != 0 {
			p := syscall.UTF16ToString(pb[:sz])
			for i := len(p) - 1; i >= 0; i-- {
				if p[i] == '\\' {
					p = p[i+1:]
					break
				}
			}
			exe = p
		}
	}
	return
}

func modHK(mods ...string) model.Hotkey { return model.Hotkey{Modifiers: mods} }
