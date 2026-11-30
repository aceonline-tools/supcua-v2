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
		return fitTrayTooltip(locale.T("tray.tooltipInactive"), "")
	}
	if script == "" {
		return fitTrayTooltip(locale.T("tray.tooltipActive"), "")
	}
	prefix := locale.T("tray.tooltipRunning", locale.Params{"script": ""})
	return fitTrayTooltip(prefix, script)
}

func fitTrayTooltip(prefix, script string) string {
	const limit = 127
	if len(utf16.Encode([]rune(prefix+script))) <= limit {
		return prefix + script
	}
	// One UTF-16 unit is reserved for the truncation marker. This also clamps an
	// unexpectedly long translated prefix before considering the user script name.
	prefix, _ = takeTrayUTF16(prefix, limit-1)
	budget := limit - 1 - len(utf16.Encode([]rune(prefix)))
	kept, _ := takeTrayUTF16(script, max(0, budget))
	return prefix + kept + "…"
}

func takeTrayUTF16(s string, budget int) (string, bool) {
	var kept []rune
	for _, r := range s {
		n := utf16.RuneLen(r)
		if n > budget {
			return string(kept), true
		}
		budget -= n
		kept = append(kept, r)
	}
	return string(kept), false
}
