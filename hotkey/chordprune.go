package hotkey

// DropHeldKeys removes the given non-modifier keys from the held set. The engine passes keys whose
// last observed down/repeat is older than the keyboard repeat window: their key-up was most likely
// lost, and left in place a later fresh press of the key would look like an auto-repeat and not
// cancel a gesture. It never adds a key.
func (d *ChordDetector) DropHeldKeys(vks []uint32) {
	d.mu.Lock()
	for _, vk := range vks {
		delete(d.keys, vk)
	}
	d.mu.Unlock()
}

func (d *ChordDetector) setInjectedAsPhysical(on bool) {
	d.mu.Lock()
	d.injectedAsPhysical = on
	d.mu.Unlock()
}

func (d *ChordDetector) injectedPhysical() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.injectedAsPhysical
}
