package bridge

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/yanmad27/supcua-v2/model"
)

func TestParseAndDisplayChords(t *testing.T) {
	for _, c := range []struct {
		in   string
		want model.Hotkey
	}{
		{"lctrl + lshift", model.Hotkey{Modifiers: []string{"lctrl", "lshift"}}},
		{"LShift+LCtrl", model.Hotkey{Modifiers: []string{"lctrl", "lshift"}}},
		{"rshift + ralt", model.Hotkey{Modifiers: []string{"ralt", "rshift"}}},
		{"ctrl + shift", model.Hotkey{Modifiers: []string{"ctrl", "shift"}}}, // invalid before chords: no legacy record changes
		{"lctrl + shift", model.Hotkey{Modifiers: []string{"lctrl", "shift"}}},
		{"shift + ctrl + alt", model.Hotkey{Modifiers: []string{"ctrl", "alt", "shift"}}},
		// legacy shapes, unchanged: a modifier name as Key
		{"ctrl + lshift", model.Hotkey{Modifiers: []string{"ctrl"}, Key: "lshift"}},
		{"ctrl + shift + lalt", model.Hotkey{Modifiers: []string{"ctrl", "shift"}, Key: "lalt"}},
		{"rctrl", model.Hotkey{Key: "rctrl"}},
		{"ctrl + o", model.Hotkey{Modifiers: []string{"ctrl"}, Key: "o"}},
	} {
		got, ok := ParseHotkey(c.in)
		if !ok || got.Key != c.want.Key || !(len(got.Modifiers) == 0 && len(c.want.Modifiers) == 0 || reflect.DeepEqual(got.Modifiers, c.want.Modifiers)) {
			t.Errorf("%q: got %+v ok=%v want %+v", c.in, got, ok, c.want)
			continue
		}
		again, ok := ParseHotkey(DisplayHotkey(got))
		if !ok || !reflect.DeepEqual(again.Modifiers, got.Modifiers) && len(again.Modifiers)+len(got.Modifiers) > 0 || again.Key != got.Key {
			t.Errorf("%q does not round-trip: %+v -> %q -> %+v", c.in, got, DisplayHotkey(got), again)
		}
	}
	if got := DisplayHotkey(model.Hotkey{Modifiers: []string{"lctrl", "lshift"}}); got != "lctrl + lshift" {
		t.Fatalf("display %q", got)
	}
}

func TestChordParseRejections(t *testing.T) {
	for _, c := range []struct{ in, reason string }{
		{"lctrl + rctrl", ReasonModOnlySameFamily},
		{"ctrl + ", ReasonModOnlyTooFew},
	} {
		_, err := parseHotkeyErr(c.in)
		if err == nil || chordReason(err) != c.reason && c.reason != "" {
			t.Errorf("%q: err %v reason %q want %q", c.in, err, chordReason(err), c.reason)
		}
	}
	if hk, ok := ParseHotkey("lctrl + lwin"); !ok || !reflect.DeepEqual(hk.Modifiers, []string{"lctrl", "lwin"}) {
		t.Fatalf("win chord when enabled: %+v %v", hk, ok)
	}
	if hk, ok := ParseHotkey("rwin + lshift"); !ok || !reflect.DeepEqual(hk.Modifiers, []string{"lshift", "rwin"}) && !reflect.DeepEqual(hk.Modifiers, []string{"rwin", "lshift"}) {
		t.Fatalf("rwin chord: %+v %v", hk, ok)
	}
	allowWinModifierOnly = false
	defer func() { allowWinModifierOnly = true }()
	for _, in := range []string{"lctrl + lwin", "ctrl + win"} {
		if _, err := parseHotkeyErr(in); err == nil || chordReason(err) != ReasonModOnlyWinDisabled {
			t.Errorf("%q with the switch off: %v", in, err)
		}
	}
}

