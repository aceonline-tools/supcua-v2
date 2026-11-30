package ui

import (
	"github.com/yanmad27/supcua-v2/locale"
	"strings"
	"testing"
	"unicode/utf16"
)

type recordedTrayAction struct {
	text     string
	checked  bool
	callback func()
	writes   int
}

func (a *recordedTrayAction) SetText(s string) error { a.text = s; a.writes++; return nil }
func TestTrayLanguageRetainsActions(t *testing.T) {
	old := locale.Current()
	defer locale.Set(old)
	ids := []string{"tray.toggleActive", "tray.autoActive", "tray.autoActiveProcess", "tray.showWindow", "tray.toggleOverlay", "tray.exit", "tray.dragOff"}
	acts := map[string]trayTextAction{}
	calls := 0
	for _, id := range ids {
		acts[id] = &recordedTrayAction{checked: true, callback: func() { calls++ }}
	}
	for _, lang := range []locale.Locale{locale.EN, locale.VI, locale.EN} {
		locale.Set(lang)
		applyTrayLanguage(acts)
		for _, id := range ids {
			a := acts[id].(*recordedTrayAction)
			if a.text != locale.T(id) || !a.checked {
				t.Fatalf("%s text=%s checked=%v", id, a.text, a.checked)
			}
			a.callback()
		}
	}
	if calls != 21 {
		t.Fatalf("callbacks=%d", calls)
	}
	for _, a := range acts {
		if a.(*recordedTrayAction).writes != 3 {
			t.Fatal("action not retained")
		}
	}
}
func TestTrayTooltipUTF16(t *testing.T) {
	old := locale.Current()
	defer locale.Set(old)
	for _, lang := range []locale.Locale{locale.EN, locale.VI} {
		locale.Set(lang)
		for _, script := range []string{"", strings.Repeat("x", 60), strings.Repeat("ệ", 200), strings.Repeat("🎮", 100)} {
			for _, active := range []bool{false, true} {
				got := trayTooltip(active, script)
				if n := len(utf16.Encode([]rune(got))); n > 127 {
					t.Fatalf("tooltip %d units: %s", n, got)
				}
				if strings.ContainsRune(got, '�') {
					t.Fatal("split surrogate")
				}
				if active && script != "" && !strings.HasPrefix(got, locale.T("tray.tooltipRunning", locale.Params{"script": ""})) {
					t.Fatal("status truncated")
				}
			}
		}
	}
}

func TestTrayTooltipTruncationMarkerAndPrefixClamp(t *testing.T) {
	for _, tc := range []struct{ name, prefix, script, want string }{
		{"exact limit", "status: ", strings.Repeat("x", 119), "status: " + strings.Repeat("x", 119)},
		{"reserve marker", "status: ", strings.Repeat("x", 120), "status: " + strings.Repeat("x", 118) + "…"},
		{"astral boundary", "status: ", strings.Repeat("🎮", 60), "status: " + strings.Repeat("🎮", 59) + "…"},
		{"prefix exceeds cap", strings.Repeat("x", 200), "script", strings.Repeat("x", 126) + "…"},
		{"astral prefix exceeds cap", strings.Repeat("🎮", 100), "script", strings.Repeat("🎮", 63) + "…"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := fitTrayTooltip(tc.prefix, tc.script)
			if got != tc.want {
				t.Errorf("got %q want %q", got, tc.want)
			}
			if n := len(utf16.Encode([]rune(got))); n > 127 {
				t.Fatalf("%d units", n)
			}
		})
	}
}
