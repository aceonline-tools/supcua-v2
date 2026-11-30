//go:build windows

package ui

import (
	"github.com/yanmad27/supcua-v2/bridge"
	"github.com/yanmad27/supcua-v2/hotkey"
	"github.com/yanmad27/supcua-v2/model"
	"testing"
)

func TestEveryCapturedHotkeyMapsToOriginalVirtualKey(t *testing.T) {
	for vk, key := range vkNames {
		hk, ok := bridge.ParseHotkey(bridge.DisplayHotkey(model.Hotkey{Key: key}))
		if !ok {
			t.Errorf("captured %q rejected", key)
			continue
		}
		if got := hotkey.KeyNameToVirtualKeyCode(hk.Key); got != vk {
			t.Errorf("%s: got %#x want %#x", key, got, vk)
		}
	}
}
