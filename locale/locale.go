// Package locale is the single i18n implementation for the Go side: locale values, resolution
// (persisted, otherwise Vietnamese), the embedded message catalogue and the
// process-wide current language used by native UI (tray, MessageBox, window titles).
package locale

import (
	"strings"
	"sync/atomic"
)

type Locale string

const (
	EN Locale = "en"
	VI Locale = "vi"
)

var Supported = []Locale{EN, VI}

// Parse normalises a persisted or requested value: trimmed, lower-cased, primary subtag only.
// ok is false for anything that is not a supported language.
func Parse(s string) (Locale, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.IndexAny(s, "-_"); i >= 0 {
		s = s[:i]
	}
	for _, l := range Supported {
		if s == string(l) {
			return l, true
		}
	}
	return EN, false
}

// Resolve uses a supported saved choice, otherwise Vietnamese. The detector is retained
// for compatibility with startup callers; Windows display language never affects this policy.
func Resolve(persisted string, _ Detector) Locale {
	if l, ok := Parse(persisted); ok {
		return l
	}
	return VI
}

// Effective returns the saved choice or the Vietnamese default without persisting it.
func Effective(persisted string) Locale { return Resolve(persisted, DefaultDetector) }

var current atomic.Value

func init() { current.Store(EN) }

// Current is the language native UI renders in; Set changes it for the whole process.
func Current() Locale { return current.Load().(Locale) }

func Set(l Locale) {
	if p, ok := Parse(string(l)); ok {
		current.Store(p)
	}
}

// Params are the interpolation values of a message ({name} placeholders). "n" selects plurals.
type Params map[string]any
