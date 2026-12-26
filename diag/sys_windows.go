//go:build windows

package diag

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procAsyncKey        = lazyProc("GetAsyncKeyState")
	procForeground      = lazyProc("GetForegroundWindow")
	procWindowThreadPID = lazyProc("GetWindowThreadProcessId")
)

// lazyProc is nil in a normal build, so those builds carry none of these names.
func lazyProc(name string) *windows.LazyProc {
	if !Enabled {
		return nil
	}
	return windows.NewLazySystemDLL("user32.dll").NewProc(name)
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
