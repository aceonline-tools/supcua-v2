//go:build windows

package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"

	"github.com/yanmad27/supcua-v2/winlist"
)

const pickerShotsEnv = "SUPCUA_PICKER_SHOTS"

const helperExe = "supcua-picker-helper.exe"
const pickerHelperFlag = "-selftest-picker-helper"

// RunProcessPickerHelper is dispatched only by main's explicit production-selftest entry point.
// The renamed fixture never initializes licensing, WebView2, hotkeys or the single-instance mutex.
func RunProcessPickerHelper(title string) int {
	if title == "" || !strings.EqualFold(filepath.Base(os.Args[0]), helperExe) {
		fmt.Fprintln(os.Stderr, "picker helper requires the renamed fixture executable and a unique title")
		return 1
	}
	return runPickerWindow(title)
}

var pickerWindowCallbackOnce sync.Once
var pickerWindowCallback uintptr

func runPickerWindow(title string) int {
	runtime.LockOSThread()
	started := time.Now()
	fmt.Fprintln(os.Stdout, "Win32 helper started")
	class, _ := syscall.UTF16PtrFromString("supcua_picker_fixture")
	text, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	instance := win.GetModuleHandle(nil)
	pickerWindowCallbackOnce.Do(func() {
		pickerWindowCallback = syscall.NewCallback(func(hwnd win.HWND, msg uint32, wp, lp uintptr) uintptr {
			if msg == win.WM_DESTROY {
				win.PostQuitMessage(0)
				return 0
			}
			return win.DefWindowProc(hwnd, msg, wp, lp)
		})
	})
	wc := win.WNDCLASSEX{CbSize: uint32(unsafe.Sizeof(win.WNDCLASSEX{})), LpfnWndProc: pickerWindowCallback, HInstance: instance, LpszClassName: class, HbrBackground: win.HBRUSH(win.COLOR_WINDOW + 1)}
	if win.RegisterClassEx(&wc) == 0 {
		fmt.Fprintln(os.Stderr, "RegisterClassEx failed")
		return 1
	}
	hwnd := win.CreateWindowEx(0, class, text, win.WS_OVERLAPPEDWINDOW, win.CW_USEDEFAULT, win.CW_USEDEFAULT, 420, 160, 0, 0, instance, nil)
	if hwnd == 0 {
		fmt.Fprintln(os.Stderr, "CreateWindowEx failed")
		return 1
	}
	win.ShowWindow(hwnd, win.SW_SHOW)
	win.UpdateWindow(hwnd)
	fmt.Fprintf(os.Stdout, "Win32 window shown at %dms\n", time.Since(started).Milliseconds())
	var message win.MSG
	for {
		n := win.GetMessage(&message, 0, 0, 0)
		if n == 0 {
			return 0
		}
		if n < 0 {
			fmt.Fprintln(os.Stderr, "GetMessage failed")
			return 1
		}
		win.TranslateMessage(&message)
		win.DispatchMessage(&message)
	}
}

var procGetWindowTextW = syscall.NewLazyDLL("user32.dll").NewProc("GetWindowTextW")

// Helper output can arrive while the readiness deadline is running. Bound it and synchronize
// snapshots so a failed startup reports its last milestone instead of silently timing out.
type helperOutput struct {
	mu   sync.Mutex
	text []byte
}

func (o *helperOutput) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	const limit = 16 * 1024
	if n := min(len(p), limit-len(o.text)); n > 0 {
		o.text = append(o.text, p[:n]...)
	}
	return len(p), nil
}
func (o *helperOutput) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return string(o.text)
}

type windowHelper struct {
	cmd            *exec.Cmd
	stdout, stderr helperOutput
	done           chan struct{}
	waitErr        error // read only after done is closed
	started        time.Time
	dir            string
}

func (h *windowHelper) exited() bool {
	select {
	case <-h.done:
		return true
	default:
		return false
	}
}
func (h *windowHelper) diagnostics() string {
	status := "running"
	if h.exited() {
		status = fmt.Sprintf("exited code=%d err=%v", h.cmd.ProcessState.ExitCode(), h.waitErr)
	}
	return fmt.Sprintf("pid=%d elapsed_ms=%d status=%s stdout=%q stderr=%q", h.cmd.Process.Pid, time.Since(h.started).Milliseconds(), status, h.stdout.String(), h.stderr.String())
}

func startWindowHelper(title string) (*windowHelper, error) {
	// A renamed copy is a separate process with a distinct executable basename, so the picker's
	// self-exclusion cannot hide it. Plain Win32 avoids PowerShell and cold WinForms assembly load.
	h := &windowHelper{done: make(chan struct{}), started: time.Now()}
	source, err := os.Executable()
	if err != nil {
		return nil, err
	}
	h.dir, err = os.MkdirTemp("", "supcua-picker-helper-")
	if err != nil {
		return nil, err
	}
	target := filepath.Join(h.dir, helperExe)
	if err = copyPickerExecutable(source, target); err != nil {
		os.RemoveAll(h.dir)
		return nil, err
	}
	h.cmd = exec.Command(target, "-selftest-production", pickerHelperFlag, title)
	h.cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	h.cmd.Stdout, h.cmd.Stderr = &h.stdout, &h.stderr
	if err := h.cmd.Start(); err != nil {
		os.RemoveAll(h.dir)
		return nil, err
	}
	go func() { h.waitErr = h.cmd.Wait(); close(h.done) }()
	return h, nil
}

