//go:build !windows

package hotkey

import (
	"fmt"

	"github.com/yanmad27/supcua-v2/model"
)

type HotkeyCallback func(hotkeyID int, epoch uint64)

type Registration struct {
	HotkeyID int
	Hotkey   model.Hotkey
	Label    string
}

type Manager struct{}

func NewManager() *Manager { return &Manager{} }

func (hotkeyManager *Manager) Register(hotkey model.Hotkey, callback HotkeyCallback) (int, error) {
	return 0, fmt.Errorf("hotkeys only supported on Windows")
}

func (hotkeyManager *Manager) Unregister(hotkeyID int) error {
	return fmt.Errorf("hotkeys only supported on Windows")
}

func (hotkeyManager *Manager) ListenForHotkeys() {}

func (hotkeyManager *Manager) SetSuspended(bool) {}

func (hotkeyManager *Manager) SetEpochSource(func() uint64) {}

func (hotkeyManager *Manager) SetInputBlocked(bool) {}

func (hotkeyManager *Manager) ObserveKey(vk, scan, flags uint32, down bool) {}

func (hotkeyManager *Manager) ModifierHeldByUser(vk uint32) (held, known bool) { return false, false }

func (hotkeyManager *Manager) SetChordHealthObserver(func(string)) {}

func (hotkeyManager *Manager) StartPreview() {}

func (hotkeyManager *Manager) StopPreview() {}

func (hotkeyManager *Manager) SetPreview(int, Preview) bool { return false }

func SetAcceptInjected(bool) {}

// RegisterChord is the modifier-only seam; the hook transport is not present on this platform.
func (hotkeyManager *Manager) RegisterChord(model.Hotkey, HotkeyCallback) (int, error) {
	return 0, ErrChordUnsupported
}
