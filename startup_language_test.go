package main

import (
	"github.com/yanmad27/supcua-v2/locale"
	"os"
	"path/filepath"
	"testing"
)

func TestStartupLanguageEarlyCallSites(t *testing.T) {
	old := locale.Current()
	t.Cleanup(func() { locale.Set(old) })
	d := locale.Detector{UILanguage: func() (uint16, bool) { return 0x042A, true }}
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
