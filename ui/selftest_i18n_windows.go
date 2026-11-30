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

// Open the actual walk tray menu through its native notification callback. Keyboard input
// exercises walk's retained action and callback, not a duplicated test callback.
func (s *SelfTest) trayLanguageInteraction(step func(string, bool, string) bool) {
	name := func(n string) string { return "native i18n: " + n }
	owner := s.UI.MainWindow().Handle()
	menuWindow := func() win.HWND {
		class := syscall.StringToUTF16Ptr("#32768")
		h := win.FindWindow(class, nil)
		if h != 0 && win.IsWindowVisible(h) {
			return h
		}
		return 0
	}
	open := func() bool {
		s.onUI(func() { win.SetCursorPos(300, 300); win.PostMessage(owner, win.WM_APP, 0, win.WM_CONTEXTMENU) })
		return waitFor(3*time.Second, func() bool { return menuWindow() != 0 })
	}
	if open() {
		class := syscall.StringToUTF16Ptr("#32768")
		menu := win.FindWindow(class, nil)
		s.shot("native-i18n-tray-vi", uintptr(menu))
		_ = SendHotkey(model.Hotkey{Key: "escape"})
		waitFor(3*time.Second, func() bool { return menuWindow() == 0 })
	} else {
		step(name("native tray menu opens for screenshot"), false, "")
		return
	}
	choose := func(index int) bool {
		if !open() {
			return false
		}
		key := func(v uint16) error {
			if err := SendKey(v, false); err != nil {
				return err
			}
			return SendKey(v, true)
		}
		if key(win.VK_HOME) != nil {
			return false
		}
		for i := 0; i < index; i++ {
			if key(win.VK_DOWN) != nil {
				return false
			}
		}
		return SendHotkey(model.Hotkey{Key: "enter"}) == nil && waitFor(3*time.Second, func() bool { return menuWindow() == 0 })
	}
	var before bool
	s.onUI(func() { before = s.Tray.appController.IsGlobalActive() })
	ok := choose(0) && waitFor(3*time.Second, func() bool { return s.Tray.appController.IsGlobalActive() != before })
	step(name("Toggle Active callback works after live switch"), ok, "")
	if ok {
		choose(0)
		waitFor(3*time.Second, func() bool { return s.Tray.appController.IsGlobalActive() == before })
	}
	var auto bool
	s.onUI(func() { auto = s.Tray.autoAction.Checked() })
	ok = choose(1) && waitFor(3*time.Second, func() bool { var v bool; s.onUI(func() { v = s.Tray.autoAction.Checked() != auto }); return v })
	step(name("Auto Active callback and checked state work after live switch"), ok, "")
	if ok {
		choose(1)
	}
	s.onUI(func() { s.UI.Hide() })
	ok = choose(3) && waitFor(3*time.Second, func() bool { var visible bool; s.onUI(func() { visible = s.UI.Visible() }); return visible })
	step(name("Show Window callback works after live switch"), ok, "")
	var overlayVisible bool
	s.onUI(func() { overlayVisible = s.Overlay.Window() != nil && s.Overlay.Window().IsVisible() })
	ok = choose(4) && waitFor(3*time.Second, func() bool {
		var changed bool
		s.onUI(func() { changed = s.Overlay.Window() != nil && s.Overlay.Window().IsVisible() != overlayVisible })
		return changed
	})
	step(name("Toggle Overlay callback works after live switch"), ok, "")
	if ok {
		choose(4)
	}
	var draggable bool
	s.onUI(func() { draggable = s.Tray.overlay.IsDraggable() })
	ok = choose(5) && waitFor(3*time.Second, func() bool {
		var changed bool
		s.onUI(func() { changed = s.Tray.overlay.IsDraggable() != draggable })
		return changed
	})
	step(name("Overlay Drag callback works after live switch"), ok, "")
	if ok {
		choose(5)
	}
	ok = choose(2)
	step(name("Auto Active Process callback opens Settings after live switch"), ok, "")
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
		done := make(chan struct{})
		go func() { defer close(done); tc.show() }()
		title := locale.T(tc.id)
		var box win.HWND
		shown := waitFor(5*time.Second, func() bool { box = findWindowByTitle(title); return box != 0 })
		step("native i18n: "+tc.id+" in vi", shown && dialogContains(box, tc.text()), title)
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
	if err != nil {
		step("native i18n: own test mutex", false, err.Error())
		return
	}
	defer windows.CloseHandle(mutex)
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
		if err := cmd.Start(); err != nil {
			step("native i18n: second instance starts", false, err.Error())
			return
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		title := locale.TL(lang, "native.alreadyRunningTitle")
		var box win.HWND
		shown := waitFor(5*time.Second, func() bool { box = findWindowByTitle(title); return box != 0 })
		step("native i18n: Already Running text and title "+string(lang), shown && dialogContains(box, locale.TL(lang, "native.alreadyRunning")), title)
		if box != 0 {
			s.shot("native-i18n-already-running-"+string(lang), uintptr(box))
			win.PostMessage(box, win.WM_COMMAND, 1, 0)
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
