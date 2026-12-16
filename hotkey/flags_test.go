package hotkey

import (
	"testing"

	"github.com/yanmad27/supcua-v2/model"
)

func TestRegisterFlagsAlwaysNoRepeat(t *testing.T) {
	for _, c := range []struct {
		mods []string
		want uint32
	}{
		{nil, modifierNoRepeat},
		{[]string{}, modifierNoRepeat},
		{[]string{"ctrl"}, modifierCtrl | modifierNoRepeat},
		{[]string{"Ctrl", "SHIFT"}, modifierCtrl | modifierShift | modifierNoRepeat},
		{[]string{"win"}, modifierWin | modifierNoRepeat},
		{[]string{"ctrl", "alt", "shift", "win"}, 0x0F | modifierNoRepeat},
		{[]string{"ctrl", "ctrl"}, modifierCtrl | modifierNoRepeat},
	} {
		got, err := RegisterFlags(model.Hotkey{Modifiers: c.mods, Key: "f9"})
		if err != nil || got != c.want {
			t.Errorf("%v: got %#x err %v want %#x", c.mods, got, err, c.want)
		}
	}
}

func TestRegisterFlagsRejectsUnknownModifier(t *testing.T) {
	if _, err := RegisterFlags(model.Hotkey{Modifiers: []string{"ctrl", "hyper"}, Key: "f9"}); err == nil {
		t.Fatal("unknown modifier must be an error, not dropped")
	}
}

func TestHotkeysEqualNormalizesCombos(t *testing.T) {
	c := NewConflictChecker()
	a := model.Hotkey{Modifiers: []string{"Shift", "CTRL", "ctrl"}, Key: "F9"}
	b := model.Hotkey{Modifiers: []string{"ctrl", "shift"}, Key: "f9"}
	if !c.HotkeysEqual(a, b) {
		t.Fatal("case, order and duplicates must normalize")
	}
	if c.HotkeysEqual(b, model.Hotkey{Modifiers: []string{"ctrl", "shift", "win"}, Key: "f9"}) || c.HotkeysEqual(b, model.Hotkey{Key: "f9"}) {
		t.Fatal("different modifier sets are different hotkeys")
	}
}
