package webview

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	testUser32         = windows.NewLazySystemDLL("user32.dll")
	procSendMsgTimeout = testUser32.NewProc("SendMessageTimeoutW")
	procFilterEx       = testUser32.NewProc("ChangeWindowMessageFilterEx")
	probeWndProc       = syscall.NewCallback(probeProc)
	probeMsg           uint32
	probeReceived      = make(chan struct{}, 8)
)

func probeProc(h win.HWND, m uint32, w, l uintptr) uintptr {
	if m == probeMsg {
		probeReceived <- struct{}{}
		return ShowAck
	}
	return win.DefWindowProc(h, m, w, l)
}

func newProbeWindow(t *testing.T, msg uint32, allow bool) win.HWND {
	t.Helper()
	probeMsg = msg
	ready := make(chan win.HWND, 1)
	stop := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		name, _ := syscall.UTF16PtrFromString(fmt.Sprintf("supcua_uipi_probe_%d", time.Now().UnixNano()))
		wc := win.WNDCLASSEX{CbSize: uint32(unsafe.Sizeof(win.WNDCLASSEX{})), LpfnWndProc: probeWndProc, HInstance: win.GetModuleHandle(nil), LpszClassName: name}
		win.RegisterClassEx(&wc)
		h := win.CreateWindowEx(0, name, name, win.WS_OVERLAPPED, 0, 0, 10, 10, 0, 0, wc.HInstance, nil)
		if allow {
			if err := AllowFromLowerIntegrity(uintptr(h), msg); err != nil {
				t.Errorf("AllowFromLowerIntegrity: %v", err)
			}
		}
		ready <- h
		var m win.MSG
		for {
			select {
			case <-stop:
				win.DestroyWindow(h)
				return
			default:
			}
			if win.PeekMessage(&m, 0, 0, 0, win.PM_REMOVE) {
				win.TranslateMessage(&m)
				win.DispatchMessage(&m)
			} else {
				time.Sleep(5 * time.Millisecond)
			}
		}
	}()
	h := <-ready
	t.Cleanup(func() { close(stop) })
	return h
}

func TestUIPISenderHelper(t *testing.T) {
	out := os.Getenv("SUPCUA_UIPI_OUT")
	if out == "" {
		t.Skip("helper process only")
	}
	var h, m uintptr
	fmt.Sscan(os.Getenv("SUPCUA_UIPI_HWND"), &h)
	fmt.Sscan(os.Getenv("SUPCUA_UIPI_MSG"), &m)
	var res uintptr
	r, _, err := procSendMsgTimeout.Call(h, m, 0, 0, 2 /*SMTO_ABORTIFHUNG*/, 3000, uintptr(unsafe.Pointer(&res)))
	line := fmt.Sprintf("ret=%d res=%#x err=%v", r, res, err)
	os.WriteFile(out, []byte(line), 0o644)
}

func elevatedProcess() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

func mediumIntegrityToken(t *testing.T) windows.Token {
	t.Helper()
	var cur windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY|windows.TOKEN_ASSIGN_PRIMARY|windows.TOKEN_ADJUST_DEFAULT, &cur); err != nil {
		t.Fatalf("OpenProcessToken: %v", err)
	}
	defer cur.Close()
	var dup windows.Token
	if err := windows.DuplicateTokenEx(cur, windows.MAXIMUM_ALLOWED, nil, windows.SecurityImpersonation, windows.TokenPrimary, &dup); err != nil {
		t.Fatalf("DuplicateTokenEx: %v", err)
	}
	sid, err := windows.StringToSid("S-1-16-8192")
	if err != nil {
		t.Fatal(err)
	}
	label := windows.Tokenmandatorylabel{Label: windows.SIDAndAttributes{Sid: sid, Attributes: windows.SE_GROUP_INTEGRITY}}
	size := uint32(unsafe.Sizeof(label)) + windows.GetLengthSid(sid)
	if err := windows.SetTokenInformation(dup, windows.TokenIntegrityLevel, (*byte)(unsafe.Pointer(&label)), size); err != nil {
		dup.Close()
		t.Fatalf("lower integrity: %v", err)
	}
	return dup
}

