//go:build windows

package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/yanmad27/supcua-v2/locale"
)

// RunDefaultLanguage checks a real fresh-profile startup without -lang and without the
// English override used by the existing suites. The host supplies an empty temp directory
// and the restricted selftest policy; this probe never chooses or persists a language.
func (s *SelfTest) RunDefaultLanguage() {
	defer s.UI.Post(s.Exit)
	step := func(name string, ok bool, detail string) {
		s.Res.Step("fresh profile: "+name, ok, detail)
	}
	select {
	case <-s.Ready:
	case <-time.After(20 * time.Second):
		step("app.ready", false, "timeout 20s")
		return
	}
	// Both scripts are queued on the UI thread in order; no timing delay is needed.
	s.UI.Eval(driverJS)
	r, err := s.drive("fresh-language", `await (async()=>{
var settings=await __st.call('settings.get');
return {injected:window.__lang,html:document.documentElement.lang,effective:settings.language,
boot:window.__i18nBoot['loader.starting']};})()`, 10*time.Second)
	var got struct {
		Injected  string `json:"injected"`
		HTML      string `json:"html"`
		Effective string `json:"effective"`
		Boot      string `json:"boot"`
	}
	decodeErr := json.Unmarshal(r.V, &got)
	step("main UI, loader and settings are vi", err == nil && r.OK && decodeErr == nil &&
		got.Injected == "vi" && got.HTML == "vi" && got.Effective == "vi" &&
		got.Boot == locale.TL(locale.VI, "loader.starting"),
		fmt.Sprintf("report=%s drive=%v decode=%v", r.V, err, decodeErr))

	trayOK := s.Tray != nil && locale.Current() == locale.VI
	labels := 0
	posted := s.onUI(func() {
		if s.Tray == nil {
			return
		}
		for id, action := range s.Tray.actions {
			labels++
			if action.(interface{ Text() string }).Text() != locale.TL(locale.VI, id) {
				trayOK = false
			}
		}
	})
	step("tray labels are vi", posted && trayOK && labels > 0, fmt.Sprintf("labels=%d", labels))

	path := filepath.Join(filepath.Dir(s.RecoveredDir), "config.json")
	data, readErr := os.ReadFile(path)
	var config map[string]json.RawMessage
	configErr := json.Unmarshal(data, &config)
	_, languageWritten := config["language"]
	// Bounds or other startup settings may create config.json; language must remain absent.
	step("config language remains unset", os.IsNotExist(readErr) ||
		(readErr == nil && configErr == nil && !languageWritten),
		fmt.Sprintf("read=%v decode=%v languagePresent=%v", readErr, configErr, languageWritten))
	step("early native dialogs resolve vi", locale.Early(filepath.Dir(path), locale.DefaultDetector) == locale.VI,
		locale.T("native.alreadyRunningTitle"))
}
