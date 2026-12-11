//go:build windows

package bridge

import (
	"syscall"

	"golang.org/x/sys/windows/registry"
)

var procGetKeyboardLayoutList = syscall.NewLazyDLL("user32.dll").NewProc("GetKeyboardLayoutList")

func osLayoutSwitch() []string {
	n, _, _ := procGetKeyboardLayoutList.Call(0, 0)
	values := map[string]string{}
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Keyboard Layout\Toggle`, registry.QUERY_VALUE); err == nil {
		defer k.Close()
		for _, name := range []string{"Language Hotkey", "Layout Hotkey", "Hotkey"} {
			if v, _, err := k.GetStringValue(name); err == nil {
				values[name] = v
			}
		}
	}
	return resolveLayoutSwitch(values, int(n))
}
