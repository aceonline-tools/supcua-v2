package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/yanmad27/supcua-v2/storage"
)

func TestManualOffBlocksAutoOn(t *testing.T) {
	c := NewController(nil, nil, nil, nil)
	c.SetGlobalActive(false)
	if c.SetGlobalActiveAuto(true) || c.IsGlobalActive() {
		t.Fatal("auto-active re-enabled after a manual off")
	}
	c.SetGlobalActiveAuto(false)
	if c.SetGlobalActiveAuto(true) || c.IsGlobalActive() {
		t.Fatal("override must survive auto transitions")
	}
}

func TestManualOnClearsOverride(t *testing.T) {
	c := NewController(nil, nil, nil, nil)
	c.SetGlobalActive(false)
	c.SetGlobalActive(true)
	if !c.SetGlobalActiveAuto(false) || c.IsGlobalActive() {
		t.Fatal("auto off should apply after a manual on")
	}
	if !c.SetGlobalActiveAuto(true) || !c.IsGlobalActive() {
		t.Fatal("auto on should apply once the override is cleared")
	}
}

func TestAutoOffDoesNotCreateOverride(t *testing.T) {
	c := NewController(nil, nil, nil, nil)
	c.SetGlobalActiveAuto(false)
	if c.IsGlobalActive() {
		t.Fatal("auto off did not apply")
	}
	if !c.SetGlobalActiveAuto(true) || !c.IsGlobalActive() {
		t.Fatal("auto off created a manual override")
	}
}

func TestToggleAndHotkeyPathsSetAndClearOverride(t *testing.T) {
	c := NewController(nil, nil, nil, nil)
	c.ToggleGlobalStatus()
	if c.SetGlobalActiveAuto(true) {
		t.Fatal("toggle off (tray/emergency) must set the override")
	}
	c.ToggleGlobalStatus()
	if !c.IsGlobalActive() {
		t.Fatal("toggle on failed")
	}
	c.ToggleGlobalFromHotkey(0)
	if c.IsGlobalActive() || c.SetGlobalActiveAuto(true) {
		t.Fatal("hotkey off must set the override")
	}
	c.ToggleGlobalFromHotkey(0)
	if !c.IsGlobalActive() {
		t.Fatal("hotkey on must clear the override")
	}
	if !c.SetGlobalActiveAuto(false) || !c.SetGlobalActiveAuto(true) {
		t.Fatal("auto should drive freely after a manual on")
	}
}

func persistTo(store *storage.ConfigStore) func(bool) error {
	return func(v bool) error {
		cfg, err := store.Load()
		if err != nil {
			return err
		}
		cfg.RunnerManualOff = v
		return store.Save(cfg)
	}
}

func TestManualOffSurvivesRestart(t *testing.T) {
	store := storage.NewConfigStore(filepath.Join(t.TempDir(), "config.json"))
	c1 := NewController(nil, nil, nil, nil)
	c1.RestoreManualOff(false, persistTo(store))
	c1.SetGlobalActive(false)
	if cfg, _ := store.Load(); !cfg.RunnerManualOff {
		t.Fatal("manual off was not persisted")
	}

	cfg, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	c2 := NewController(nil, nil, nil, nil)
	c2.RestoreManualOff(cfg.RunnerManualOff, persistTo(store))
	if c2.IsGlobalActive() {
		t.Fatal("must start off with the override persisted")
	}
	if c2.SetGlobalActiveAuto(true) || c2.IsGlobalActive() {
		t.Fatal("watcher's first observation (game focused) must be suppressed")
	}
	c2.SetGlobalActive(true)
	if cfg, _ := store.Load(); cfg.RunnerManualOff {
		t.Fatal("manual on must persist the cleared override")
	}
	if !c2.SetGlobalActiveAuto(false) || !c2.SetGlobalActiveAuto(true) || !c2.IsGlobalActive() {
		t.Fatal("auto-active should drive again")
	}
}

func TestOldConfigStartsWithoutOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"scripts_dir":"./s","key_press_duration_ms":5}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := storage.NewConfigStore(path).Load()
	if err != nil {
		t.Fatal(err)
	}
	c := NewController(nil, nil, nil, nil)
	c.RestoreManualOff(cfg.RunnerManualOff, nil)
	if !c.IsGlobalActive() || cfg.RunnerManualOff {
		t.Fatal("old config must start active with no override")
	}
}

func TestSaveFailureKeepsOverride(t *testing.T) {
	c := NewController(nil, nil, nil, nil)
	c.RestoreManualOff(false, func(bool) error { return errors.New("disk full") })
	c.SetGlobalActive(false)
	if c.IsGlobalActive() || c.SetGlobalActiveAuto(true) {
		t.Fatal("in-memory override must hold when saving fails")
	}
}

func TestOverrideSavedOnlyOnChange(t *testing.T) {
	n := 0
	c := NewController(nil, nil, nil, nil)
	c.RestoreManualOff(false, func(bool) error { n++; return nil })
	c.SetGlobalActive(true)
	c.SetGlobalActiveAuto(false)
	c.SetGlobalActive(false)
	c.SetGlobalActive(false)
	c.SetGlobalActive(true)
	if n != 2 {
		t.Fatalf("saves = %d, want 2", n)
	}
}