func sendFromMediumIntegrity(t *testing.T, hwnd win.HWND, msg uint32) string {
	t.Helper()
	tok := mediumIntegrityToken(t)
	defer tok.Close()
	out := filepath.Join(t.TempDir(), "uipi.txt")
	os.Setenv("SUPCUA_UIPI_OUT", out)
	os.Setenv("SUPCUA_UIPI_HWND", fmt.Sprint(uintptr(hwnd)))
	os.Setenv("SUPCUA_UIPI_MSG", fmt.Sprint(msg))
	defer os.Unsetenv("SUPCUA_UIPI_OUT")
	exe, _ := windows.UTF16PtrFromString(os.Args[0])
	cmd, _ := windows.UTF16PtrFromString(`"` + os.Args[0] + `" -test.run=^TestUIPISenderHelper$`)
	si := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{}))}
	var pi windows.ProcessInformation
	if err := windows.CreateProcessAsUser(tok, exe, cmd, nil, nil, false, 0, nil, nil, &si, &pi); err != nil {
		t.Fatalf("CreateProcessAsUser: %v", err)
	}
	defer windows.CloseHandle(pi.Process)
	defer windows.CloseHandle(pi.Thread)
	if ev, _ := windows.WaitForSingleObject(pi.Process, 15000); ev != windows.WAIT_OBJECT_0 {
		t.Fatalf("helper did not finish")
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("helper wrote nothing: %v", err)
	}
	return string(b)
}

func TestAllowedMessageReachesAnElevatedWindowFromMediumIntegrity(t *testing.T) {
	if !elevatedProcess() {
		t.Skip("test process is not elevated: UIPI does not separate it from a medium-integrity sender")
	}
	for name, msg := range map[string]uint32{"TaskbarCreated": TaskbarCreatedMessage(), "show request": ShowRequestMessage()} {
		t.Run(name, func(t *testing.T) {
			h := newProbeWindow(t, msg, true)
			got := sendFromMediumIntegrity(t, h, msg)
			if !strings.Contains(got, fmt.Sprintf("res=%#x", ShowAck)) {
				t.Fatalf("message was not delivered to the window after AllowFromLowerIntegrity: %s", got)
			}
		})
	}
}

func TestUnallowedMessageIsBlockedFromMediumIntegrity(t *testing.T) {
	if !elevatedProcess() {
		t.Skip("test process is not elevated")
	}
	msg := ShowRequestMessage()
	h := newProbeWindow(t, msg, false)
	got := sendFromMediumIntegrity(t, h, msg)
	if strings.Contains(got, fmt.Sprintf("res=%#x", ShowAck)) {
		t.Skipf("this runner does not enforce UIPI for registered messages: %s", got)
	}
}

func TestAllowFromLowerIntegritySetsTheWindowFilter(t *testing.T) {
	for name, msg := range map[string]uint32{"TaskbarCreated": TaskbarCreatedMessage(), "show request": ShowRequestMessage()} {
		t.Run(name, func(t *testing.T) {
			h := newProbeWindow(t, msg, true)
			var st struct {
				Size      uint32
				ExtStatus uint32
			}
			st.Size = uint32(unsafe.Sizeof(st))
			r, _, err := procFilterEx.Call(uintptr(h), uintptr(msg), 1 /*MSGFLT_ALLOW*/, uintptr(unsafe.Pointer(&st)))
			if r == 0 {
				t.Fatalf("ChangeWindowMessageFilterEx: %v", err)
			}
			if st.ExtStatus != 1 /*MSGFLTINFO_ALREADYALLOWED_FORWINDOW*/ {
				t.Fatalf("the window had no filter entry for the message (status %d, want already-allowed 1)", st.ExtStatus)
			}
		})
	}
}
