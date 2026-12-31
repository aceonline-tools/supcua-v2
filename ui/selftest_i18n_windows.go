//go:build windows

package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/win"
	"github.com/yanmad27/supcua-v2/locale"
	"github.com/yanmad27/supcua-v2/model"
	"github.com/yanmad27/supcua-v2/ui/webview"
	"golang.org/x/sys/windows"
)

// Run after existing production suites so this live switch cannot change their selectors.
func (s *SelfTest) nativeLanguageSuite(step func(string, bool, string) bool) {
	name := func(n string) string { return "native i18n: " + n }
	original := locale.Current()
	drive := func(tag, expr string) bool {
		r, err := s.drive(tag, expr, 10*time.Second)
		return err == nil && r.OK && string(r.V) == "true"
	}
	switchTo := func(lang string) bool {
		// Navigate structurally: the Settings navigation is the second main navigation button.
		expr := fmt.Sprintf(`await (async()=>{document.querySelectorAll('button.nav')[1].click();
for(var i=0;i<40;i++){var select=[...document.querySelectorAll('select')].find(s=>[...s.options].some(o=>o.value==='vi')&&[...s.options].some(o=>o.value==='en'));
if(select){select.value=%q;select.dispatchEvent(new Event('change',{bubbles:true}));break}await __st.sleep(50)}
for(var i=0;i<60;i++){var c=await __st.call('settings.get');if(c.language===%q&&document.documentElement.lang===%q)return true;await __st.sleep(50)}return false})()`, lang, lang, lang)
		return drive("i18n-switch-"+lang, expr)
	}
	// Always begin in English, including -lang vi, to exercise the selector change handler.
	if !step(name("select English"), switchTo("en"), "") {
		return
	}
	var checked bool
	s.onUI(func() { checked = s.Tray.autoAction.Checked() })
	if !step(name("Settings → Tiếng Việt; html lang and API agree"), switchTo("vi"), "") {
		return
	}
	good := true
	var detail string
	s.onUI(func() {
		for id, action := range s.Tray.actions {
			a := action.(interface{ Text() string })
			if a.Text() != locale.T(id) {
				good = false
				detail += id + "=" + a.Text() + ";"
			}
		}
		if s.Tray.dragAction.Text() != locale.T("tray.dragOff") && s.Tray.dragAction.Text() != locale.T("tray.dragOn") {
			good = false
		}
		good = good && checked == s.Tray.autoAction.Checked()
		detail += fmt.Sprintf("checked=%v tooltip=%q", s.Tray.autoAction.Checked(), s.Tray.notifyIcon.ToolTip())
	})
	step(name("all seven retained tray labels in vi; checked state unchanged"), good, detail)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(s.RecoveredDir), "config.json"))
	var cfg struct {
		Language string `json:"language"`
	}
	_ = json.Unmarshal(b, &cfg)
	step(name("config.json persists vi; Early reopens as vi"), err == nil && cfg.Language == "vi" && locale.Early(filepath.Dir(s.RecoveredDir), locale.DefaultDetector) == locale.VI, fmt.Sprintf("read=%v language=%q", err, cfg.Language))
	step(name("Segoe UI Vietnamese diacritics available in WebView2"), drive("i18n-font", `await document.fonts.ready.then(()=>document.fonts.check('12px "Segoe UI"','ệ ữ ặ Ữ Ộ'))`), "")
	s.shot("native-i18n-settings-vi", s.UI.HWND())
	s.editorTitleLanguageCheck(step)
	s.trayLanguageInteraction(step)
	s.installerLanguageBoxes(step)
	s.alreadyRunningLanguageBoxes(step)
	// A real Vietnamese timeout box must auto-close even after switching locale again.
	finished := make(chan struct{})
	go func() { defer close(finished); webview.ShowLoadTimeout("selftest.log", "i18n") }()
	title := locale.T("native.loadTimeoutTitle")
	var box win.HWND
	shown := waitFor(5*time.Second, func() bool { box = findWindowByTitle(title); return box != 0 })
	step(name("Vietnamese load-timeout dialog appears"), shown, title)
	if shown {
		s.shot("native-i18n-timeout-vi", uintptr(box))
	}
	locale.Set(locale.EN)
	go webview.DismissLoadTimeout()
	select {
	case <-finished:
		step(name("Vietnamese timeout auto-dismisses after locale changes"), true, "")
	case <-time.After(5 * time.Second):
		if box != 0 {
			win.PostMessage(box, win.WM_CLOSE, 0, 0)
		}
		step(name("Vietnamese timeout auto-dismisses after locale changes"), false, "timeout")
	}
	locale.Set(locale.VI)
	// Restore through the real Settings control so the remainder and shutdown see one locale.
	step(name("restore initial language"), switchTo(string(original)), "")
}

