package model

import "encoding/json"

const (
	DefaultWaitMs  = 100
	MinWaitMs      = 1
	MaxWaitMs      = 600_000
	DefaultOtherMs = 5000
	MaxOtherMs     = 600_000
)

// EditorDefaults holds the last committed value of each kind of "ms" field in the script editor.
// A nil field means nothing is remembered and the built-in default applies.
type EditorDefaults struct {
	WaitMs     *int `json:"wait_ms,omitempty"`
	KeyDelayMs *int `json:"key_delay_ms,omitempty"`
	OtherMs    *int `json:"other_ms,omitempty"`
}

func ValidWaitMs(v int) bool     { return v >= MinWaitMs && v <= MaxWaitMs }
func ValidKeyDelayMs(v int) bool { return v >= 0 && v <= MaxKeyDelayMs }
func ValidOtherMs(v int) bool    { return v >= 0 && v <= MaxOtherMs }

func pick(p *int, ok func(int) bool, def int) int {
	if p != nil && ok(*p) {
		return *p
	}
	return def
}

func (e EditorDefaults) Wait() int     { return pick(e.WaitMs, ValidWaitMs, DefaultWaitMs) }
func (e EditorDefaults) KeyDelay() int { return pick(e.KeyDelayMs, ValidKeyDelayMs, DefaultKeyDelayMs) }
func (e EditorDefaults) Other() int    { return pick(e.OtherMs, ValidOtherMs, DefaultOtherMs) }

// UnmarshalJSON tolerates wrong types and out-of-range numbers per field: such a field is dropped
// (default applies) instead of failing the whole config load.
func (e *EditorDefaults) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	*e = EditorDefaults{}
	if json.Unmarshal(data, &raw) != nil {
		return nil
	}
	read := func(key string, ok func(int) bool) *int {
		var v *int
		if json.Unmarshal(raw[key], &v) != nil || v == nil || !ok(*v) {
			return nil
		}
		return v
	}
	e.WaitMs = read("wait_ms", ValidWaitMs)
	e.KeyDelayMs = read("key_delay_ms", ValidKeyDelayMs)
	e.OtherMs = read("other_ms", ValidOtherMs)
	return nil
}
