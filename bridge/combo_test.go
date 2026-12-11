package bridge

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/yanmad27/supcua-v2/model"
)

type fakeTx struct {
	p *reserverHotkeys
}

func (t fakeTx) Commit() { t.p.commits++ }
func (t fakeTx) Abort()  { t.p.aborts++ }

// reserverHotkeys is a HotkeySet whose Reserve refuses combos listed in busy.
type reserverHotkeys struct {
	fakeHotkeys
	busy            map[string]bool
	err             error
	reserved        [][]model.Script
	commits, aborts int
}

func (p *reserverHotkeys) Reserve(next []model.Script) (HotkeyTx, error) {
	p.reserved = append(p.reserved, next)
	if p.err != nil {
		return nil, p.err
	}
	for _, s := range next {
		for _, f := range activeHotkeyFields(s) {
			if f.hotkey != nil && s.Enabled && p.busy[DisplayHotkey(*f.hotkey)] {
				return nil, &ReserveError{ScriptID: s.ID, Field: f.name, Err: errors.New("held by another app")}
			}
		}
	}
	return fakeTx{p}, nil
}

func comboRig(t *testing.T, sc ...model.Script) (*rig, *reserverHotkeys) {
	r := newRig(t, sc...)
	p := &reserverHotkeys{busy: map[string]bool{}}
	r.b.d.Hotkeys = p
	return r, p
}

var comboSessions = map[*rig]string{}

func saveScript(t *testing.T, r *rig, sc model.Script, override bool) error {
	sid, ok := comboSessions[r]
	if !ok {
		sid, _ = openEditor(t, r, sc.ID)
		comboSessions[r] = sid
	}
	_, err := r.call(t, "editor.save", mustJSON(map[string]any{"sessionId": sid, "script": sc, "overrideConflicts": override}))
	return err
}

func withHotkeys(sc model.Script, mode string, toggle, start, stop *model.Hotkey) model.Script {
	sc.HotkeyMode, sc.ToggleHotkey, sc.StartHotkey, sc.StopHotkey = mode, toggle, start, stop
	return sc
}

func hkp(key string, mods ...string) *model.Hotkey {
	if mods == nil {
		mods = []string{}
	}
	return &model.Hotkey{Modifiers: mods, Key: key}
}

func TestCombosNormalizeAndRoundTrip(t *testing.T) {
	for _, c := range []struct {
		in   string
		want model.Hotkey
	}{
		{"Shift + CTRL + F9", model.Hotkey{Modifiers: []string{"ctrl", "shift"}, Key: "f9"}},
		{"win+alt+1", model.Hotkey{Modifiers: []string{"alt", "win"}, Key: "1"}},
		{"ctrl+alt+shift+win+a", model.Hotkey{Modifiers: []string{"ctrl", "alt", "shift", "win"}, Key: "a"}},
		{"RCtrl", model.Hotkey{Key: "rctrl"}},
		{"f5", model.Hotkey{Key: "f5"}},
	} {
		got, ok := ParseHotkey(c.in)
		if !ok || got.Key != c.want.Key || !(len(got.Modifiers) == 0 && len(c.want.Modifiers) == 0 || reflect.DeepEqual(got.Modifiers, c.want.Modifiers)) {
			t.Errorf("%q: got %+v ok=%v want %+v", c.in, got, ok, c.want)
			continue
		}
		again, ok := ParseHotkey(DisplayHotkey(got))
		if !ok || DisplayHotkey(again) != DisplayHotkey(got) {
			t.Errorf("%q does not round-trip: %+v", c.in, again)
		}
	}
	for _, bad := range []string{"hyper+f9", "ctrl+ctrl+f9", "ctrl+ + f9", "ctrl+banana", "ctrl+"} {
		if _, ok := ParseHotkey(bad); ok {
			t.Errorf("%q must be rejected", bad)
		}
	}
}

func TestUnknownModifierRejectedOnScriptSave(t *testing.T) {
	r, _ := comboRig(t, script("a", "A", "", true))
	sc := withHotkeys(script("a", "A", "", true), "toggle", &model.Hotkey{Modifiers: []string{"hyper"}, Key: "f9"}, nil, nil)
	e := wantCode(t, saveScript(t, r, sc, false), CodeHotkeyInvalid)
	if e.Field != "toggle_hotkey" {
		t.Fatalf("field %q", e.Field)
	}
}

func TestLegacySingleKeyRecordLoadsAndSavesUnchanged(t *testing.T) {
	legacy := `{"modifiers":null,"key":"F5"}`
	var hk model.Hotkey
	if err := json.Unmarshal([]byte(legacy), &hk); err != nil {
		t.Fatal(err)
	}
	if !normalizeHotkey(&hk) || hk.Key != "f5" || len(hk.Modifiers) != 0 {
		t.Fatalf("legacy record: %+v", hk)
	}
	out, _ := json.Marshal(model.Hotkey{Modifiers: []string{}, Key: "f5"})
	if string(out) != `{"modifiers":[],"key":"f5"}` {
		t.Fatalf("stored shape changed: %s", out)
	}
}

