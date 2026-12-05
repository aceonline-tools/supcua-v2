package model

import (
	"encoding/json"
	"testing"
	"time"
)

func TestOldConfigLoadsWithAutoActiveOff(t *testing.T) {
	loadedConfig := DefaultConfig()
	if err := json.Unmarshal([]byte(`{"scripts_dir":"./s","key_press_duration_ms":5}`), &loadedConfig); err != nil {
		t.Fatal(err)
	}
	if loadedConfig.AutoActiveEnabled || loadedConfig.AutoActiveProcessName != "" {
		t.Fatalf("auto active should be off and unnamed, got %+v", loadedConfig)
	}
	if loadedConfig.KeyPressDurationMs != 5 {
		t.Fatal("existing keys must still load")
	}
}

func TestAutoActiveConfigRoundTrip(t *testing.T) {
	original := DefaultConfig()
	original.AutoActiveEnabled = true
	original.AutoActiveProcessName = "game.exe"
	encoded, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	decoded := DefaultConfig()
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.AutoActiveEnabled || decoded.AutoActiveProcessName != "game.exe" {
		t.Fatalf("round trip lost fields: %+v", decoded)
	}
}

func TestInterScriptDelay_AbsentFieldLoadsDefault(t *testing.T) {
	cfg := DefaultConfig()
	if err := json.Unmarshal([]byte(`{"scripts_dir":"./s","key_press_duration_ms":5}`), &cfg); err != nil {
		t.Fatal(err)
	}
	if got := cfg.InterScriptDelay(); got != 100*time.Millisecond {
		t.Fatalf("absent field = %v, want 100ms", got)
	}
}

func TestInterScriptDelay_ExplicitZeroSurvivesRoundTrip(t *testing.T) {
	zero := 0
	data, err := json.Marshal(AppConfig{InterScriptDelayMs: &zero})
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.InterScriptDelayMs == nil || cfg.InterScriptDelay() != 0 {
		t.Fatalf("explicit 0 collapsed: %v (%s)", cfg.InterScriptDelayMs, data)
	}
}

func TestInterScriptDelay_Clamped(t *testing.T) {
	for in, want := range map[int]time.Duration{-5: 0, 250: 250 * time.Millisecond, 999999: 60 * time.Second} {
		v := in
		if got := (AppConfig{InterScriptDelayMs: &v}).InterScriptDelay(); got != want {
			t.Fatalf("%d -> %v, want %v", in, got, want)
		}
	}
}
