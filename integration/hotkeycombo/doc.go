// Package hotkeycombo holds the Windows integration tests (SendInput, RegisterHotKey, a real
// receiver window) that prove hotkey combos fire system-wide and that a combo's script starts on the key-down and its input
// reaches the receiving window without the still-held trigger modifiers. See combo_windows_test.go.
package hotkeycombo
