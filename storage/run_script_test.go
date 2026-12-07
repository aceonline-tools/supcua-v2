package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yanmad27/supcua-v2/model"
)

func TestRunScriptRowSurvivesSaveAndReload(t *testing.T) {
	dir := t.TempDir()
	st := NewScriptStore(dir)
	parent := model.Script{ID: "p", Name: "Parent", Enabled: true, RunMode: model.RunModeOnce, HotkeyMode: model.HotkeyModeToggle,
		Actions: []model.Action{
			{Type: model.ActionDelay, DelayMs: 10},
			{Type: model.ActionLoop, LoopCount: 2, Actions: []model.Action{{Type: model.ActionRunScript, ScriptID: "child-id"}}},
		}}
	if err := st.Save(parent); err != nil {
		t.Fatal(err)
	}
	got, err := NewScriptStore(dir).List()
	if err != nil || len(got) != 1 {
		t.Fatalf("list: %v %v", got, err)
	}
	if ids := model.ScriptRefs(got[0].Actions); len(ids) != 1 || ids[0] != "child-id" || got[0].Actions[1].Actions[0].Type != model.ActionRunScript {
		t.Fatalf("reloaded=%+v", got[0].Actions)
	}
}

func TestExistingFormatFileLoadsAndResavesUnchanged(t *testing.T) {
	dir := t.TempDir()
	legacy := `{"id":"x","name":"Old","enabled":true,"run_mode":"once","hotkey_mode":"toggle","actions":[{"type":"delay","ms":5},{"type":"key_press","key":"a"}]}`
	path := filepath.Join(dir, "old.json")
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	st := NewScriptStore(dir)
	list, err := st.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v %v", list, err)
	}
	if err := st.Save(list[0]); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) != 1 {
		t.Fatalf("files=%v", files)
	}
	data, _ := os.ReadFile(files[0])
	var a, b model.Script
	mustJSON(t, []byte(legacy), &a)
	mustJSON(t, data, &b)
	if len(b.Actions) != 2 || b.Actions[1].Key != "a" || b.Actions[0].ScriptID != "" {
		t.Fatalf("resaved=%s", data)
	}
	if strings.Contains(string(data), "script_id") {
		t.Fatalf("legacy file gained script_id: %s", data)
	}
}

func mustJSON(t *testing.T, data []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatal(err)
	}
}