// Select real native menu items by their measured screen rectangles. Count the retained
// actions' Triggered events as well as their effects: a closed menu alone proves no dispatch.
func (s *SelfTest) trayLanguageInteraction(step func(string, bool, string) bool) {
	name := func(n string) string { return "native i18n: " + n }
	owner := s.UI.MainWindow().Handle()
	ids := []string{"tray.toggleActive", "tray.autoActive", "tray.autoActiveProcess", "tray.showWindow", "tray.toggleOverlay", "tray.dragOff"}
	counts := map[string]int{}
	detach := []func(){}
	s.onUI(func() {
		for _, id := range ids {
			id := id
			action := s.Tray.dragAction
			if id != "tray.dragOff" {
				action = s.Tray.actions[id].(*walk.Action)
			}
			token := action.Triggered().Attach(func() { counts[id]++ })
			detach = append(detach, func() { action.Triggered().Detach(token) })
		}
	})
	defer s.onUI(func() {
		for _, f := range detach {
			f()
		}
	})
	menuWindow := func() win.HWND {
		class := syscall.StringToUTF16Ptr("#32768")
		h := win.FindWindow(class, nil)
		var pid uint32
		win.GetWindowThreadProcessId(h, &pid)
		if h != 0 && win.IsWindowVisible(h) && pid == windows.GetCurrentProcessId() {
			return h
		}
		return 0
	}
	open := func() bool {
		return s.onUI(func() { win.SetCursorPos(300, 300); win.PostMessage(owner, win.WM_APP, 0, win.WM_CONTEXTMENU) }) &&
			waitFor(3*time.Second, func() bool { return menuWindow() != 0 })
	}
	if !open() {
		step(name("native tray menu opens for screenshot"), false, "")
		return
	}
	s.shot("native-i18n-tray-vi", uintptr(menuWindow()))
	_ = SendHotkey(model.Hotkey{Key: "escape"})
	if !waitFor(3*time.Second, func() bool { return menuWindow() == 0 }) {
		step(name("screenshot menu closes"), false, "")
		return
	}
	detail := ""
	choose := func(id string) bool {
		var before int
		want := locale.T(id)
		// A native modal menu does not drain the host's posted UI work. Snapshot the
		// dynamic label before opening it, or onUI times out with a stale fallback.
		if !s.onUI(func() {
			before = counts[id]
			if id == "tray.dragOff" {
				want = s.Tray.dragAction.Text()
			}
		}) {
			detail = "UI snapshot timed out before menu opened"
			return false
		}
		if !open() {
			detail = "menu did not open"
			return false
		}
		popup := menuWindow()
		// MN_GETHMENU returns the menu currently displayed by this popup window.
		menu := win.HMENU(win.SendMessage(popup, 0x01E1, 0, 0))
		index, shown := -1, ""
		for i := 0; i < int(win.GetMenuItemCount(menu)); i++ {
			buf := make([]uint16, 256)
			n, _, _ := user32DLL.NewProc("GetMenuStringW").Call(uintptr(menu), uintptr(i), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), win.MF_BYPOSITION)
			text := syscall.UTF16ToString(buf[:n])
			if text == want {
				index = i
				shown = text
				break
			}
		}
		if index < 0 {
			detail = fmt.Sprintf("native menu has no text %q", want)
			_ = SendHotkey(model.Hotkey{Key: "escape"})
			return false
		}

		var rect win.RECT
		got, _, rectErr := user32DLL.NewProc("GetMenuItemRect").Call(0, uintptr(menu), uintptr(index), uintptr(unsafe.Pointer(&rect)))
		if got == 0 || shown != want {
			detail = fmt.Sprintf("item=%d text=%q want=%q rect=%v err=%v", index, shown, want, rect, rectErr)
			_ = SendHotkey(model.Hotkey{Key: "escape"})
			return false
		}
		x, y := (rect.Left+rect.Right)/2, (rect.Top+rect.Bottom)/2
		// Visibility and a measured rectangle do not prove that the native menu
		// has entered its input loop. Move first, then require that Windows itself
		// highlights this item before the single button pair.
		win.SetCursorPos(x, y)
		var state uintptr
		ready := waitFor(3*time.Second, func() bool {
			state, _, _ = user32DLL.NewProc("GetMenuState").Call(uintptr(menu), uintptr(index), win.MF_BYPOSITION)
			return menuWindow() == popup && state != 0xffffffff && state&0x80 != 0
		})
		if !ready {
			detail = fmt.Sprintf("item=%d text=%q rect=%v not ready: state=%#x foreground=%#x pointWindow=%#x popup=%#x", index, shown, rect, state, win.GetForegroundWindow(), win.WindowFromPoint(win.POINT{X: x, Y: y}), popup)
			_ = SendHotkey(model.Hotkey{Key: "escape"})
			return false
		}
		err := SendMouseButton(false)
		if err == nil {
			err = SendMouseButton(true)
		}

		fired := waitFor(3*time.Second, func() bool { var n int; s.onUI(func() { n = counts[id] }); return n == before+1 })
		closed := waitFor(3*time.Second, func() bool { return menuWindow() == 0 })
		var after int
		s.onUI(func() { after = counts[id] })
		detail = fmt.Sprintf("item=%d text=%q rect=%v click=%v Triggered=%d→%d closed=%v foreground=%#x", index, shown, rect, err, before, after, closed, win.GetForegroundWindow())
		return err == nil && fired && closed && after == before+1
	}
	// The preceding process-picker suite leaves auto-active watching powershell.exe. Disable it
	// via the real tray action first so it cannot immediately undo a manual global toggle.
	var auto bool
	s.onUI(func() { auto = s.Tray.autoAction.Checked() })
	ok := choose("tray.autoActive") && waitFor(3*time.Second, func() bool { var v bool; s.onUI(func() { v = s.Tray.autoAction.Checked() != auto }); return v })
	step(name("Auto Active callback and checked state work after live switch"), ok, detail)
	autoChanged := ok
	if !auto && autoChanged { // original state was disabled: restore it before testing manual activation
		step(name("Auto Active restored disabled before manual toggle"), choose("tray.autoActive"), detail)
		autoChanged = false
	}
	var before bool
	s.onUI(func() { before = s.Tray.appController.IsGlobalActive() })
	ok = choose("tray.toggleActive") && waitFor(3*time.Second, func() bool { return s.Tray.appController.IsGlobalActive() != before })
	step(name("Toggle Active callback works after live switch"), ok, detail)
	if ok {
		restored := choose("tray.toggleActive") && waitFor(3*time.Second, func() bool { return s.Tray.appController.IsGlobalActive() == before })
		step(name("Toggle Active restored"), restored, detail)
	}
	s.onUI(func() { s.UI.Hide() })
	ok = choose("tray.showWindow") && waitFor(3*time.Second, func() bool { var visible bool; s.onUI(func() { visible = s.UI.Visible() }); return visible })
	step(name("Show Window callback works after live switch"), ok, detail)
	var overlayVisible bool
	s.onUI(func() { overlayVisible = s.Overlay.Window() != nil && s.Overlay.Window().IsVisible() })
	ok = choose("tray.toggleOverlay") && waitFor(3*time.Second, func() bool {
		var changed bool
		s.onUI(func() { changed = s.Overlay.Window() != nil && s.Overlay.Window().IsVisible() != overlayVisible })
		return changed
	})
	step(name("Toggle Overlay callback works after live switch"), ok, detail)
	if ok {
		restored := choose("tray.toggleOverlay") && waitFor(3*time.Second, func() bool {
			var v bool
			s.onUI(func() { v = s.Overlay.Window().IsVisible() == overlayVisible })
			return v
		})
		step(name("Toggle Overlay restored"), restored, detail)
	}
	var draggable bool
	s.onUI(func() { draggable = s.Tray.overlay.IsDraggable() })
	ok = choose("tray.dragOff") && waitFor(3*time.Second, func() bool {
		var changed bool
		s.onUI(func() { changed = s.Tray.overlay.IsDraggable() != draggable })
		return changed
	})
	step(name("Overlay Drag callback works after live switch"), ok, detail)
	if ok {
		restored := choose("tray.dragOff") && waitFor(3*time.Second, func() bool { var v bool; s.onUI(func() { v = s.Tray.overlay.IsDraggable() == draggable }); return v })
		step(name("Overlay Drag restored"), restored, detail)
	}
	// Opt-in stress only: each cycle uses one physical click, never a retry.
	if os.Getenv("SUPCUA_TRAY_STRESS") == "1" {
		for _, lang := range []locale.Locale{locale.EN, locale.VI} {
			s.onUI(func() { locale.Set(lang); s.Tray.ApplyLanguage() })
			passed := 0
			for i := 0; i < 50; i++ {
				ok := choose("tray.toggleOverlay")
				step(fmt.Sprintf("tray stress %s cycle %02d", lang, i+1), ok, detail)
				if !ok {
					break
				}
				passed++
			}
			step("tray stress count "+string(lang), passed == 50, fmt.Sprintf("%d/50 single-click dispatches", passed))
		}
		s.onUI(func() { locale.Set(locale.VI); s.Tray.ApplyLanguage() })
	}
	// Start on Scripts so a no-op navigation cannot pass the Settings assertion.
	r, navErr := s.drive("i18n-before-process-nav", `(function(){document.querySelectorAll('button.nav')[0].click();return true})()`, 5*time.Second)
	onScripts := navErr == nil && r.OK && waitFor(3*time.Second, func() bool {
		r, err := s.drive("i18n-on-scripts", `!!document.querySelectorAll('button.nav')[0].getAttribute('aria-current')`, 3*time.Second)
		return err == nil && string(r.V) == "true"
	})
	ok = onScripts && choose("tray.autoActiveProcess") && waitFor(3*time.Second, func() bool {
		r, err := s.drive("i18n-process-nav-settings", `!!document.querySelectorAll('button.nav')[1].getAttribute('aria-current')`, 3*time.Second)
		return err == nil && string(r.V) == "true"
	})
	step(name("Auto Active Process callback opens Settings after live switch"), ok, detail)
	if autoChanged {
		restored := choose("tray.autoActive") && waitFor(3*time.Second, func() bool { var v bool; s.onUI(func() { v = s.Tray.autoAction.Checked() == auto }); return v })
		step(name("Auto Active restored"), restored, detail)
	}
}

