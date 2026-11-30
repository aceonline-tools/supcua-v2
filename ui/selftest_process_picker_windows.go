//go:build windows

package ui

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/lxn/win"

	"github.com/yanmad27/supcua-v2/winlist"
)

const pickerShotsEnv = "SUPCUA_PICKER_SHOTS"

const helperExe = "powershell.exe"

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
	// Fail immediately on script errors and retain milestones around the potentially cold WinForms
	// assembly load. Do not change the fixture readiness deadline without evidence of the cause.
	script := "$ErrorActionPreference='Stop';$sw=[Diagnostics.Stopwatch]::StartNew();try {" +
		"[Console]::Out.WriteLine('helper script started');Add-Type -AssemblyName System.Windows.Forms;" +
		"[Console]::Out.WriteLine('WinForms loaded at '+$sw.ElapsedMilliseconds+'ms');" +
		"$f=New-Object System.Windows.Forms.Form;$f.Text='" + title +
		"';$f.StartPosition='CenterScreen';$f.Width=420;$f.Height=160;" +
		"[Console]::Out.WriteLine('form created at '+$sw.ElapsedMilliseconds+'ms');" +
		"$f.Add_Shown({[Console]::Out.WriteLine('form shown at '+$sw.ElapsedMilliseconds+'ms')});" +
		"[System.Windows.Forms.Application]::Run($f)" +
		"} catch {[Console]::Error.WriteLine($_.Exception.ToString());exit 1}"
	u := utf16.Encode([]rune(script))
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	h := &windowHelper{done: make(chan struct{}), started: time.Now()}
	h.cmd = exec.Command(helperExe, "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	h.cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	h.cmd.Stdout, h.cmd.Stderr = &h.stdout, &h.stderr
	if err := h.cmd.Start(); err != nil {
		return nil, err
	}
	go func() { h.waitErr = h.cmd.Wait(); close(h.done) }()
	return h, nil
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
		return str("pp-nav", `(function(){var b=document.querySelector('button.nav[aria-label="`+label+`"]');if(!b)return "nonav";b.click();return "ok"})()`, 5*time.Second)
	}
	savedName := func() string {
		return str("pp-saved", `(async function(){return (await __st.call('settings.get')).auto_active_process_name})()`, 5*time.Second)
	}
	fieldValue := func() string {
		return str("pp-field", `(async function(){for(var i=0;i<30;i++){var f=document.querySelector('input[aria-label="Game process name"]');if(f)return f.value;await __st.sleep(100)}return "nofield"})()`, 8*time.Second)
	}
	if r := gotoPage("Settings"); r != "ok" {
		step(name("open Settings"), false, r)
		return
	}
	q := fmt.Sprintf("%q", title)
	listed := str("pp-open", `(async function(){var b=document.querySelector('button[aria-label="Pick from running processes"]');if(!b)return "nobutton";b.click();
var f=null;for(var i=0;i<30&&!f;i++){f=document.querySelector('input[aria-label="Filter processes"]');await __st.sleep(50)}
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
