package hotkey

import "sync/atomic"

// pollMute counts active Settings recordings for the polled bare-modifier keys. The actions
// themselves are gated by the app controller; this only keeps a key pressed during a recording
// from firing on its release after the recording ended.
type pollMute struct {
	depth atomic.Int32
	gen   atomic.Uint64 // bumped by every set(true)
}

func (p *pollMute) set(on bool) {
	if on {
		p.gen.Add(1)
		p.depth.Add(1)
		return
	}
	for {
		d := p.depth.Load()
		if d <= 0 || p.depth.CompareAndSwap(d, d-1) {
			return
		}
	}
}

func (p *pollMute) muted() bool { return p.depth.Load() > 0 }

// sample is the listener's per-poll mute state. It also reports muted when a recording started
// since the previous sample (seen is the listener's copy of gen), even if it already ended, so a
// key down at that sample is suppressed until its release and one released meanwhile does not
// fire: suppression never depends on a sample landing inside the recording.
func (p *pollMute) sample(seen *uint64) bool {
	g := p.gen.Load()
	muted := g != *seen || p.depth.Load() > 0
	*seen = g
	return muted
}

// pollState is one polled bare-modifier hotkey: it fires on key-up. A key seen down while muted
// stays suppressed until its first release, after which it is armed again.
type pollState struct {
	wasDown, suppressed bool
}

func (p *pollState) step(isDown, muted bool) (fire bool) {
	fire = p.wasDown && !isDown && !muted && !p.suppressed
	if muted && isDown {
		p.suppressed = true
	}
	if !isDown {
		p.suppressed = false
	}
	p.wasDown = isDown
	return fire
}

// PhysicalKeyState reports the physical (hook-ledger) state of a sided modifier VK; ok is false when
// it has no answer (hook not live).
type PhysicalKeyState func(vk uint32) (down, ok bool)

// pollDown is the key state the bare-modifier poll steps on. It prefers the physical ledger over the
// OS async state, so a key-up this app injected to release a combo's trigger modifier is not seen as
// the user releasing a bare-modifier hotkey.
func pollDown(vk uint32, phys PhysicalKeyState, os func(vk uint32) bool) bool {
	if phys != nil {
		if down, ok := phys(vk); ok {
			return down
		}
	}
	return os(vk)
}
