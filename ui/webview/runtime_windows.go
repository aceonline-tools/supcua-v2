package webview

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"

	"github.com/yanmad27/supcua-v2/locale"
)

const (
	// RuntimeInstallerURL is the Evergreen bootstrapper download link.
	RuntimeInstallerURL = "https://go.microsoft.com/fwlink/p/?LinkId=2124703"
	runtimeFolderEnv    = "WEBVIEW2_BROWSER_EXECUTABLE_FOLDER"
)

// ErrRuntimeMissing is returned by CheckRuntime when no WebView2 runtime is installed.
var ErrRuntimeMissing = errors.New("WebView2 runtime is not installed")

// CheckRuntime returns the installed Evergreen runtime version, ErrRuntimeMissing when it
// is absent, or the loader error. WEBVIEW2_BROWSER_EXECUTABLE_FOLDER is honoured: a folder
// without msedgewebview2.exe counts as missing (also the test seam for -selftest-noruntime).
func CheckRuntime() (string, error) {
	if dir := os.Getenv(runtimeFolderEnv); dir != "" {
		if _, err := os.Stat(filepath.Join(dir, "msedgewebview2.exe")); err != nil {
			return "", ErrRuntimeMissing
		}
	}
	v, err := webviewloader.GetInstalledVersion()
	if err != nil {
		return "", fmt.Errorf("WebView2 detection: %w", err)
	}
	if v == "" {
		return "", ErrRuntimeMissing
	}
	return v, nil
}

// RuntimeMissingText is the user-facing message (kept free of Go error text).
func RuntimeMissingText() string {
	return locale.T("native.runtimeMissing", locale.Params{"url": RuntimeInstallerURL})
}

// StartupFailureText explains a runtime that is present but did not start.
func StartupFailureText() string {
	return locale.T("native.startupFailed", locale.Params{"url": RuntimeInstallerURL})
}

// ShowRuntimeMissing shows the native MessageBox (Yes opens the installer link). It is
// the only place the pump is intentionally blocked: call it before any window exists.
func ShowRuntimeMissing() {
	showInstallerBox(locale.T("native.runtimeMissingTitle"), RuntimeMissingText())
}

// ShowStartupFailure is the same box for a runtime that failed or timed out.
func ShowStartupFailure() {
	showInstallerBox(locale.T("native.startupFailedTitle"), StartupFailureText())
}

// ShowLoadTimeout tells the user the window never rendered the app, with where to look. It
// blocks until dismissed (modal MessageBox); call it off the UI thread.
func ShowLoadTimeout(logPath, stage string) {
	lang := locale.Current()
	title, _ := windows.UTF16PtrFromString(locale.TL(lang, "native.loadTimeoutTitle"))
	// Retain the exact UTF-16 buffer used by MessageBox even if the language changes.
	loadTimeoutTitle.Store(title)
	t, _ := windows.UTF16PtrFromString(locale.TL(lang, "native.loadTimeout", locale.Params{"stage": stage, "logPath": logPath}))
	windows.MessageBox(0, t, title, windows.MB_OK|windows.MB_ICONWARNING|windows.MB_TOPMOST)
}

var loadTimeoutTitle atomic.Pointer[uint16]

var (
	procFindWindowEx       = user32.NewProc("FindWindowExW")
	procGetWindowThreadPID = user32.NewProc("GetWindowThreadProcessId")
)

// Function seams preserve native behaviour while making the exact lookup title testable.
var findLoadWindow = func(prev uintptr, class, title *uint16) uintptr {
	hwnd, _, _ := procFindWindowEx.Call(0, prev, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)))
	return hwnd
}
var loadWindowPID = func(hwnd uintptr) uint32 {
	var pid uint32
	procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}
var closeLoadWindow = func(hwnd uintptr) { procPostMessage.Call(hwnd, 0x0010, 0, 0) }

// closeOurLoadBoxes posts WM_CLOSE to every top-level #32770 dialog of THIS process with the
// load-timeout title. It walks the windows with FindWindowEx (no callback: the process's
// NewCallback count is a self-test invariant).
func closeOurLoadBoxes() {
	title := loadTimeoutTitle.Load()
	if title == nil {
		return
	}
	class, _ := windows.UTF16PtrFromString("#32770")
	var prev uintptr
	for i := 0; i < 16; i++ {
		hwnd := findLoadWindow(prev, class, title)
		if hwnd == 0 {
			return
		}
		if loadWindowPID(hwnd) == windows.GetCurrentProcessId() {
			closeLoadWindow(hwnd)
		}
		prev = hwnd
	}
}

// DismissLoadTimeout closes the ShowLoadTimeout box of this process if it is open (the page
// mounted after all). It keeps looking for up to 2 s, so a box created just after the mount
// (the deadline raced it) is still closed. Blocking and bounded: call it from a goroutine.
func DismissLoadTimeout() {
	deadline := time.Now().Add(2 * time.Second)
	for {
		closeOurLoadBoxes()
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func showInstallerBox(title, text string) {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString(title)
	ret, err := windows.MessageBox(0, t, c, windows.MB_YESNO|windows.MB_ICONERROR|windows.MB_TOPMOST)
	if err == nil && ret == 6 { // 6 = IDYES
		verb, _ := windows.UTF16PtrFromString("open")
		url, _ := windows.UTF16PtrFromString(RuntimeInstallerURL)
		_ = windows.ShellExecute(0, verb, url, nil, nil, windows.SW_SHOWNORMAL)
	}
}

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	kernel32          = windows.NewLazySystemDLL("kernel32.dll")
	procPostMessage   = user32.NewProc("PostMessageW")
	procGuiResources  = user32.NewProc("GetGuiResources")
	procHandleCount   = kernel32.NewProc("GetProcessHandleCount")
	procAttachConsole = kernel32.NewProc("AttachConsole")
)

// Resources is a GDI/USER/handle sample for leak checks.
type Resources struct {
	GDI     uint32 `json:"gdi"`
	User    uint32 `json:"user"`
	Handles uint32 `json:"handles"`
	Threads uint32 `json:"threads"` // OS threads of this process (attributes a handle step to thread growth)
}

// SampleResources reads GetGuiResources (GDI, USER) and GetProcessHandleCount.
func SampleResources() Resources {
	p := uintptr(windows.CurrentProcess())
	gdi, _, _ := procGuiResources.Call(p, 0)
	usr, _, _ := procGuiResources.Call(p, 1)
	var h uint32
	procHandleCount.Call(p, uintptr(unsafe.Pointer(&h)))
	return Resources{GDI: uint32(gdi), User: uint32(usr), Handles: h, Threads: processThreads()}
}

// AttachParentConsole lets a GUI-subsystem exe print to its parent's console (self-test).
func AttachParentConsole() { procAttachConsole.Call(^uintptr(0)) }

// processThreads counts this process's OS threads (Toolhelp snapshot); 0 when unavailable.
func processThreads() uint32 {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(snap)
	pid := windows.GetCurrentProcessId()
	var te windows.ThreadEntry32
	te.Size = uint32(unsafe.Sizeof(te))
	n := uint32(0)
	for err = windows.Thread32First(snap, &te); err == nil; err = windows.Thread32Next(snap, &te) {
		if te.OwnerProcessID == pid {
			n++
		}
	}
	return n
}
