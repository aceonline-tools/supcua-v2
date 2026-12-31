package webview

import (
	"log"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

// ShowAck is the only answer that means the first instance really brought a window forward.
const ShowAck uintptr = 0x53555043

const (
	hostClassNameText  = "supcua_webview_host"
	showRequestTimeout = 2000
	msgFltAllow        = 1
	smtoAbortIfHung    = 2
)

var (
	procChangeFilterEx  = user32.NewProc("ChangeWindowMessageFilterEx")
	procSendTimeout     = user32.NewProc("SendMessageTimeoutW")
	procAllowForeground = user32.NewProc("AllowSetForegroundWindow")

	taskbarCreatedMsg = registerMessage("TaskbarCreated")
	showRequestMsg    = registerMessage("supcua-v2-show-main")
)

func registerMessage(name string) uint32 {
	p, _ := syscall.UTF16PtrFromString(name)
	return win.RegisterWindowMessage(p)
}

func TaskbarCreatedMessage() uint32 { return taskbarCreatedMsg }

func ShowRequestMessage() uint32 { return showRequestMsg }

// AllowFromLowerIntegrity lets msg reach hwnd from a process of lower integrity (an elevated
// app otherwise never hears the unelevated Explorer or a second launch).
func AllowFromLowerIntegrity(hwnd uintptr, msg uint32) error {
	r, _, err := procChangeFilterEx.Call(hwnd, uintptr(msg), msgFltAllow, 0)
	if r == 0 {
		return err
	}
	return nil
}

func (u *UI) allowIncoming(hwnd uintptr) {
	for _, m := range []uint32{taskbarCreatedMsg, showRequestMsg} {
		if err := AllowFromLowerIntegrity(hwnd, m); err != nil {
			log.Printf("webview: message filter for %#x: %v", m, err)
		}
	}
}

// answerShowRequest runs on the UI thread for a second launch. It shows the window exactly as
// the tray does (an open editor comes forward instead of the hidden main window) and answers
// ShowAck only when something is visible; an exiting instance answers 0.
func (u *UI) answerShowRequest() uintptr {
	if u.cfg.CanShow != nil && !u.cfg.CanShow() {
		log.Printf("second launch: not showing, this instance is exiting")
		return 0
	}
	u.Show()
	ok := u.Window.Visible() || (u.editor != nil && u.editor.hwnd != 0 && win.IsWindowVisible(u.editor.hwnd))
	log.Printf("second launch: asked to show the window, visible=%v", ok)
	if ok {
		return ShowAck
	}
	return 0
}

// SignalFirstInstance asks every supcua window of another process to show itself. True only
// when one of them acknowledged that it really did.
func SignalFirstInstance() bool {
	var found []win.HWND
	cb := syscall.NewCallback(func(h win.HWND, _ uintptr) uintptr {
		var buf [64]uint16
		n, _ := win.GetClassName(h, &buf[0], len(buf))
		if n > 0 && syscall.UTF16ToString(buf[:n]) == hostClassNameText {
			found = append(found, h)
		}
		return 1
	})
	windows.EnumWindows(cb, nil)
	for _, h := range found {
		var pid uint32
		win.GetWindowThreadProcessId(h, &pid)
		procAllowForeground.Call(uintptr(pid))
		var res uintptr
		r, _, _ := procSendTimeout.Call(uintptr(h), uintptr(showRequestMsg), 0, 0, smtoAbortIfHung, showRequestTimeout, uintptr(unsafe.Pointer(&res)))
		if r != 0 && res == ShowAck {
			return true
		}
	}
	return false
}
