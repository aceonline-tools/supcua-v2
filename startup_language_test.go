package main

import (
	"errors"
	"github.com/yanmad27/supcua-v2/locale"
	"github.com/yanmad27/supcua-v2/model"
	"os"
	"path/filepath"
	"testing"
)

func TestStartupLanguageEarlyCallSites(t *testing.T) {
	old := locale.Current()
	t.Cleanup(func() { locale.Set(old) })
	d := locale.Detector{UILanguage: func() (uint16, bool) { return 0x0409, true }}
	for _, tc := range []struct {
		name, config string
		want         locale.Locale
	}{
		{"vi", `{"language":"vi"}`, locale.VI}, {"en", `{"language":"en"}`, locale.EN},
		{"missing", "", locale.VI}, {"corrupt", "{", locale.VI},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.config != "" {
				if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(tc.config), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if got := startupLanguage(dir, false, "", d); got != tc.want {
				t.Fatalf("early boxes: %s want %s", got, tc.want)
			}
			if got := startupLanguage(dir, true, "", d); got != locale.EN {
				t.Fatalf("selftest must force English: %s", got)
			}
			if got := startupLanguage(dir, true, "vi", d); got != locale.VI {
				t.Fatalf("explicit override: %s", got)
			}
			if got := startupLanguage(dir, false, "en", d); got != locale.EN {
				t.Fatalf("explicit English: %s", got)
			}
		})
	}
}

type startupLanguageConfigFake struct {
	cfg    model.AppConfig
	writes int
	err    error
}

func (c *startupLanguageConfigFake) Get() model.AppConfig { return c.cfg }
func (c *startupLanguageConfigFake) Update(f func(*model.AppConfig)) error {
	c.writes++
	if c.err != nil {
		return c.err
	}
	f(&c.cfg)
	return nil
}

func TestProductionLanguageOverrideIsSessionOnly(t *testing.T) {
	old := locale.Current()
	defer locale.Set(old)
	for _, readOnly := range []bool{false, true} {
		c := &startupLanguageConfigFake{cfg: model.AppConfig{Language: "en"}}
		if readOnly {
			c.err = errors.New("read-only config")
		}
		err := configureStartupLanguage(c, false, "vi", locale.Detector{})
		if err != nil || c.writes != 0 || c.cfg.Language != "en" || locale.Current() != locale.VI {
			t.Fatalf("readOnly=%v err=%v writes=%d persisted=%s current=%s", readOnly, err, c.writes, c.cfg.Language, locale.Current())
		}
	}
}
func TestSelftestLanguageOverridePersistsOnlyFixture(t *testing.T) {
	old := locale.Current()
	defer locale.Set(old)
	for _, tc := range []struct {
		override string
		want     locale.Locale
	}{{"", locale.EN}, {"vi", locale.VI}} {
		c := &startupLanguageConfigFake{cfg: model.AppConfig{Language: "vi"}}
		if err := configureStartupLanguage(c, true, tc.override, locale.Detector{}); err != nil {
			t.Fatal(err)
		}
		if c.writes != 1 || c.cfg.Language != string(tc.want) || locale.Current() != tc.want {
			t.Fatalf("override=%s config=%+v current=%s", tc.override, c, locale.Current())
		}
	}
}

func TestProductionStartupDoesNotPersistLanguage(t *testing.T) {
	old := locale.Current()
	t.Cleanup(func() { locale.Set(old) })
	for _, windowsLanguage := range []uint16{0x0409, 0x042A} {
		for _, saved := range []string{"", "unknown", "en", "vi"} {
			c := &startupLanguageConfigFake{cfg: model.AppConfig{Language: saved}, err: errors.New("read-only config")}
			d := locale.Detector{UILanguage: func() (uint16, bool) { return windowsLanguage, true }}
			if err := configureStartupLanguage(c, false, "", d); err != nil {
				t.Fatal(err)
			}
			want := locale.VI
			if saved == "en" {
				want = locale.EN
			}
			if c.writes != 0 || c.cfg.Language != saved || locale.Current() != want {
				t.Fatalf("Windows=%x saved=%q writes=%d persisted=%q current=%s want=%s", windowsLanguage, saved, c.writes, c.cfg.Language, locale.Current(), want)
			}
		}
	}
}
