package bridge

import "strings"

// layoutSwitchGesture maps one HKCU\Keyboard Layout\Toggle value to the gesture name the frontend
// understands: 1 = Alt+Shift, 2 = Ctrl+Shift, 4 = grave accent, 3 (none) and anything else = "".
func layoutSwitchGesture(v string) string {
	switch strings.TrimSpace(v) {
	case "1":
		return "alt+shift"
	case "2":
		return "ctrl+shift"
	case "4":
		return "grave"
	}
	return ""
}

// resolveLayoutSwitch returns every active switching gesture. "Language Hotkey" (input language) and
// "Layout Hotkey" (layout within a language) are independent, so both can be active at once; the
// legacy "Hotkey" is read only when both are absent. With no value at all Windows uses Alt+Shift, but
// only when more than one layout is installed; with fewer there is nothing to switch. The list has
// no duplicates and is empty when no gesture is active.
func resolveLayoutSwitch(values map[string]string, layouts int) []string {
	if layouts < 2 {
		return nil
	}
	names := []string{"Language Hotkey", "Layout Hotkey"}
	_, hasLang := values["Language Hotkey"]
	_, hasLayout := values["Layout Hotkey"]
	if !hasLang && !hasLayout {
		if _, ok := values["Hotkey"]; !ok {
			return []string{"alt+shift"}
		}
		names = []string{"Hotkey"}
	}
	var out []string
	seen := map[string]bool{}
	for _, n := range names {
		v, ok := values[n]
		if !ok {
			continue
		}
		if g := layoutSwitchGesture(v); g != "" && !seen[g] {
			seen[g] = true
			out = append(out, g)
		}
	}
	return out
}
