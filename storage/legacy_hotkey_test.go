package storage

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/yanmad27/supcua-v2/model"
)

// Pre-combo records: the {modifiers,key} shape has not changed since the first release, so old
// files carry a missing, null or empty modifiers list and a single key.
func TestLegacySingleKeyRecordsLoadAndResaveUnchanged(t *testing.T) {
	dir := t.TempDir()
	raw := `{"id":"old","name":"Old","enabled":true,"run_mode":"once","hotkey_mode":"separate",` +
		`"toggle_hotkey":{"key":"f5"},"start_hotkey":{"modifiers":null,"key":"rctrl"},"stop_hotkey":{"modifiers":[],"key":"f6"},"actions":[]}`
	if err := os.WriteFile(filepath.Join(dir, "old.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	st := NewScriptStore(dir)
	list, err := st.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v %v", list, err)
	}
	sc := list[0]
	if sc.ToggleHotkey.Key != "f5" || len(sc.ToggleHotkey.Modifiers) != 0 || sc.StartHotkey.Key != "rctrl" || sc.StopHotkey.Key != "f6" {
		t.Fatalf("legacy hotkeys changed: %+v %+v %+v", sc.ToggleHotkey, sc.StartHotkey, sc.StopHotkey)
	}
	if err := st.Save(sc); err != nil {
		t.Fatal(err)
	}
	again, err := st.List()
	if err != nil || len(again) != 1 || !reflect.DeepEqual(again[0].ToggleHotkey.Key, "f5") || again[0].StartHotkey.Key != "rctrl" {
		t.Fatalf("resave: %+v %v", again, err)
	}
}

func TestComboRecordRoundTrips(t *testing.T) {
	st := NewScriptStore(t.TempDir())
	hk := &model.Hotkey{Modifiers: []string{"ctrl", "alt", "shift", "win"}, Key: "f9"}
	sc := model.Script{ID: "c", Name: "Combo", Enabled: true, RunMode: model.RunModeOnce, HotkeyMode: model.HotkeyModeToggle, ToggleHotkey: hk, Actions: []model.Action{}}
	if err := st.Save(sc); err != nil {
		t.Fatal(err)
	}
	list, err := st.List()
	if err != nil || len(list) != 1 || !reflect.DeepEqual(list[0].ToggleHotkey, hk) {
		t.Fatalf("got %+v %v", list, err)
	}
}
