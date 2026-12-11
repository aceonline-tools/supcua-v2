package hotkey

// PruneHeldKeys drops from the held non-modifier set every key that is not in down. It never adds
// one: a key-up lost while an elevated window had focus, or to any dropped event, would otherwise
// make a later fresh press of that key look like an auto-repeat and not cancel a gesture.
func (d *ChordDetector) PruneHeldKeys(down []uint32) {
	set := make(map[uint32]bool, len(down))
	for _, vk := range down {
		set[vk] = true
	}
	d.mu.Lock()
	for vk := range d.keys {
		if !set[vk] {
			delete(d.keys, vk)
		}
	}
	d.mu.Unlock()
}
