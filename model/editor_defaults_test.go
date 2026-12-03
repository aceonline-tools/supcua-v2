package model

import (
	"encoding/json"
	"testing"
)

func ip(v int) *int { return &v }

func TestEditorDefaultsFallBackWhenAbsent(t *testing.T) {
	var c AppConfig
	if err := json.Unmarshal([]byte(`{"scripts_dir":"x"}`), &c); err != nil {
		t.Fatal(err)
	}
	if c.EditorDefaults.Wait() != 100 || c.EditorDefaults.KeyDelay() != 50 || c.EditorDefaults.Other() != 5000 {
		t.Fatalf("defaults = %d %d %d", c.EditorDefaults.Wait(), c.EditorDefaults.KeyDelay(), c.EditorDefaults.Other())
	}
}

func TestEditorDefaultsNullFieldsAreMissing(t *testing.T) {
	var c AppConfig
	if err := json.Unmarshal([]byte(`{"editor_defaults":{"wait_ms":null,"key_delay_ms":null,"other_ms":null}}`), &c); err != nil {
		t.Fatal(err)
	}
	if c.EditorDefaults.Wait() != 100 || c.EditorDefaults.KeyDelay() != 50 || c.EditorDefaults.Other() != 5000 {
		t.Fatalf("null must mean missing, got %d %d %d", c.EditorDefaults.Wait(), c.EditorDefaults.KeyDelay(), c.EditorDefaults.Other())
	}
	if err := json.Unmarshal([]byte(`{"editor_defaults":{"key_delay_ms":0,"other_ms":null}}`), &c); err != nil || c.EditorDefaults.KeyDelay() != 0 || c.EditorDefaults.Other() != 5000 {
		t.Fatal("an explicit 0 key delay must survive next to a null field")
	}
}

func TestEditorDefaultsRoundTrip(t *testing.T) {
	in := AppConfig{EditorDefaults: EditorDefaults{WaitMs: ip(250), KeyDelayMs: ip(0), OtherMs: ip(1200)}}
	b, _ := json.Marshal(in)
	var out AppConfig
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out.EditorDefaults.Wait() != 250 || out.EditorDefaults.KeyDelay() != 0 || out.EditorDefaults.Other() != 1200 {
		t.Fatalf("round trip lost values: %s", b)
	}
}

func TestEditorDefaultsInvalidStoredValuesFallBack(t *testing.T) {
	var c AppConfig
	raw := `{"scripts_dir":"x","editor_defaults":{"wait_ms":0,"key_delay_ms":"fast","other_ms":-3}}`
	if err := json.Unmarshal([]byte(raw), &c); err != nil || c.ScriptsDir != "x" {
		t.Fatalf("config must still load: %v", err)
	}
	if c.EditorDefaults.Wait() != 100 || c.EditorDefaults.KeyDelay() != 50 || c.EditorDefaults.Other() != 5000 {
		t.Fatal("invalid values must fall back to defaults")
	}
	if err := json.Unmarshal([]byte(`{"editor_defaults":"junk"}`), &c); err != nil {
		t.Fatalf("junk object must not fail the load: %v", err)
	}
}
