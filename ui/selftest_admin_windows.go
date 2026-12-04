//go:build windows

package ui

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/yanmad27/supcua-v2/elevation"
)

// The main window's admin indicator must match the real token elevation of this very process,
// read here through the same call the host used at startup, not through the page's own state.
func (s *SelfTest) assertAdminIndicator() {
	r, err := s.drive("admin-status", `(async function(){await new Promise(function(r){requestAnimationFrame(function(){requestAnimationFrame(r)})});var e=document.querySelector('[data-testid=admin-status]');return {found:!!e,elevated:e?e.getAttribute('data-elevated'):'',text:e?e.textContent.trim():''}})()`, 5*time.Second)
	var got struct {
		Found    bool
		Elevated string
		Text     string
	}
	parse := json.Unmarshal(r.V, &got)
	want := elevation.Process()
	wantAttr := "false"
	if want {
		wantAttr = "true"
	}
	s.Res.Step("main window admin indicator matches the process token elevation",
		err == nil && parse == nil && got.Found && got.Elevated == wantAttr && got.Text != "",
		fmt.Sprintf("want elevated=%v DOM=%+v err=%v parse=%v", want, got, err, parse))
}