func TestChordStorageRoundTripAndLegacyFixtures(t *testing.T) {
	in := `{"modifiers":["lctrl","lshift"],"key":""}`
	var hk model.Hotkey
	if err := json.Unmarshal([]byte(in), &hk); err != nil || !normalizeHotkey(&hk) {
		t.Fatalf("chord record: %+v %v", hk, err)
	}
	out, _ := json.Marshal(hk)
	if string(out) != in {
		t.Fatalf("stored shape changed: %s", out)
	}
	for _, c := range []struct{ in, want string }{
		{`{"modifiers":[],"key":"rctrl"}`, `{"modifiers":[],"key":"rctrl"}`},
		{`{"modifiers":null,"key":"RCtrl"}`, `{"modifiers":[],"key":"rctrl"}`},
		{`{"modifiers":["Ctrl","Shift"],"key":"F9"}`, `{"modifiers":["ctrl","shift"],"key":"f9"}`},
		{`{"modifiers":["ctrl"],"key":"lshift"}`, `{"modifiers":["ctrl"],"key":"lshift"}`},
	} {
		var h model.Hotkey
		_ = json.Unmarshal([]byte(c.in), &h)
		if !normalizeHotkey(&h) {
			t.Fatalf("legacy %s rejected", c.in)
		}
		if h.Modifiers == nil {
			h.Modifiers = []string{}
		}
		b, _ := json.Marshal(h)
		if string(b) != c.want {
			t.Errorf("%s -> %s want %s", c.in, b, c.want)
		}
	}
	for _, bad := range []string{`{"modifiers":["ctrl"],"key":""}`, `{"modifiers":[],"key":""}`, `{"modifiers":["lctrl","rctrl"],"key":""}`} {
		var h model.Hotkey
		_ = json.Unmarshal([]byte(bad), &h)
		if normalizeHotkey(&h) {
			t.Errorf("%s must be invalid", bad)
		}
	}
}

func chordHK(mods ...string) *model.Hotkey { return &model.Hotkey{Modifiers: mods, Key: ""} }

func TestChordSaveValidationAndPersistence(t *testing.T) {
	r, p := comboRig(t, script("a", "A", "", true))
	ok := withHotkeys(script("a", "A", "", true), "toggle", chordHK("lshift", "lctrl"), nil, nil)
	if err := saveScript(t, r, ok, false); err != nil {
		t.Fatal(err)
	}
	if got := r.b.scripts[0].ToggleHotkey; got == nil || !reflect.DeepEqual(got.Modifiers, []string{"lctrl", "lshift"}) || got.Key != "" {
		t.Fatalf("persisted %+v", got)
	}
	if p.commits != 1 {
		t.Fatalf("commits %d", p.commits)
	}
	for _, c := range []struct {
		hk     *model.Hotkey
		reason string
	}{
		{chordHK("lctrl", "rctrl"), ReasonModOnlySameFamily},
		{chordHK("ctrl", "lctrl"), ReasonModOnlySameFamily},
		{chordHK("lctrl"), ReasonModOnlyTooFew},
	} {
		sc := withHotkeys(script("a", "A", "", true), "toggle", c.hk, nil, nil)
		e := wantCode(t, saveScript(t, r, sc, false), CodeHotkeyInvalid)
		if e.Field != "toggle_hotkey" || e.Reason != c.reason {
			t.Errorf("%+v: field %q reason %q want %q", c.hk, e.Field, e.Reason, c.reason)
		}
	}
	winSc := withHotkeys(script("a", "A", "", true), "toggle", chordHK("alt", "win"), nil, nil)
	if err := saveScript(t, r, winSc, false); err != nil {
		t.Fatalf("win chord save: %v", err)
	}
	allowWinModifierOnly = false
	e := wantCode(t, saveScript(t, r, winSc, false), CodeHotkeyInvalid)
	allowWinModifierOnly = true
	if e.Field != "toggle_hotkey" || e.Reason != ReasonModOnlyWinDisabled {
		t.Errorf("switch off: field %q reason %q", e.Field, e.Reason)
	}
	legacy := withHotkeys(script("a", "A", "", true), "toggle", &model.Hotkey{Modifiers: []string{"ctrl"}, Key: "lshift"}, nil, nil)
	if err := saveScript(t, r, legacy, false); err != nil {
		t.Fatalf("legacy modifier-name key must still save: %v", err)
	}
}

func TestChordOverlapConflictsInEditorSave(t *testing.T) {
	other := func(h *model.Hotkey) model.Script {
		return withHotkeys(script("b", "B", "", true), "toggle", h, nil, nil)
	}
	for _, c := range []struct {
		name       string
		theirs     *model.Hotkey
		mine       *model.Hotkey
		wantOthers bool
	}{
		{"equal", chordHK("lctrl", "lshift"), chordHK("lshift", "lctrl"), true},
		{"generic vs sided", chordHK("alt", "shift"), chordHK("lalt", "lshift"), true},
		{"sided vs generic", chordHK("lalt", "lshift"), chordHK("alt", "shift"), true},
		{"chord vs bare sided it contains", hkp("lctrl"), chordHK("lctrl", "lshift"), true},
		{"chord vs bare generic it contains", hkp("ctrl"), chordHK("lctrl", "lshift"), true},
		{"bare vs chord (reverse)", chordHK("lctrl", "lshift"), hkp("lshift"), true},
		{"vs modifier+key", hkp("f9", "ctrl", "shift"), chordHK("lctrl", "lshift"), false},
		{"disjoint sided", chordHK("rctrl", "rshift"), chordHK("lctrl", "lshift"), false},
		{"alt+shift vs alt+shift+win", chordHK("alt", "shift", "win"), chordHK("alt", "shift"), false},
		{"bare other side", hkp("rctrl"), chordHK("lctrl", "lshift"), false},
		{"bare other family", hkp("lalt"), chordHK("lctrl", "lshift"), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, _ := comboRig(t, script("a", "A", "", true), other(c.theirs))
			err := saveScript(t, r, withHotkeys(script("a", "A", "", true), "toggle", c.mine, nil, nil), false)
			if !c.wantOthers {
				if err != nil {
					t.Fatalf("no conflict expected: %v", err)
				}
				return
			}
			e := wantCode(t, err, CodeHotkeyConflict)
			if len(e.Conflicts) != 1 || e.Conflicts[0].ScriptID != "b" || e.Conflicts[0].Kind != "" {
				t.Fatalf("conflicts %+v", e.Conflicts)
			}
		})
	}
}

