package hotkey

import (
	"fmt"
	"strings"

	"github.com/yanmad27/supcua-v2/model"
)

// RegisterHotKey fsModifiers bits.
const (
	modifierAlt      = 0x0001
	modifierCtrl     = 0x0002
	modifierShift    = 0x0004
	modifierWin      = 0x0008
	modifierNoRepeat = 0x4000
)

// ModifierFlags maps modifier names (any case) to RegisterHotKey flags. An unknown name is an
// error, never silently dropped.
func ModifierFlags(names []string) (uint32, error) {
	var flags uint32
	for _, name := range names {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "alt":
			flags |= modifierAlt
		case "ctrl":
			flags |= modifierCtrl
		case "shift":
			flags |= modifierShift
		case "win":
			flags |= modifierWin
		default:
			return 0, fmt.Errorf("unknown modifier %q", name)
		}
	}
	return flags, nil
}

// RegisterFlags returns the fsModifiers value for RegisterHotKey. MOD_NOREPEAT is added only for
// combos (at least one modifier): single-key bindings keep their legacy auto-repeat behaviour.
func RegisterFlags(hk model.Hotkey) (uint32, error) {
	flags, err := ModifierFlags(hk.Modifiers)
	if err != nil {
		return 0, err
	}
	if flags != 0 {
		flags |= modifierNoRepeat
	}
	return flags, nil
}
