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

func TestEachUserPathSetsAndClearsOverride(t *testing.T) {
	paths := map[string]func(c *Controller){
		"toggle (tray/emergency)": func(c *Controller) { c.ToggleGlobalStatus() },
		"hotkey":                  func(c *Controller) { c.ToggleGlobalFromHotkey(0) },
		"setter (UI)":             func(c *Controller) { c.SetGlobalActive(!c.IsGlobalActive()) },
	}
	for name, flip := range paths {
		t.Run(name, func(t *testing.T) {
			c := NewController(nil, nil, nil, nil)
			flip(c)
			if c.IsGlobalActive() || c.SetGlobalActiveAuto(true) || c.IsGlobalActive() {
				t.Fatal("user off must set the override")
			}
			flip(c)
			if !c.IsGlobalActive() {
				t.Fatal("user on failed")
			}
			if !c.SetGlobalActiveAuto(false) || !c.SetGlobalActiveAuto(true) || !c.IsGlobalActive() {
				t.Fatal("user on must clear the override so auto-active resumes")
			}
		})
	}
}

func TestCancelDoesNotWaitOnPersistence(t *testing.T) {
	paths := map[string]func(c *Controller){
		"toggle": func(c *Controller) { c.ToggleGlobalStatus() },
		"hotkey": func(c *Controller) { c.ToggleGlobalFromHotkey(0) },
		"setter": func(c *Controller) { c.SetGlobalActive(false) },
	}
	for name, off := range paths {
		t.Run(name, func(t *testing.T) {
			c, sim := newCtl(t)
			release := make(chan struct{})
			c.RestoreManualOff(false, func(bool) error { <-release; return nil })
			c.StartScript(infinite("a", false))
			eventually(t, "a iterating", func() bool { return sim.count("run:a") >= 2 })

			done := make(chan struct{})
			go func() { off(c); close(done) }()
			t.Cleanup(func() { close(release); <-done })
			eventually(t, "script cancelled while persist is blocked", func() bool {
				return c.Snapshot().RunningScriptName == ""
			})
			select {
			case <-done:
				t.Fatal("persist callback was not blocked")
			default:
			}
		})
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
	cleared, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cleared.RunnerManualOff {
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
