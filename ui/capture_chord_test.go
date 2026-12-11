package ui

import (
	"reflect"
	"testing"

	"github.com/yanmad27/supcua-v2/model"
	"github.com/yanmad27/supcua-v2/ui/webview"
)

func chordHK(mods ...string) model.Hotkey { return model.Hotkey{Modifiers: mods, Key: ""} }

var chordCases = []struct {
	name string
	pre  []uint32
	seq  []webview.RawKey
	want []model.Hotkey
}{
	{"lctrl+lshift", nil, []webview.RawKey{d(lctrl), d(lshift), u(lshift), u(lctrl)}, []model.Hotkey{chordHK("lctrl", "lshift")}},
	{"release order irrelevant", nil, []webview.RawKey{d(lshift), d(lctrl), u(lctrl), u(lshift)}, []model.Hotkey{chordHK("lctrl", "lshift")}},
	{"rshift+ralt canonical order", nil, []webview.RawKey{d(rshift), d(ralt), u(ralt), u(rshift)}, []model.Hotkey{chordHK("ralt", "rshift")}},
	{"three families", nil, []webview.RawKey{d(lctrl), d(lalt), d(lshift), u(lshift), u(lalt), u(lctrl)}, []model.Hotkey{chordHK("lctrl", "lalt", "lshift")}},
	{"repeats ignored", nil, []webview.RawKey{d(lctrl), d(lshift), d(lshift), d(lctrl), u(lshift), u(lctrl)}, []model.Hotkey{chordHK("lctrl", "lshift")}},
	{"win is recorded (rejected later by validation)", nil, []webview.RawKey{d(lctrl), d(lwin), u(lwin), u(lctrl)}, []model.Hotkey{chordHK("lctrl", "lwin")}},
	{"single tap stays bare", nil, []webview.RawKey{d(rctrl), u(rctrl)}, []model.Hotkey{hk("rctrl")}},
	{"key in between records the combo", nil, []webview.RawKey{d(lctrl), d(lshift), d(vkF9), u(vkF9), u(lshift), u(lctrl)}, []model.Hotkey{hk("f9", "ctrl", "shift")}},
	{"same family twice is no chord", nil, []webview.RawKey{d(lctrl), d(rctrl), u(rctrl), u(lctrl)}, nil},
	{"wandering set is no chord", nil, []webview.RawKey{d(lctrl), d(lshift), u(lshift), d(lalt), u(lalt), u(lctrl)}, nil},
	{"modifier held before recording is no chord", []uint32{lctrl}, []webview.RawKey{d(lshift), u(lshift), u(lctrl)}, nil},
	{"two chords in a row", nil, []webview.RawKey{d(lctrl), d(lshift), u(lshift), u(lctrl), d(rshift), d(ralt), u(ralt), u(rshift)}, []model.Hotkey{chordHK("lctrl", "lshift"), chordHK("ralt", "rshift")}},
}

func TestSettingsHandlerRecordsChords(t *testing.T) {
	for _, c := range chordCases {
		s := &hkSink{}
		webview.ReplayKeys(true, c.pre, c.seq, settingsHotkeyHandler(s, comboName))
		if !reflect.DeepEqual(s.got, c.want) {
			t.Errorf("%s: got %+v, want %+v", c.name, s.got, c.want)
		}
	}
}

func TestScriptCaptureHandlerRecordsChords(t *testing.T) {
	for _, c := range chordCases {
		if c.name == "single tap stays bare" {
			continue // the script field has never recorded a bare modifier
		}
		s := &hkSink{}
		webview.ReplayKeys(true, c.pre, c.seq, hotkeyCaptureHandler(s, comboName, isMod))
		want := c.want
		if c.name == "single tap stays bare" {
			want = nil
		}
		if !reflect.DeepEqual(s.got, want) {
			t.Errorf("%s: got %+v, want %+v", c.name, s.got, want)
		}
	}
}