func TestSameScriptDuplicateFieldsConflict(t *testing.T) {
	r, _ := comboRig(t, script("a", "A", "", true))
	sc := withHotkeys(script("a", "A", "", true), "separate", nil, hkp("f9", "ctrl", "shift"), hkp("F9", "shift", "ctrl"))
	e := wantCode(t, saveScript(t, r, sc, false), CodeHotkeyConflict)
	if len(e.Conflicts) != 1 || e.Conflicts[0].Kind != ConflictSelf || e.Conflicts[0].ScriptID != "a" || e.Field != "stop_hotkey" {
		t.Fatalf("got field %q conflicts %+v", e.Field, e.Conflicts)
	}
	wantCode(t, saveScript(t, r, sc, true), CodeHotkeyConflict) // override cannot clear its own field
}

func TestScriptVsFixedHotkeyConflict(t *testing.T) {
	r, _ := comboRig(t, script("a", "A", "", true))
	sc := withHotkeys(script("a", "A", "", true), "toggle", hkp("o", "ctrl"), nil, nil) // default overlay hotkey
	e := wantCode(t, saveScript(t, r, sc, false), CodeHotkeyConflict)
	if len(e.Conflicts) != 1 || e.Conflicts[0].Kind != ConflictApp || e.Conflicts[0].Field != "overlay_hotkey" {
		t.Fatalf("conflicts %+v", e.Conflicts)
	}
	wantCode(t, saveScript(t, r, sc, true), CodeHotkeyConflict)
}

func TestScriptVsOtherScriptNormalizedEqual(t *testing.T) {
	other := withHotkeys(script("b", "B", "", true), "toggle", hkp("f9", "ctrl", "alt"), nil, nil)
	r, _ := comboRig(t, script("a", "A", "", true), other)
	sc := withHotkeys(script("a", "A", "", true), "toggle", hkp("F9", "Alt", "CTRL"), nil, nil)
	e := wantCode(t, saveScript(t, r, sc, false), CodeHotkeyConflict)
	if len(e.Conflicts) != 1 || e.Conflicts[0].ScriptID != "b" || e.Conflicts[0].Kind != "" {
		t.Fatalf("conflicts %+v", e.Conflicts)
	}
}

func TestOSRefusalRejectsSaveBeforePersistAndKeepsPreviousValue(t *testing.T) {
	old := withHotkeys(script("a", "A", "", true), "toggle", hkp("f8", "ctrl"), nil, nil)
	r, p := comboRig(t, old)
	p.busy["win + f9"] = true
	next := withHotkeys(script("a", "A", "", true), "toggle", hkp("f9", "win"), nil, nil)
	e := wantCode(t, saveScript(t, r, next, false), CodeHotkeyRegisterFail)
	if e.Field != "toggle_hotkey" {
		t.Fatalf("field %q", e.Field)
	}
	if got := r.b.scripts[0]; got.ToggleHotkey == nil || got.ToggleHotkey.Key != "f8" {
		t.Fatalf("previous binding lost: %+v", got.ToggleHotkey)
	}
	if len(r.store.queued) != 0 || p.commits != 0 || len(p.lists) != 0 {
		t.Fatalf("nothing may be persisted or synced: queued %d commits %d syncs %d", len(r.store.queued), p.commits, len(p.lists))
	}
}

func TestReservationCommitsAfterPersistAndAbortsWhenPersistFails(t *testing.T) {
	r, p := comboRig(t, script("a", "A", "", true))
	ok := withHotkeys(script("a", "A", "", true), "toggle", hkp("f9", "alt"), nil, nil)
	if err := saveScript(t, r, ok, false); err != nil || p.commits != 1 || p.aborts != 0 {
		t.Fatalf("err %v commits %d aborts %d", err, p.commits, p.aborts)
	}
	r.store.failIDs = map[string]bool{"a": true}
	again := withHotkeys(script("a", "A", "", true), "toggle", hkp("f10", "alt"), nil, nil)
	if err := saveScript(t, r, again, false); err == nil {
		t.Fatal("a failed disk write must fail the save")
	}
	if p.commits != 1 || p.aborts != 1 {
		t.Fatalf("a failed persist must release the reservation: commits %d aborts %d", p.commits, p.aborts)
	}
}