func (s *SelfTest) installerLanguageBoxes(step func(string, bool, string) bool) {
	for _, tc := range []struct {
		id   string
		show func()
		text func() string
	}{
		{"native.runtimeMissingTitle", webview.ShowRuntimeMissing, webview.RuntimeMissingText},
		{"native.startupFailedTitle", webview.ShowStartupFailure, webview.StartupFailureText},
	} {
		title, want, lang := locale.T(tc.id), tc.text(), locale.Current()
		done := make(chan struct{})
		go func() { defer close(done); tc.show() }()
		var box win.HWND
		shown := waitFor(10*time.Second, func() bool { // the second launch waits out its (shortened) bound before the box
			box = findWindowByTitle(title)
			return box != 0 && win.IsWindowVisible(box) && dialogContains(box, want)
		})
		step("native i18n: "+tc.id+" in vi", shown, fmt.Sprintf("title=%q language=%s→%s visible=%v bodyMatch=%v", title, lang, locale.Current(), box != 0 && win.IsWindowVisible(box), dialogContains(box, want)))
		if shown {
			step("native i18n: "+tc.id+" foreground for screenshot", activate(box), title)
		}
		if box != 0 {
			s.shot(tc.id+"-vi", uintptr(box))
			win.PostMessage(box, win.WM_COMMAND, 7, 0)
		} // IDNO; never opens an external URL
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			step("native i18n: installer dialog closes", false, title)
		}
	}
}

