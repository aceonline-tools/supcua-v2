package ui

import (
	"github.com/yanmad27/supcua-v2/locale"
	"unicode/utf16"
)

type trayTextAction interface{ SetText(string) error }

func applyTrayLanguage(actions map[string]trayTextAction) {
	for id, a := range actions {
		_ = a.SetText(locale.T(id))
	}
}

// Windows reserves the 128th UTF-16 unit for the terminator. Preserve the translated status;
// truncate user content on rune boundaries so no surrogate pair can be split.
func trayTooltip(active bool, script string) string {
	if !active {
		return locale.T("tray.tooltipInactive")
	}
	if script == "" {
		return locale.T("tray.tooltipActive")
	}
	prefix := locale.T("tray.tooltipRunning", locale.Params{"script": ""})
	budget := 127 - len(utf16.Encode([]rune(prefix)))
	var kept []rune
	for _, r := range script {
		n := utf16.RuneLen(r)
		if n > budget {
			break
		}
		budget -= n
		kept = append(kept, r)
	}
	return prefix + string(kept)
}
