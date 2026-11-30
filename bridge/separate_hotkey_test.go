package bridge

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/yanmad27/supcua-v2/model"
	"github.com/yanmad27/supcua-v2/storage"
)

func TestSeparateArrowHotkeysSaveAndReopen(t *testing.T) {
	for _, pair := range [][2]string{{"UP", "DOWN"}, {"LEFT", "RIGHT"}} {
		t.Run(pair[0], func(t *testing.T) {
			sc := script("s1", "Arrows", "", true)
			r := newRig(t, sc)
			sid, _ := openEditor(t, r, "s1")
			sc.HotkeyMode = model.HotkeyModeSeparate
			sc.ToggleHotkey = nil
			sc.StartHotkey = &model.Hotkey{Key: pair[0]}
			sc.StopHotkey = &model.Hotkey{Key: pair[1]}
			raw, _ := json.Marshal(map[string]any{"sessionId": sid, "script": sc})
			saved := r.mustCall(t, "editor.save", string(raw))
			r.mustCall(t, "editor.close", `{"sessionId":"`+sid+`","autosave":false}`)
			_, reopened := openEditor(t, r, "s1")
			for _, field := range []string{"start_hotkey", "stop_hotkey"} {
				if reopened[field].(map[string]any)["key"] != saved["script"].(map[string]any)[field].(map[string]any)["key"] {
					t.Fatalf("%s changed on reopen", field)
				}
			}
		})
	}
}

// Derive the sweep from the actual Windows capture table, including its generated ranges.
func TestCapturedHotkeysParseFormatSaveReload(t *testing.T) {
	source, err := os.ReadFile("../ui/keynames_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	table := strings.Split(strings.Split(strings.ReplaceAll(string(source), "\r\n", "\n"), "m := map[uint32]string{")[1], "\n\t}")[0]
	keys := []string{}
	for _, m := range regexp.MustCompile("0x[0-9A-Fa-f]+: (\"[^\"]*\"|`[^`]*`)").FindAllStringSubmatch(table, -1) {
		k, e := strconv.Unquote(m[1])
		if e != nil {
			t.Fatal(e)
		}
		keys = append(keys, k)
	}
	for c := 'a'; c <= 'z'; c++ {
		keys = append(keys, string(c))
	}
	for c := '0'; c <= '9'; c++ {
		keys = append(keys, string(c))
	}
	for i := 1; i <= 12; i++ {
		keys = append(keys, fmt.Sprintf("f%d", i))
	}
	if len(keys) != 74 {
		t.Fatalf("capture vocabulary changed: %d keys; review sweep", len(keys))
	}
	// Settings capture also emits bare sided Ctrl, Shift and Alt taps.
	keys = append(keys, "lctrl", "rctrl", "lshift", "rshift", "lalt", "ralt")
	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			for _, mods := range [][]string{{}, {"ctrl", "alt", "shift"}} {
				hk, ok := ParseHotkey(DisplayHotkey(model.Hotkey{Key: key, Modifiers: mods}))
				if !ok {
					t.Fatalf("captured %q does not parse", key)
				}
				sc := script("sweep", "Capture sweep", "", true)
				sc.ToggleHotkey = &hk
				if e := validateScript(&sc, knownActionTypes()); e != nil {
					t.Fatal(e)
				}
				r := newRig(t, sc)
				sid, _ := openEditor(t, r, sc.ID)
				r.mustCall(t, "editor.save", mustJSON(map[string]any{"sessionId": sid, "script": sc}))
				store := storage.NewScriptStore(t.TempDir())
				if e := store.Save(sc); e != nil {
					t.Fatal(e)
				}
				loaded, e := store.List()
				if e != nil || len(loaded) != 1 {
					t.Fatalf("reload: %v, %v", loaded, e)
				}
				if !reflect.DeepEqual(loaded[0].ToggleHotkey, &hk) {
					t.Fatalf("changed: %+v -> %+v", hk, loaded[0].ToggleHotkey)
				}
			}
		})
	}
	for _, alias := range []string{"Up", "UP", "ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight"} {
		if _, ok := ParseHotkey(alias); !ok {
			t.Errorf("alias %q rejected", alias)
		}
	}
}

func TestInvalidHotkeyNamesField(t *testing.T) {
	for _, field := range []string{"toggle_hotkey", "start_hotkey", "stop_hotkey"} {
		sc := script("s1", "Invalid", "", true)
		bad := &model.Hotkey{Key: "unusable"}
		switch field {
		case "toggle_hotkey":
			sc.ToggleHotkey = bad
		case "start_hotkey":
			sc.StartHotkey = bad
		case "stop_hotkey":
			sc.StopHotkey = bad
		}
		e := validateScript(&sc, knownActionTypes())
		if e == nil || e.Code != CodeHotkeyInvalid || e.Field != field {
			t.Fatalf("%s: %+v", field, e)
		}
	}
}