func dialogContains(box win.HWND, want string) bool {
	if box == 0 {
		return false
	}
	class := syscall.StringToUTF16Ptr("Static")
	for child := findDialogChild(box, 0, class); child != 0; child = findDialogChild(box, child, class) {
		buf := make([]uint16, 4096)
		n, _, _ := procGetWindowTextW.Call(uintptr(child), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if syscall.UTF16ToString(buf[:n]) == want {
			return true
		}
	}
	return false
}

// A copied executable plus an owned mutex exercises the true pre-config-service path,
// without changing the config next to the build or starting another WebView2 host.
func (s *SelfTest) alreadyRunningLanguageBoxes(step func(string, bool, string) bool) {
	mutexName := syscall.StringToUTF16Ptr("Local\\supcua-v2-instance")
	mutex, err := windows.CreateMutex(nil, false, mutexName)
	if mutex != 0 {
		defer windows.CloseHandle(mutex)
	}
	if err != nil {
		step("native i18n: own test mutex", false, err.Error())
		return
	}
	dir, err := os.MkdirTemp("", "supcua-i18n-instance-")
	if err != nil {
		step("native i18n: instance temp dir", false, err.Error())
		return
	}
	defer os.RemoveAll(dir)
	exe, _ := os.Executable()
	data, err := os.ReadFile(exe)
	target := filepath.Join(dir, "supcua-v2.exe")
	if err == nil {
		err = os.WriteFile(target, data, 0700)
	}
	if err != nil {
		step("native i18n: instance executable", false, err.Error())
		return
	}
	for _, lang := range []locale.Locale{locale.VI, locale.EN} {
		data, _ := json.Marshal(map[string]string{"language": string(lang)})
		if err := os.WriteFile(filepath.Join(dir, "config.json"), data, 0600); err != nil {
			step("native i18n: instance config", false, err.Error())
			return
		}
		cmd := exec.Command(target)
		cmd.Env = append(os.Environ(), "SUPCUA_SECOND_LAUNCH_UNANSWERED_MS=1500")
		if err := cmd.Start(); err != nil {
			step("native i18n: second instance starts", false, err.Error())
			return
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		title := locale.TL(lang, "native.alreadyRunningTitle")
		var box win.HWND
		shown := waitFor(10*time.Second, func() bool { // the second launch waits out its (shortened) bound before the box
			box = findWindowByTitle(title)
			var pid uint32
			win.GetWindowThreadProcessId(box, &pid)
			return box != 0 && pid == uint32(cmd.Process.Pid) && win.IsWindowVisible(box) && dialogContains(box, locale.TL(lang, "native.alreadyRunning"))
		})
		step("native i18n: Already Running text and title "+string(lang), shown && dialogContains(box, locale.TL(lang, "native.alreadyRunning")), title)
		if box != 0 {
			s.shot("native-i18n-already-running-"+string(lang), uintptr(box))
			// Use the real button HWND and screen input. A synthetic WM_COMMAND with a
			// hard-coded id and no control HWND did not dismiss these cross-process boxes.
			buttonDetail, clickErr := clickDefaultNativeButton(box)
			step("native i18n: click second-instance OK "+string(lang), clickErr == nil, fmt.Sprintf("%s error=%v", buttonDetail, clickErr))
		}
		select {
		case err := <-done:
			step("native i18n: second instance exits "+string(lang), err == nil, fmt.Sprint(err))
		case <-time.After(3 * time.Second):
			_ = cmd.Process.Kill()
			<-done
			step("native i18n: second instance exits "+string(lang), false, "timeout")
		}
	}
}

func findDialogChild(parent, prev win.HWND, class *uint16) win.HWND {
	h, _, _ := user32DLL.NewProc("FindWindowExW").Call(uintptr(parent), uintptr(prev), uintptr(unsafe.Pointer(class)), 0)
	return win.HWND(h)
}

func (s *SelfTest) editorTitleLanguageCheck(step func(string, bool, string) bool) {
	hwnd, _, _, err := s.openRealEditor("")
	if !step("native i18n: editor opens with vi title", err == nil && windowTitle(hwnd) == locale.TL(locale.VI, "native.editorTitle"), fmt.Sprint(err)) {
		return
	}
	for _, lang := range []locale.Locale{locale.EN, locale.VI} {
		_, err := s.drive("i18n-editor-title-"+string(lang), fmt.Sprintf(`await __st.call('settings.update',{patch:{language:%q}})`, lang), 5*time.Second)
		ok := err == nil && waitFor(3*time.Second, func() bool { return windowTitle(hwnd) == locale.TL(lang, "native.editorTitle") })
		step("native i18n: existing editor title switches to "+string(lang), ok, windowTitle(hwnd))
	}
	s.shot("native-i18n-editor-title-vi", hwnd)
	s.onUI(func() { win.PostMessage(win.HWND(hwnd), win.WM_CLOSE, 0, 0) })
	_, gone := s.waitEditorGone(hwnd, 15*time.Second)
	step("native i18n: editor closes after title switch", gone, "")
}

func windowTitle(hwnd uintptr) string {
	buf := make([]uint16, 1024)
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

// Enumerate actual controls (including nested containers), without assuming IDOK or IDYES.
// DM_GETDEFID and BS_DEFPUSHBUTTON identify the dialog's default; a sole visible button
// is also unambiguous for the MB_OK Already Running box.
func nativeDefaultButton(dialog win.HWND) (win.HWND, string) {
	defaultResult := win.SendMessage(dialog, 0x0400, 0, 0) // DM_GETDEFID
	defaultID := -1
	if defaultResult>>16 == 0x534b {
		defaultID = int(defaultResult & 0xffff)
	}
	var buttons []win.HWND
	var defaultButton win.HWND
	detail := fmt.Sprintf("dialog=%#x DM_GETDEFID=%#x", dialog, defaultResult)
	var visit func(win.HWND)
	visit = func(parent win.HWND) {
		for child := win.GetWindow(parent, win.GW_CHILD); child != 0; child = win.GetWindow(child, win.GW_HWNDNEXT) {
			class := make([]uint16, 128)
			n, _ := win.GetClassName(child, &class[0], len(class))
			if syscall.UTF16ToString(class[:n]) == "Button" && win.IsWindowVisible(child) {
				id, _, _ := user32DLL.NewProc("GetDlgCtrlID").Call(uintptr(child))
				style := win.GetWindowLong(child, win.GWL_STYLE)
				detail += fmt.Sprintf(" button{hwnd=%#x id=%d text=%q style=%#x}", child, int32(id), windowTitle(uintptr(child)), style)
				buttons = append(buttons, child)
				if int(id) == defaultID || style&0xf == win.BS_DEFPUSHBUTTON {
					defaultButton = child
				}
			}
			visit(child)
		}
	}
	visit(dialog)
	if defaultButton != 0 {
		return defaultButton, detail
	}
	if len(buttons) == 1 {
		return buttons[0], detail
	}
	return 0, detail
}

func clickDefaultNativeButton(dialog win.HWND) (string, error) {
	var button win.HWND
	var detail string
	if !waitFor(3*time.Second, func() bool { button, detail = nativeDefaultButton(dialog); return button != 0 }) {
		return detail, fmt.Errorf("no unambiguous default button")
	}
	var r win.RECT
	if !win.GetWindowRect(button, &r) {
		return detail, fmt.Errorf("button has no screen rectangle")
	}
	if !activate(dialog) {
		return detail, fmt.Errorf("dialog did not become foreground")
	}
	_, err := clickAt(int((r.Left+r.Right)/2), int((r.Top+r.Bottom)/2), 1)
	return detail, err
}
