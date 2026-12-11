package bridge

import (
	"reflect"
	"testing"
)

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
		want    []string
	}{
		{"nothing set, several layouts: Windows default", map[string]string{}, 2, []string{"alt+shift"}},
		{"single layout: nothing to switch", map[string]string{"Language Hotkey": "2"}, 1, nil},
		{"both active, independent", map[string]string{"Language Hotkey": "1", "Layout Hotkey": "2", "Hotkey": "4"}, 2, []string{"alt+shift", "ctrl+shift"}},
		{"same gesture twice is listed once", map[string]string{"Language Hotkey": "2", "Layout Hotkey": "2"}, 2, []string{"ctrl+shift"}},
		{"language none does not mask layout", map[string]string{"Language Hotkey": "3", "Layout Hotkey": "2"}, 3, []string{"ctrl+shift"}},
		{"layout none does not mask language", map[string]string{"Language Hotkey": "4", "Layout Hotkey": "3"}, 3, []string{"grave"}},
		{"both none", map[string]string{"Language Hotkey": "3", "Layout Hotkey": "3"}, 3, nil},
		{"only layout present", map[string]string{"Layout Hotkey": "4"}, 2, []string{"grave"}},
		{"legacy hotkey when both absent", map[string]string{"Hotkey": "2"}, 2, []string{"ctrl+shift"}},
		{"legacy ignored when one is present", map[string]string{"Language Hotkey": "3", "Hotkey": "2"}, 2, nil},
		{"legacy none", map[string]string{"Hotkey": "3"}, 2, nil},
	}
	for _, c := range cases {
		if got := resolveLayoutSwitch(c.values, c.layouts); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