func TestFixedHotkeyVsScriptHotkeyConflictInSettings(t *testing.T) {
	sc := withHotkeys(script("a", "A", "", true), "toggle", hkp("f9", "ctrl", "shift"), nil, nil)
	r, _ := comboRig(t, sc)
	_, err := r.call(t, "settings.update", `{"patch":{"global_hotkey":"Shift + Ctrl + F9"}}`)
	e := wantCode(t, err, CodeHotkeyConflict)
	if len(e.Conflicts) != 1 || e.Conflicts[0].ScriptID != "a" || e.Field != "global_hotkey" {
		t.Fatalf("got %+v field %q", e.Conflicts, e.Field)
	}
	if r.cfg.Get().GlobalHotkey.Key != "rctrl" {
		t.Fatal("persisted value changed")
	}
}

func TestHotkeyFailuresAreInState(t *testing.T) {
	r, _ := comboRig(t)
	f := HotkeyFailure{Kind: "script", ScriptID: "a", Name: "A", Field: "toggle_hotkey", Hotkey: *hkp("f9", "win"), Display: "win + f9", Code: CodeHotkeyRegisterFail}
	r.b.SetHotkeyFailures([]HotkeyFailure{f})
	if got := r.b.currentState().HotkeyFailures; !reflect.DeepEqual(got, []HotkeyFailure{f}) {
		t.Fatalf("state %+v", got)
	}
	r.b.SetHotkeyFailures(nil)
	if len(r.b.currentState().HotkeyFailures) != 0 {
		t.Fatal("not cleared")
	}
}

type reserveHost struct {
	*fakeHost
	reserved []map[string]model.Hotkey
	err      error
	tx       *countTx
}

type countTx struct{ commits, aborts int }

func (t *countTx) Commit() { t.commits++ }
func (t *countTx) Abort()  { t.aborts++ }

func (h *reserveHost) ReserveFixed(c map[string]model.Hotkey) (HotkeyTx, error) {
	h.reserved = append(h.reserved, c)
	if h.err != nil {
		return nil, h.err
	}
	h.tx = &countTx{}
	return h.tx, nil
}

func TestSettingsSwapOfTwoFixedHotkeysIsOneReservationCommittedAfterPersist(t *testing.T) {
	r, _ := comboRig(t)
	h := &reserveHost{fakeHost: r.host}
	r.b.d.Host = h
	cfg := r.cfg.Get()
	patch := `{"patch":{"global_hotkey":"` + DisplayHotkey(cfg.OverlayHotkey) + `","overlay_hotkey":"` + DisplayHotkey(cfg.GlobalHotkey) + `"}}`
	if _, err := r.call(t, "settings.update", patch); err != nil {
		t.Fatal(err)
	}
	if len(h.reserved) != 1 || len(h.reserved[0]) != 2 || len(r.host.rebinds) != 0 || h.tx.commits != 1 || h.tx.aborts != 0 {
		t.Fatalf("reserved %+v rebinds %v tx %+v", h.reserved, r.host.rebinds, h.tx)
	}
	if got := r.cfg.Get(); got.GlobalHotkey.Key != "o" || got.OverlayHotkey.Key != "rctrl" {
		t.Fatalf("persisted %+v %+v", got.GlobalHotkey, got.OverlayHotkey)
	}
}

func TestSettingsPersistFailureAbortsTheReservationAndKeepsTheOldValues(t *testing.T) {
	r, _ := comboRig(t)
	h := &reserveHost{fakeHost: r.host}
	r.b.d.Host = h
	r.per.fail = true
	_, err := r.call(t, "settings.update", `{"patch":{"global_hotkey":"ctrl + f9"}}`)
	wantCode(t, err, CodeSaveFailed)
	if h.tx == nil || h.tx.aborts != 1 || h.tx.commits != 0 {
		t.Fatalf("tx %+v", h.tx)
	}
	if r.cfg.Get().GlobalHotkey.Key != "rctrl" {
		t.Fatal("persisted value changed")
	}
}

func TestSettingsRefusalAndBusyAreStructured(t *testing.T) {
	r, _ := comboRig(t)
	h := &reserveHost{fakeHost: r.host, err: &ReserveError{Field: "global_hotkey", Err: errors.New("taken")}}
	r.b.d.Host = h
	_, err := r.call(t, "settings.update", `{"patch":{"global_hotkey":"ctrl + f9"}}`)
	wantCode(t, err, CodeHotkeyRegisterFail)
	h.err = ErrHotkeyBusy
	_, err = r.call(t, "settings.update", `{"patch":{"global_hotkey":"ctrl + f9"}}`)
	wantCode(t, err, CodeBusy)
}

func TestScriptSaveWhileAnotherReservationIsOpenIsBusy(t *testing.T) {
	r, p := comboRig(t, script("a", "A", "", true))
	p.err = ErrHotkeyBusy
	sc := withHotkeys(script("a", "A", "", true), "toggle", hkp("f9", "alt"), nil, nil)
	wantCode(t, saveScript(t, r, sc, false), CodeBusy)
	if len(r.store.queued) != 0 {
		t.Fatal("nothing may be persisted")
	}
}
