//go:build windows

package diag

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procAsyncKey          = lazyProc("GetAsyncKeyState")
	procForeground        = lazyProc("GetForegroundWindow")
	procWindowThreadPID   = lazyProc("GetWindowThreadProcessId")
	procRegisterClass     = lazyProc("RegisterClassExW")
	procCreateWindow      = lazyProc("CreateWindowExW")
	procDefWindowProc     = lazyProc("DefWindowProcW")
	procGetMessage        = lazyProc("GetMessageW")
	procPostThreadMessage = lazyProc("PostThreadMessageW")
	procDestroyWindow     = lazyProc("DestroyWindow")
	procDispatchMessage   = lazyProc("DispatchMessageW")
	procUnregisterClass   = lazyProc("UnregisterClassW")
	procRegisterRaw       = lazyProc("RegisterRawInputDevices")
	procGetRawInputData   = lazyProc("GetRawInputData")
)

// lazyProc is nil in a normal build, so those builds carry none of these names.
func lazyProc(name string) *windows.LazyProc {
	if !Enabled {
		return nil
	}
	return windows.NewLazySystemDLL("user32.dll").NewProc(name)
}

func errno(err error) uint32 {
	var e syscall.Errno
	if errors.As(err, &e) {
		return uint32(e)
	}
	return 0
}

func platformInfo() string {
	v := windows.RtlGetVersion()
	return fmt.Sprintf("%d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
}

var fgPID, fgState uint32 // consumer goroutine only

// foregroundElevation: 1 normal, 2 elevated, 0 unknown (process or token not readable, which is what an
// elevated or protected window looks like from a normal process).
func foregroundElevation() uint8 {
	hwnd, _, _ := procForeground.Call()
	if hwnd == 0 {
		return 0
	}
	var pid uint32
	procWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return 0
	}
	if pid == fgPID {
		return uint8(fgState)
	}
	fgPID, fgState = pid, 0
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	var tok windows.Token
	if windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok) != nil {
		return 0
	}
	defer tok.Close()
	fgState = 1
	if tok.IsElevated() {
		fgState = 2
	}
	return uint8(fgState)
}

func platformSample() Sample {
	var s Sample
	for i, vk := range modifierVK {
		if r, _, _ := procAsyncKey.Call(uintptr(vk)); int16(r) < 0 {
			s.Win |= 1 << i
		}
	}
	s.Fg = foregroundElevation()
	return s
}

// Raw Input: a hidden window of our own asks for keyboard input with RIDEV_INPUTSINK, so it is told of
// every key even when it is not in the foreground. Only modifier keys are kept. hDevice is the handle of
// the device that produced the input; it is zero when no device did (see the RAWINPUTHEADER docs: they
// do not say what SendInput gives, so "no-device" is a hypothesis for injected input, not a fact).
var (
	rawRec     atomic.Pointer[Recorder] // the recorder the window procedure feeds; one callback serves every Start
	rawProcCB  uintptr
	rawProcOne sync.Once
)

func rawWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	if msg == 0x00FF { // WM_INPUT
		if rc := rawRec.Load(); rc != nil {
			rawInput(rc, wp, lp)
		}
	}
	r, _, _ := procDefWindowProc.Call(hwnd, msg, wp, lp) // also the cleanup WM_INPUT requires
	return r
}

func startRaw(rc *Recorder) (func(), error) {
	type res struct {
		tid uint32
		err error
	}
	rawProcOne.Do(func() { rawProcCB = syscall.NewCallback(rawWndProc) })
	rawRec.Store(rc)
	ready := make(chan res, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		hinst, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
		name, _ := windows.UTF16PtrFromString("supcuDiagRawInput")
		wc := struct {
			size, style         uint32
			proc                uintptr
			clsExtra, wndExtra  int32
			inst, icon, cur, bg uintptr
			menu, class         *uint16
			iconSm              uintptr
		}{proc: rawProcCB, inst: hinst, class: name}
		wc.size = uint32(unsafe.Sizeof(wc))
		if a, _, e := procRegisterClass.Call(uintptr(unsafe.Pointer(&wc))); a == 0 && e != syscall.Errno(1410) { // already registered is fine
			ready <- res{err: e}
			return
		}
		defer procUnregisterClass.Call(uintptr(unsafe.Pointer(name)), hinst)
		hwnd, _, e := procCreateWindow.Call(0, uintptr(unsafe.Pointer(name)), 0, 0x80000000, 0, 0, 0, 0, 0, 0, hinst, 0) // WS_POPUP, never shown
		if hwnd == 0 {
			ready <- res{err: e}
			return
		}
		defer procDestroyWindow.Call(hwnd)
		dev := struct {
			page, usage uint16
			flags       uint32
			target      uintptr
		}{1, 6, 0x100, hwnd} // keyboard, RIDEV_INPUTSINK
		if r, _, e := procRegisterRaw.Call(uintptr(unsafe.Pointer(&dev)), 1, unsafe.Sizeof(dev)); r == 0 {
			ready <- res{err: e}
			return
		}
		ready <- res{tid: windows.GetCurrentThreadId()}
		var msg [48]byte
		for {
			r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			procDispatchMessage.Call(uintptr(unsafe.Pointer(&msg[0]))) // WM_INPUT reaches rawWndProc here
		}
		dev.flags, dev.target = 1, 0 // RIDEV_REMOVE
		procRegisterRaw.Call(uintptr(unsafe.Pointer(&dev)), 1, unsafe.Sizeof(dev))
	}()
	r := <-ready
	if r.err != nil {
		<-done
		rawRec.Store(nil)
		return nil, r.err
	}
	return func() {
		defer rawRec.Store(nil)
		if ok, _, _ := procPostThreadMessage.Call(uintptr(r.tid), 0x0012, 0, 0); ok == 0 { // WM_QUIT
			return // the thread cannot be told to end; do not wait for it
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}, nil
}

func rawInput(rc *Recorder, wp, lp uintptr) {
	var buf [64]byte
	size := uint32(len(buf))
	n, _, _ := procGetRawInputData.Call(lp, 0x10000003, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 24)
	if int32(n) <= 0 || *(*uint32)(unsafe.Pointer(&buf[0])) != 1 { // RIM_TYPEKEYBOARD
		return
	}
	hdev := *(*uintptr)(unsafe.Pointer(&buf[8]))
	make_ := *(*uint16)(unsafe.Pointer(&buf[24]))
	flags := *(*uint16)(unsafe.Pointer(&buf[26]))
	vkey := *(*uint16)(unsafe.Pointer(&buf[30]))
	extra := *(*uint32)(unsafe.Pointer(&buf[36]))
	if !IsModifier(vkey) || make_ == 0xFF {
		return // anything but a modifier is dropped here, before it can be recorded
	}
	switch vkey {
	case 0x10:
		vkey = 0xA0
		if make_ == 0x36 {
			vkey = 0xA1
		}
	case 0x11:
		vkey = 0xA2
		if flags&2 != 0 {
			vkey = 0xA3
		}
	case 0x12:
		vkey = 0xA4
		if flags&2 != 0 {
			vkey = 0xA5
		}
	}
	rc.put(Entry{Kind: KRaw, Src: SrcRaw, VK: vkey, Scan: make_, Flags: uint32(flags), Up: flags&1 != 0,
		Held: hdev != 0, Known: wp&0xFF == 1, Class: classOf(uintptr(extra))})
}
