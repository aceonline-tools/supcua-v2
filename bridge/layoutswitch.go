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

// resolveLayoutSwitch picks the active gesture from the registry values (absent keys are not in the
// map). Precedence: "Language Hotkey", "Layout Hotkey", legacy "Hotkey"; the first present value
// decides, so an explicit "3" (none) is final. With no value at all Windows uses Alt+Shift, but
// only when more than one layout is installed; with fewer there is nothing to switch.
func resolveLayoutSwitch(values map[string]string, layouts int) string {
	if layouts < 2 {
		return ""
	}
	for _, name := range []string{"Language Hotkey", "Layout Hotkey", "Hotkey"} {
		if v, ok := values[name]; ok {
			return layoutSwitchGesture(v)
		}
	}
	return "alt+shift"
}
