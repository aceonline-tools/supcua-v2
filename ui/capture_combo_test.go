package ui

import (
	"reflect"
	"testing"

	"github.com/yanmad27/supcua-v2/model"
	"github.com/yanmad27/supcua-v2/ui/webview"
)

const (
	lctrl, rctrl   = 0xA2, 0xA3
	lshift, rshift = 0xA0, 0xA1
	lalt, ralt     = 0xA4, 0xA5
	lwin, rwin     = 0x5B, 0x5C
	vkF9, vk1, vkA = 0x78, 0x31, 0x41
)

func comboName(vk uint32) string {
	switch vk {
	case vkF9:
		return "f9"
	case vk1:
		return "1"
	case vkA:
		return "a"
	case 0x1B:
		return "escape"
	}
	return ""
}

func isMod(vk uint32) bool {
	switch vk {
	case 0x10, 0x11, 0x12, 0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5:
		return true
	}
	return false
}

func d(vk uint32) webview.RawKey { return webview.RawKey{VK: vk, Down: true} }
func u(vk uint32) webview.RawKey { return webview.RawKey{VK: vk} }

type handlerCase struct {
	name string
	seq  []webview.RawKey
	want []model.Hotkey
}

func hk(key string, mods ...string) model.Hotkey {
	if mods == nil {
		mods = []string{}
	}
	return model.Hotkey{Modifiers: mods, Key: key}
}

var comboCases = []handlerCase{
	{"ctrl+shift+f9", []webview.RawKey{d(lctrl), d(lshift), d(vkF9), u(vkF9), u(lshift), u(lctrl)}, []model.Hotkey{hk("f9", "ctrl", "shift")}},
	{"alt+1", []webview.RawKey{d(lalt), d(vk1), u(vk1), u(lalt)}, []model.Hotkey{hk("1", "alt")}},
	{"win+f9", []webview.RawKey{d(lwin), d(vkF9), u(vkF9), u(lwin)}, []model.Hotkey{hk("f9", "win")}},
	{"rwin+ctrl+a", []webview.RawKey{d(rwin), d(rctrl), d(vkA), u(vkA), u(rctrl), u(rwin)}, []model.Hotkey{hk("a", "ctrl", "win")}},
	{"rctrl+a", []webview.RawKey{d(rctrl), d(vkA), u(vkA), u(rctrl)}, []model.Hotkey{hk("a", "ctrl")}},
	{"all four, canonical order", []webview.RawKey{d(lwin), d(rshift), d(ralt), d(lctrl), d(vkF9)}, []model.Hotkey{hk("f9", "ctrl", "alt", "shift", "win")}},
	{"shift released before key leaves no stale modifier", []webview.RawKey{d(lctrl), d(lshift), u(lshift), d(vkF9), u(vkF9)}, []model.Hotkey{hk("f9", "ctrl")}},
	{"plain key", []webview.RawKey{d(vkF9), u(vkF9)}, []model.Hotkey{hk("f9")}},
}

func TestSettingsHandlerRealisticSidedSequences(t *testing.T) {
	cases := append([]handlerCase{}, comboCases...)
	cases = append(cases,
		handlerCase{"bare rctrl tap is the legacy single-modifier hotkey", []webview.RawKey{d(rctrl), u(rctrl)}, []model.Hotkey{hk("rctrl")}},
		handlerCase{"bare lalt tap", []webview.RawKey{d(lalt), u(lalt)}, []model.Hotkey{hk("lalt")}},
		handlerCase{"bare win tap is never recorded", []webview.RawKey{d(lwin), u(lwin)}, nil},
	)
	for _, c := range cases {
		s := &hkSink{}
		webview.ReplayKeys(true, nil, c.seq, settingsHotkeyHandler(s, comboName))
		if !reflect.DeepEqual(s.got, c.want) {
			t.Errorf("%s: got %+v, want %+v", c.name, s.got, c.want)
		}
	}
}

func TestScriptCaptureHandlerRealisticSidedSequences(t *testing.T) {
	for _, c := range comboCases {
		s := &hkSink{}
		webview.ReplayKeys(false, nil, c.seq, hotkeyCaptureHandler(s, comboName, isMod))
		if !reflect.DeepEqual(s.got, c.want) {
			t.Errorf("%s: got %+v, want %+v", c.name, s.got, c.want)
		}
	}
}

func TestCaptureModifierHeldBeforeRecordingIsIncluded(t *testing.T) {
	s := &hkSink{}
	webview.ReplayKeys(true, []uint32{lctrl, lwin}, []webview.RawKey{d(vkF9)}, settingsHotkeyHandler(s, comboName))
	if want := []model.Hotkey{hk("f9", "ctrl", "win")}; !reflect.DeepEqual(s.got, want) {
		t.Fatalf("got %+v want %+v", s.got, want)
	}
}

func TestScriptCaptureSwallowsWinDownOnly(t *testing.T) {
	s := &hkSink{}
	got := webview.ReplayKeys(false, nil, []webview.RawKey{d(lwin), d(vkF9), u(vkF9), u(lwin)}, hotkeyCaptureHandler(s, comboName, isMod))
	if want := []bool{true, true, false, false}; !reflect.DeepEqual(got, want) {
		t.Fatalf("swallow %v want %v", got, want)
	}
}
