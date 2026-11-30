package main

import "github.com/yanmad27/supcua-v2/locale"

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
