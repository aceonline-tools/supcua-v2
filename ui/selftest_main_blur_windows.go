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
	r, err := s.drive("main-blur-"+path, `(async function(){await new Promise(function(r){requestAnimationFrame(function(){requestAnimationFrame(r)})});var root=document.querySelector('.main-content');var content=root&&root.firstElementChild;return {blurred:!!root&&root.classList.contains('editor-blocked'),filter:content?getComputedStyle(content).filter:''}})()`, 5*time.Second)
	var got struct {
		Blurred bool
		Filter  string
	}
	parse := json.Unmarshal(r.V, &got)
	painted := strings.Contains(got.Filter, "blur(3px)")
	s.estep("main blur: "+path, err == nil && parse == nil && got.Blurred == want && painted == want && s.UI.MainEnabled() != want, fmt.Sprintf("want=%v DOM=%+v err=%v parse=%v", want, got, err, parse))
}
