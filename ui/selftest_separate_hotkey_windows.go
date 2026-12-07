//go:build windows

package ui

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/lxn/win"
	"github.com/yanmad27/supcua-v2/model"
)

// Runs in the production CI selftest with real WebView2, bridge, disk store, registrations,
// and SendInput. The input-free infinite delay keeps the running state observable.
func (s *SelfTest) separateHotkeySuite(h ProductionHooks, step func(string, bool, string) bool) {
	name := "Separate arrow hotkeys"
	eh, _, _, err := s.openRealEditor("")
	if !step(name+": open editor", err == nil, fmt.Sprint(err)) {
		return
	}
	closeEditor := func() bool {
		win.PostMessage(win.HWND(eh), win.WM_CLOSE, 0, 0)
		return waitFor(8*time.Second, func() bool { return !hwndAlive(eh) })
	}
	fixtureName := "Separate Arrow Selftest"
	defer func() {
		if hwndAlive(eh) {
			closeEditor()
		}
		id := s.scriptIDByName(fixtureName)
		if id == "" {
			return
		}
		active := h.GlobalActive()
		if h.RunningScriptID() == id {
			if active {
				defer s.call("app.setGlobalActive", `{"active":true}`)
			}
			_, stopErr := s.call("app.setGlobalActive", `{"active":false}`)
			step(name+": stop fixture during cleanup", stopErr == nil && waitFor(4*time.Second, func() bool { return h.RunningScriptID() != id }), fmt.Sprint(stopErr))
		}
		_, deleteErr := s.call("scripts.delete", fmt.Sprintf(`{"id":%q}`, id))
		step(name+": remove fixture", deleteErr == nil, fmt.Sprint(deleteErr))
	}()
	_, err = s.driveEd(`(function(){var b=document.querySelector('button[data-testid="editor-raw-json"]');b.click();return true})()`, 5*time.Second)
	if err != nil {
		step(name+": open JSON", false, err.Error())
		return
	}
	ready := waitFor(3*time.Second, func() bool {
		raw, e := s.driveEd(`!!document.querySelector('textarea[data-testid="editor-script-json"]')`, time.Second)
		return e == nil && string(raw) == "true"
	})
	if !step(name+": JSON ready", ready, "") {
		return
	}
	sc := model.Script{Name: fixtureName, Enabled: true, RunMode: model.RunModeInfinite, HotkeyMode: model.HotkeyModeSeparate, StartHotkey: &model.Hotkey{Key: "UP"}, StopHotkey: &model.Hotkey{Key: "DOWN"}, Actions: []model.Action{{Type: model.ActionDelay, DelayMs: 1000}}}
	data, _ := json.Marshal(sc)
	_, err = s.driveEd(fmt.Sprintf(`(function(){var a=document.querySelector('textarea[data-testid="editor-script-json"]');a.value=%q;a.dispatchEvent(new Event('input',{bubbles:true}));return true})()`, string(data)), 5*time.Second)
	if err != nil {
		step(name+": edit JSON", false, err.Error())
		return
	}
	_, err = s.driveEd(`(function(){document.querySelector('.dialog-footer .primary').click();return true})()`, 5*time.Second)
	applied := err == nil && waitFor(3*time.Second, func() bool {
		raw, e := s.driveEd(`!!document.querySelector('button[data-testid="editor-hotkey-start"]')`, time.Second)
		return e == nil && string(raw) == "true"
	})
	if !step(name+": apply Separate UP/DOWN", applied, fmt.Sprint(err)) {
		return
	}
	if !step(name+": save and close", closeEditor(), "") {
		return
	}
	id := s.scriptIDByName(sc.Name)
	if !step(name+": saved script exists", id != "", "") {
		return
	}
	eh, _, _, err = s.openRealEditor(id)
	if !step(name+": reopen", err == nil, fmt.Sprint(err)) {
		return
	}
	raw, err := s.driveEd(`['start','stop'].map(l=>(function(e){var k=e.querySelector('[data-keycaps]');return k?k.getAttribute('data-keycaps'):e.textContent})(document.querySelector('button[data-testid="editor-hotkey-'+l+'"]').closest('.kc').querySelector('.kc-val')))`, 5*time.Second)
	var values []string
	json.Unmarshal(raw, &values)
	if !step(name+": UP/DOWN retained on reopen", err == nil && len(values) == 2 && strings.Contains(strings.ToUpper(values[0]), "UP") && strings.Contains(strings.ToUpper(values[1]), "DOWN"), string(raw)) {
		return
	}
	if !step(name+": close reopened editor", closeEditor(), "") {
		return
	}
	goneAt := time.Now()
	cleared := waitFor(2*time.Second, func() bool { return !s.EditOpen() })
	step(name+": gate cleared after the editor HWND was gone", cleared, fmt.Sprintf("hwnd-gone-to-gate-clear=%dms", time.Since(goneAt).Milliseconds()))
	err = SendHotkey(model.Hotkey{Key: "up"})
	step(name+": SendInput UP starts saved script", err == nil && waitFor(4*time.Second, func() bool { return h.RunningScriptID() == id }), fmt.Sprint(err))
	err = SendHotkey(model.Hotkey{Key: "down"})
	step(name+": SendInput DOWN stops saved script", err == nil && waitFor(4*time.Second, func() bool { return h.RunningScriptID() == "" }), fmt.Sprint(err))
}
