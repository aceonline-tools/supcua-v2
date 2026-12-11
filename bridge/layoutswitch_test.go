package bridge

import "testing"

func TestLayoutSwitchGestureValues(t *testing.T) {
	for v, want := range map[string]string{"1": "alt+shift", "2": "ctrl+shift", "3": "", "4": "grave", "": "", "9": "", " 2 ": "ctrl+shift"} {
		if got := layoutSwitchGesture(v); got != want {
			t.Errorf("value %q: got %q want %q", v, got, want)
		}
	}
}

func TestResolveLayoutSwitch(t *testing.T) {
	cases := []struct {
		name    string
		values  map[string]string
		layouts int
		want    string
	}{
		{"nothing set, several layouts: Windows default", map[string]string{}, 2, "alt+shift"},
		{"single layout: nothing to switch", map[string]string{"Language Hotkey": "2"}, 1, ""},
		{"language hotkey wins", map[string]string{"Language Hotkey": "2", "Layout Hotkey": "1", "Hotkey": "1"}, 2, "ctrl+shift"},
		{"language none is final", map[string]string{"Language Hotkey": "3", "Layout Hotkey": "2"}, 3, ""},
		{"layout hotkey when no language value", map[string]string{"Layout Hotkey": "4"}, 2, "grave"},
		{"legacy hotkey", map[string]string{"Hotkey": "2"}, 2, "ctrl+shift"},
		{"legacy none", map[string]string{"Hotkey": "3"}, 2, ""},
	}
	for _, c := range cases {
		if got := resolveLayoutSwitch(c.values, c.layouts); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}
