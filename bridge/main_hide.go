package bridge

// mainHide is the prior-state capture → hide → restore decision for the main window while the
// editor is open. Only a main window that was visible and not iconic is hidden and later shown
// again; a minimized or tray-hidden main is never touched. Guarded by windowCtl.mu.
type mainHide struct {
	wasVisible bool
	hidden     bool
}

func (m *mainHide) capture(visible bool) { m.wasVisible, m.hidden = visible, false }

// hide reports whether main must be hidden now (once per capture).
func (m *mainHide) hide() bool {
	if !m.wasVisible || m.hidden {
		return false
	}
	m.hidden = true
	return true
}

// restore reports whether main must be shown again, and clears the capture.
func (m *mainHide) restore() bool {
	show := m.wasVisible
	m.wasVisible, m.hidden = false, false
	return show
}
