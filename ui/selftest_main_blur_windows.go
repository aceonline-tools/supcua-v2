package ui

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Reads the real main DOM and computed style, after Svelte has painted the queued
// native state event. Runs in the existing realEditorSuite on Windows CI.
func (s *SelfTest) assertMainBlur(path string, want bool) {
	r, err := s.drive("main-blur-"+path, `(async function(){await new Promise(function(r){requestAnimationFrame(function(){requestAnimationFrame(r)})});var root=document.querySelector('.main-content');var content=root&&root.firstElementChild;return {found:!!root&&!!content,blurred:!!root&&root.classList.contains('editor-blocked'),filter:content?getComputedStyle(content).filter:''}})()`, 5*time.Second)
	var got struct {
		Found   bool
		Blurred bool
		Filter  string
	}
	parse := json.Unmarshal(r.V, &got)
	painted := strings.Contains(got.Filter, "blur(3px)")
	s.estep("main blur: "+path, err == nil && parse == nil && got.Found && got.Blurred == want && painted == want && s.UI.MainEnabled() != want, fmt.Sprintf("want=%v DOM=%+v err=%v parse=%v", want, got, err, parse))
}

// The ready observer is armed only after the editor page has settled, so the next
// app.ready belongs to the reloaded main page. It is an event wait, not a poll.
func (s *SelfTest) reloadMainForBlur() bool {
	ready := make(chan struct{}, 1)
	s.reloadReady.Store(&ready)
	defer s.reloadReady.Store(nil)
	reloaded := make(chan error, 1)
	s.UI.Post(func() { reloaded <- s.UI.Reload() })
	select {
	case err := <-reloaded:
		if err != nil {
			return s.estep("main reload with editor open", false, err.Error())
		}
	case <-time.After(5 * time.Second):
		return s.estep("main reload with editor open", false, "UI thread did not run Reload")
	}
	select {
	case <-ready:
	case <-time.After(15 * time.Second):
		return s.estep("main reload with editor open", false, "reloaded main did not call app.ready")
	}
	s.UI.Eval(driverJS)
	s.UI.Eval(mainToastJS)
	s.estep("main reload with editor open: app.ready received", true, "")
	s.assertMainBlur("main reload while editor open", true)
	return true
}