func TestChordSelfAndAppConflictsInEditorSave(t *testing.T) {
	r, _ := comboRig(t, script("a", "A", "", true))
	self := withHotkeys(script("a", "A", "", true), "separate", nil, chordHK("alt", "shift"), chordHK("lalt", "lshift"))
	e := wantCode(t, saveScript(t, r, self, false), CodeHotkeyConflict)
	if len(e.Conflicts) != 1 || e.Conflicts[0].Kind != ConflictSelf {
		t.Fatalf("self: %+v", e.Conflicts)
	}
	wantCode(t, saveScript(t, r, self, true), CodeHotkeyConflict)

	// the default global hotkey is the bare rctrl: a chord containing it fires it too
	app := withHotkeys(script("a", "A", "", true), "toggle", chordHK("rctrl", "lshift"), nil, nil)
	e = wantCode(t, saveScript(t, r, app, false), CodeHotkeyConflict)
	if len(e.Conflicts) != 1 || e.Conflicts[0].Kind != ConflictApp || e.Conflicts[0].Field != "global_hotkey" {
		t.Fatalf("app: %+v", e.Conflicts)
	}
	fine := withHotkeys(script("a", "A", "", true), "toggle", chordHK("lctrl", "lshift"), nil, nil)
	if err := saveScript(t, r, fine, false); err != nil {
		t.Fatalf("lctrl+lshift vs bare rctrl must not conflict: %v", err)
	}
}

func TestChordConflictsAndValidationInSettingsUpdate(t *testing.T) {
	sc := withHotkeys(script("a", "A", "", true), "toggle", chordHK("ctrl", "shift"), nil, nil)
	r, _ := comboRig(t, sc)
	_, err := r.call(t, "settings.update", `{"patch":{"global_hotkey":"lctrl + lshift"}}`)
	e := wantCode(t, err, CodeHotkeyConflict)
	if len(e.Conflicts) != 1 || e.Conflicts[0].ScriptID != "a" || e.Field != "global_hotkey" {
		t.Fatalf("got %+v field %q", e.Conflicts, e.Field)
	}
	_, err = r.call(t, "settings.update", `{"patch":{"global_hotkey":"lctrl + rctrl"}}`)
	if e := wantCode(t, err, CodeInvalidSetting); e.Reason != ReasonModOnlySameFamily || e.Field != "global_hotkey" {
		t.Fatalf("%+v", e)
	}
	allowWinModifierOnly = false
	_, err = r.call(t, "settings.update", `{"patch":{"global_hotkey":"lctrl + lwin"}}`)
	allowWinModifierOnly = true
	if e := wantCode(t, err, CodeInvalidSetting); e.Reason != ReasonModOnlyWinDisabled {
		t.Fatalf("%+v", e)
	}
	// fixed vs fixed: the overlay chord contains the bare global rctrl
	_, err = r.call(t, "settings.update", `{"patch":{"overlay_hotkey":"rctrl + lshift"}}`)
	wantCode(t, err, CodeInvalidSetting)
	// no clash: disjoint families
	if _, err = r.call(t, "settings.update", `{"patch":{"overlay_hotkey":"lalt + lshift"}}`); err != nil {
		t.Fatalf("disjoint chord must save: %v", err)
	}
	if got := r.cfg.Get().OverlayHotkey; !reflect.DeepEqual(got.Modifiers, []string{"lalt", "lshift"}) || got.Key != "" {
		t.Fatalf("persisted %+v", got)
	}
	if _, err = r.call(t, "settings.update", `{"patch":{"global_hotkey":"lctrl + lwin"}}`); err != nil {
		t.Fatalf("win chord accepted: %v", err)
	}
	_, err = r.call(t, "settings.update", `{"patch":{"overlay_hotkey":"ctrl + win"}}`)
	wantCode(t, err, CodeInvalidSetting)
}
