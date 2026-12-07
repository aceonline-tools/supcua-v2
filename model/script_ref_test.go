package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func refScript(id string, refs ...string) Script {
	s := Script{ID: id, Name: strings.ToUpper(id), RunMode: RunModeOnce}
	for _, r := range refs {
		s.Actions = append(s.Actions, Action{Type: ActionRunScript, ScriptID: r})
	}
	return s
}

func TestScriptRefsDescendsIntoBodies(t *testing.T) {
	acts := []Action{
		{Type: ActionLoop, Actions: []Action{{Type: ActionRunScript, ScriptID: "a"}}},
		{Type: ActionIfImage, ThenActions: []Action{{Type: ActionRunScript, ScriptID: "b"}}, ElseActions: []Action{{Type: ActionRunScript, ScriptID: "a"}}},
	}
	if got := strings.Join(ScriptRefs(acts), ","); got != "a,b" {
		t.Fatalf("refs=%s", got)
	}
}

func TestReferenceCycle(t *testing.T) {
	stored := []Script{refScript("a"), refScript("b", "a"), refScript("c", "b")}
	if c := ReferenceCycle(stored, refScript("d", "c")); c != nil {
		t.Fatalf("no cycle expected: %v", c)
	}
	if c := ReferenceCycle(stored, refScript("a", "a")); FormatChain(c) != "A → A" {
		t.Fatalf("self: %v", c)
	}
	if c := ReferenceCycle(stored, refScript("a", "c")); FormatChain(c) != "A → C → B → A" {
		t.Fatalf("indirect: %v", c)
	}
	if c := ReferenceCycle(stored, refScript("a", "ghost")); c != nil {
		t.Fatalf("dangling must be allowed: %v", c)
	}
	if !ScriptReaches(stored, "c", "a") || ScriptReaches(stored, "a", "c") {
		t.Fatal("reachability wrong")
	}
}

func TestRunScriptJSONRoundTripAndLegacyUnchanged(t *testing.T) {
	legacy := `{"id":"x","name":"X","enabled":true,"run_mode":"once","hotkey_mode":"toggle","actions":[{"type":"delay","ms":5},{"type":"loop","count":2,"actions":[{"type":"mouse_left_click"}]}]}`
	var s Script
	if err := json.Unmarshal([]byte(legacy), &s); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(s)
	if string(out) != legacy {
		t.Fatalf("legacy changed:\n%s\n%s", out, legacy)
	}
	s.Actions = append(s.Actions, Action{Type: ActionRunScript, ScriptID: "other"})
	out, _ = json.Marshal(s)
	var back Script
	if err := json.Unmarshal(out, &back); err != nil || back.Actions[2].ScriptID != "other" || !strings.Contains(string(out), `{"type":"run_script","script_id":"other"}`) {
		t.Fatalf("round trip: %v %s", err, out)
	}
}
