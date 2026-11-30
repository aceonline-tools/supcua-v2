package main

import (
	"github.com/yanmad27/supcua-v2/locale"
	"github.com/yanmad27/supcua-v2/model"
)

// startupLanguage also covers the early Already Running path, before config services exist.
func startupLanguage(dir string, selftest bool, override string, detector locale.Detector) locale.Locale {
	if l, ok := locale.Parse(override); ok {
		return l
	}
	if selftest {
		return locale.EN
	}
	return locale.Early(dir, detector)
}

// configureStartupLanguage persists only inside the selftest's disposable fixture directory.
// A normal launch applies -lang for this process, including when config is read-only.
func configureStartupLanguage(config interface {
	Get() model.AppConfig
	Update(func(*model.AppConfig)) error
}, selftest bool, override string, detector locale.Detector) error {
	lang := locale.Resolve(config.Get().Language, detector)
	if selftest {
		lang = locale.EN
	}
	if chosen, ok := locale.Parse(override); ok {
		lang = chosen
	}
	if selftest {
		if err := config.Update(func(c *model.AppConfig) { c.Language = string(lang) }); err != nil {
			return err
		}
	}
	locale.Set(lang)
	return nil
}