func copyPickerExecutable(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func findWindowByTitle(title string) win.HWND {
	p, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return 0
	}
	return win.FindWindow(nil, p)
}

func foregroundTitle() string {
	h := win.GetForegroundWindow()
	buf := make([]uint16, 256)
	n, _, _ := procGetWindowTextW.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

// activate brings hwnd to the foreground and reports whether GetForegroundWindow confirms it.
func activate(hwnd win.HWND) bool {
	for attempt := 0; attempt < 3; attempt++ {
		win.ShowWindow(hwnd, win.SW_RESTORE)
		if win.SetForegroundWindow(hwnd) && win.GetForegroundWindow() == hwnd {
			return true
		}
		fg := win.GetForegroundWindow()
		var fgPid uint32
		fgThread := win.GetWindowThreadProcessId(fg, &fgPid)
		self := int32(win.GetCurrentThreadId())
		if fgThread != 0 && win.AttachThreadInput(self, int32(fgThread), true) {
			win.SetForegroundWindow(hwnd)
			win.AttachThreadInput(self, int32(fgThread), false)
		}
		if waitFor(time.Second, func() bool { return win.GetForegroundWindow() == hwnd }) {
			return true
		}
	}
	return false
}

// processPickerSuite proves the Settings process picker end to end under the production policy:
// a helper process with a unique window title is listed, picked through the real UI, saved, and
// then auto-active follows its real foreground state.
func (s *SelfTest) processPickerSuite(h ProductionHooks, step func(string, bool, string) bool) {
	name := func(n string) string { return "process picker: " + n }
	title := fmt.Sprintf("supcua-picker-%d", time.Now().UnixNano())
	helper, err := startWindowHelper(title)
	if err != nil {
		step(name("start helper process"), false, err.Error())
		return
	}
	windowMS := int64(-1)
	defer func() {
		beforeCleanup := helper.diagnostics()
		killed := false
		if !helper.exited() {
			killed = helper.cmd.Process.Kill() == nil
		}
		<-helper.done
		defer os.RemoveAll(helper.dir)
		step(name("helper startup diagnostics"), true, fmt.Sprintf("window_creation_ms=%d terminated_by_test=%v before_cleanup={%s} final={%s}", windowMS, killed, beforeCleanup, helper.diagnostics()))
	}()
	var helperWnd win.HWND
	ready := waitFor(20*time.Second, func() bool {
		helperWnd = findWindowByTitle(title)
		if helperWnd != 0 {
			windowMS = time.Since(helper.started).Milliseconds()
			return true
		}
		return helper.exited() // fail early with the actual exit code/output instead of waiting 20s
	}) && helperWnd != 0
	if !step(name("helper window with a unique title appears"), ready, fmt.Sprintf("title=%s window_creation_ms=%d %s", title, windowMS, helper.diagnostics())) {
		return
	}

	// The window can exist before it is shown and uncloaked: poll until it is enumerated, and only
	// then take the foreground back (a late-shown helper would otherwise steal it).
	var direct winlist.Result
	var elapsed time.Duration
	found := false
	waitFor(10*time.Second, func() bool {
		t0 := time.Now()
		direct = winlist.List(winlist.SystemSource{}, winlist.Self(), winlist.Budget, nil)
		elapsed = time.Since(t0)
		found = false
		for _, r := range direct.Rows {
			found = found || (strings.EqualFold(r.Exe, helperExe) && r.Title == title)
		}
		return found
	})
	step(name("enumeration finds the helper (exe basename + title) within 250 ms"), found && elapsed <= winlist.Budget && !direct.Truncated,
		fmt.Sprintf("enumeration_ms=%d rows=%d truncated=%v", elapsed.Milliseconds(), len(direct.Rows), direct.Truncated))
	time.Sleep(500 * time.Millisecond)

	mainWnd := win.HWND(s.UI.HWND())
	if !step(name("main window is the foreground window before picking (GetForegroundWindow)"), activate(mainWnd), "foreground="+foregroundTitle()) {
		return
	}

	t1 := time.Now()
	for i := 0; i < 5000; i++ {
		winlist.List(winlist.SystemSource{}, winlist.Self(), winlist.Budget, nil)
	}
	step(name("5000 repeated enumerations succeed (no callback exhaustion)"), true, fmt.Sprintf("total_ms=%d", time.Since(t1).Milliseconds()))

	str := func(tag, expr string, d time.Duration) string {
		r, err := s.drive(tag, expr, d)
		var out string
		if err != nil || json.Unmarshal(r.V, &out) != nil {
			return "ERR:" + fmt.Sprint(err)
		}
		return out
	}
	gotoPage := func(label string) string {
		return str("pp-nav", `(function(){var b=document.querySelector('button[data-testid="nav-`+strings.ToLower(label)+`"]');if(!b)return "nonav";b.click();return "ok"})()`, 5*time.Second)
	}
	savedName := func() string {
		return str("pp-saved", `(async function(){return (await __st.call('settings.get')).auto_active_process_name})()`, 5*time.Second)
	}
	fieldValue := func() string {
		return str("pp-field", `(async function(){for(var i=0;i<30;i++){var f=document.querySelector('input[data-testid="game-process-name"]');if(f)return f.value;await __st.sleep(100)}return "nofield"})()`, 8*time.Second)
	}
	if r := gotoPage("Settings"); r != "ok" {
		step(name("open Settings"), false, r)
		return
	}
	q := fmt.Sprintf("%q", title)
	listed := str("pp-open", `(async function(){var b=document.querySelector('button[data-testid="pick-process"]');if(!b)return "nobutton";b.click();
var f=null;for(var i=0;i<30&&!f;i++){f=document.querySelector('input[data-testid="filter-processes"]');await __st.sleep(50)}
if(!f)return "nofilter";f.value=`+q+`;f.dispatchEvent(new Event('input',{bubbles:true}));
for(var j=0;j<60;j++){var rows=[].slice.call(document.querySelectorAll('.picker-row'));
if(rows.some(function(r){return r.querySelector('.picker-title').textContent===`+q+`}))return "listed";await __st.sleep(100)}
return "norow:"+document.querySelector('.picker-body').textContent})()`, 15*time.Second)
	if !step(name("picker opened through the UI lists the helper row"), listed == "listed", listed) {
		return
	}
	if dir := os.Getenv(pickerShotsEnv); dir != "" {
		time.Sleep(300 * time.Millisecond)
		var rc win.RECT
		var pt win.POINT
		win.GetClientRect(win.HWND(s.UI.HWND()), &rc)
		win.ClientToScreen(win.HWND(s.UI.HWND()), &pt)
		_ = os.MkdirAll(dir, 0o755)
		if px, err := captureScreen(int(pt.X), int(pt.Y), int(rc.Right-rc.Left), int(rc.Bottom-rc.Top)); err == nil {
			savePNG(filepath.Join(dir, "picker-open.png"), px, int(rc.Right-rc.Left), int(rc.Bottom-rc.Top), 1)
		}
	}
	openRes := str("pp-pick", `(function(){var row=[].slice.call(document.querySelectorAll('.picker-row')).filter(function(r){return r.querySelector('.picker-title').textContent===`+q+`})[0];
if(!row)return "norow";var exe=row.querySelector('.picker-exe').textContent;row.click();return "picked:"+exe})()`, 5*time.Second)
	exe, picked := strings.CutPrefix(openRes, "picked:")
	if !step(name("the helper row is picked in the UI"), picked && strings.EqualFold(exe, helperExe), openRes) {
		return
	}
	saved := ""
	waitFor(5*time.Second, func() bool { saved = savedName(); return strings.EqualFold(saved, helperExe) })
	step(name("saved auto_active_process_name is the exe basename"), strings.EqualFold(saved, helperExe) && !strings.ContainsAny(saved, `/\`), "saved="+saved)

	gotoPage("Scripts")
	time.Sleep(200 * time.Millisecond)
	gotoPage("Settings")
	field := fieldValue()
	step(name("saved basename shown after reopening Settings"), strings.EqualFold(field, helperExe) && strings.EqualFold(savedName(), helperExe), "field="+field)

	rt := str("pp-rtt", `(async function(){var t=performance.now();var r=await __st.call('processes.list');return JSON.stringify({ms:Math.round(performance.now()-t),rows:r.rows.length,truncated:r.truncated,keys:Object.keys(r.rows[0]||{}).join(",")})})()`, 5*time.Second)
	step(name("processes.list RPC round trip returns names and titles only"), strings.Contains(rt, `\"keys\":\"exe,title\"`) || strings.Contains(rt, `"keys":"exe,title"`), "rpc="+rt)

	// The hotkey-off steps before this suite left a manual-off override (a user OFF). Clear it with a
	// user ON, then restart the watcher so its start-time observation (main window in the foreground,
	// not the picked process) turns global active off the auto way, exactly as before the override existed.
	str("pp-user-on", `(async function(){await __st.call('app.setGlobalActive',{active:true});await __st.call('settings.update',{patch:{auto_active_enabled:false}});await __st.call('settings.update',{patch:{auto_active_enabled:true}});return "ok"})()`, 10*time.Second)
	if !step(name("global active is off while another process holds the foreground"), waitFor(4*time.Second, func() bool { return !h.GlobalActive() }), "") {
		return
	}
	if !step(name("helper window is the foreground window (GetForegroundWindow)"), activate(helperWnd), "foreground="+foregroundTitle()) {
		return
	}
	step(name("auto-active turns on while the picked process is in the foreground"), waitFor(6*time.Second, h.GlobalActive), "")
	if !step(name("main window regains the foreground (GetForegroundWindow)"), activate(mainWnd), "foreground="+foregroundTitle()) {
		return
	}
	step(name("auto-active turns off when the foreground leaves"), waitFor(6*time.Second, func() bool { return !h.GlobalActive() }), "")
}
