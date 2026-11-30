package webview

import (
	"github.com/yanmad27/supcua-v2/locale"
	"golang.org/x/sys/windows"
	"strings"
	"testing"
)

func TestCloseOurLoadBoxesUsesShownVietnameseTitle(t *testing.T) {
	old := locale.Current()
	defer locale.Set(old)
	find, pid, closeBox := findLoadWindow, loadWindowPID, closeLoadWindow
	defer func() {
		findLoadWindow, loadWindowPID, closeLoadWindow = find, pid, closeBox
		loadTimeoutTitle.Store(nil)
	}()
	locale.Set(locale.VI)
	shown, _ := windows.UTF16PtrFromString(locale.T("native.loadTimeoutTitle"))
	loadTimeoutTitle.Store(shown)
	locale.Set(locale.EN) // dismiss must NOT resolve the title again
	calls, closed := 0, []uintptr{}
	findLoadWindow = func(prev uintptr, class, title *uint16) uintptr {
		calls++
		if windows.UTF16PtrToString(title) != "supcua-v2 vẫn đang tải" {
			t.Error("lookup lost the shown title")
		}
		if windows.UTF16PtrToString(class) != "#32770" {
			t.Error("wrong class")
		}
		if prev == 0 {
			return 41
		}
		if prev == 41 {
			return 42
		}
		return 0
	}
	loadWindowPID = func(hwnd uintptr) uint32 {
		if hwnd == 41 {
			return windows.GetCurrentProcessId()
		}
		return windows.GetCurrentProcessId() + 1
	}
	closeLoadWindow = func(hwnd uintptr) { closed = append(closed, hwnd) }
	closeOurLoadBoxes()
	if calls != 3 || len(closed) != 1 || closed[0] != 41 {
		t.Fatalf("calls=%d closed=%v", calls, closed)
	}
}

func TestNativeTextAndBootstrapVietnamese(t *testing.T) {
	old := locale.Current()
	defer locale.Set(old)
	locale.Set(locale.VI)
	if !strings.Contains(RuntimeMissingText(), "máy này chưa cài") || !strings.Contains(StartupFailureText(), RuntimeInstallerURL) {
		t.Fatal("missing translation or URL")
	}
	w := &Window{}
	js := w.bootstrapJS()
	if !strings.Contains(js, `window.__lang="vi";`) || !strings.Contains(js, "Đang khởi động…") {
		t.Fatalf("bootstrap=%s", js)
	}
}
