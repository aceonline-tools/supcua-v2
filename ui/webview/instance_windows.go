package webview

import (
	"syscall"

	"github.com/lxn/win"
)

const ShowAck uintptr = 0x53555043

func registerMessage(name string) uint32 {
	p, _ := syscall.UTF16PtrFromString(name)
	return win.RegisterWindowMessage(p)
}

func TaskbarCreatedMessage() uint32 { return registerMessage("TaskbarCreated") }

func ShowRequestMessage() uint32 { return registerMessage("supcua-v2-show-main") }

func AllowFromLowerIntegrity(hwnd uintptr, msg uint32) error { return nil }

func SignalFirstInstance() bool { return false }
