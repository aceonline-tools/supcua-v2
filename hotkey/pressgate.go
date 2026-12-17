package hotkey

// pressGate lets one press of a single-key hotkey through: after a WM_HOTKEY is accepted while the
// key is down, further WM_HOTKEY for the same registration are dropped until the key is seen up.
// The listener loop calls tick every 10 ms, which clears the held state once the key is seen up,
// independently of WM_HOTKEY. Touched only by the listener thread. Race: a full release-and-repress
// inside one 10 ms tick looks like a repeat and the second press is dropped.
type pressGate struct {
	vk   map[int]uint32
	held map[int]bool
}

func newPressGate() *pressGate {
	return &pressGate{vk: map[int]uint32{}, held: map[int]bool{}}
}

func (g *pressGate) add(id int, vk uint32) { g.vk[id] = vk }

func (g *pressGate) remove(id int) {
	delete(g.vk, id)
	delete(g.held, id)
}

// tick clears held state for every gated key that is no longer down. It queries only held keys.
func (g *pressGate) tick(isDown func(uint32) bool) {
	for id := range g.held {
		if !isDown(g.vk[id]) {
			delete(g.held, id)
		}
	}
}

// accept reports whether a WM_HOTKEY for id is a new press. Ids without a gate (combos) always pass.
func (g *pressGate) accept(id int, isDown func(uint32) bool) bool {
	vk, ok := g.vk[id]
	if !ok {
		return true
	}
	down := isDown(vk)
	if g.held[id] && down {
		return false
	}
	if down {
		g.held[id] = true
	}
	return true
}
