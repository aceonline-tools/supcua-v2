package ui

import (
	"github.com/yanmad27/supcua-v2/bridge"
	"github.com/yanmad27/supcua-v2/model"
	"github.com/yanmad27/supcua-v2/ui/webview"
)

// keyMods lists the held modifiers in canonical order; the result is never nil so the
// frontend can tell "no modifiers held" from "host reports no modifier state".
func keyMods(ctrl, shift, alt, win bool) []string {
	mods := []string{}
	if ctrl {
		mods = append(mods, "ctrl")
	}
	if alt {
		mods = append(mods, "alt")
	}
	if shift {
		mods = append(mods, "shift")
	}
	if win {
		mods = append(mods, "win")
	}
	return mods
}

// winGate decides Win key events for a capture: the Win key is never delivered to Windows while
// recording (a tap would open Start), but a key-up is swallowed only if capture swallowed the
// matching key-down. A Win already held when the capture began (PreHeld) is entirely the OS's:
// its repeats and its release pass, so the OS never sees an unbalanced pair.
type winGate struct {
	gen     uint64
	swalled map[uint32]bool
}

func isWinVK(vk uint32) bool { return vk == 0x5B || vk == 0x5C }

// swallow reports whether ev (a Win key event) must be swallowed.
func (g *winGate) swallow(ev webview.KeyEvent) bool {
	if g.swalled == nil || ev.Gen != g.gen { // a tracker reset/reseed: earlier presses no longer count
		g.swalled, g.gen = map[uint32]bool{}, ev.Gen
	}
	if ev.Down {
		if ev.PreHeld {
			return false
		}
		g.swalled[ev.VK] = true
		return true
	}
	if g.swalled[ev.VK] {
		delete(g.swalled, ev.VK)
		return true
	}
	return false
}

// comboMods is the modifier set of a captured combo in canonical order: the hook-tracked state
// (the only one that sees Alt and Win, which the hook swallows) merged with the async flags.
func comboMods(ev webview.KeyEvent) []string {
	return keyMods(ev.Ctrl || ev.Held.Ctrl, ev.Shift || ev.Held.Shift, ev.Alt || ev.Held.Alt, ev.Held.Win)
}

// hotkeyCaptureHandler is the script editor's hotkey capture callback: a non-modifier, nameable key
// down reports the combo with every held modifier (Win included); modifier events pass through.
func hotkeyCaptureHandler(sink bridge.CaptureSink, name func(vk uint32) string, isModifier func(vk uint32) bool) func(webview.KeyEvent) bool {
	gate := &winGate{}
	chord := newChordRec()
	return func(ev webview.KeyEvent) bool {
		if isWinVK(ev.VK) || isModifier(ev.VK) {
			if hk, ok := chord.mod(ev.VK, ev.Down, ev.Held); ok {
				sink.Hotkey(hk)
			}
			if isWinVK(ev.VK) {
				return gate.swallow(ev)
			}
			return false
		}
		chord.key(ev.VK, ev.Down)
		if !ev.Down {
			return false
		}
		key := name(ev.VK)
		if key == "" {
			return false
		}
		sink.Hotkey(model.Hotkey{Modifiers: comboMods(ev), Key: key})
		return true
	}
}

// keyCaptureHandler is the key-mode capture callback: each key-down is forwarded with the
// session-tracked modifier state (ev.Held), never the async flags, which are stale while the
// hook swallows modifier presses. Returning true swallows the key (also keeps Tab from moving focus).
func keyCaptureHandler(sink bridge.CaptureSink, name func(vk uint32) string) func(webview.KeyEvent) bool {
	return func(ev webview.KeyEvent) bool {
		if !ev.Down {
			return false
		}
		sink.KeyWithMods(name(ev.VK), keyMods(ev.Held.Ctrl, ev.Held.Shift, ev.Held.Alt, ev.Held.Win))
		return true
	}
}

// sidedModifierNames maps the side-specific modifier VKs the low-level hook reports to the hotkey
// key names ParseHotkey and DisplayHotkey use ("RCtrl", "LShift", ...). The generic VKs never reach
// the hook, and Win is deliberately absent (a bare Win tap belongs to the Start menu).
var sidedModifierNames = map[uint32]string{
	0xA0: "lshift", 0xA1: "rshift", 0xA2: "lctrl", 0xA3: "rctrl", 0xA4: "lalt", 0xA5: "ralt",
}

// modTap tells a modifier tapped alone from one held as part of a combo, by release: a sided
// modifier is a candidate only if it went down while nothing else was held, and it counts as
// tapped when it comes back up with no other key having gone down in between. Any other key or
// modifier going down while it is held (Ctrl + Alt + F8, Ctrl then Shift, F8 held then Ctrl)
// cancels the candidate, so the combo's own modifiers never also fire as single-key hotkeys.
type modTap struct {
	held    map[uint32]bool
	pending uint32
}

func newModTap() *modTap { return &modTap{held: map[uint32]bool{}} }

// down records a key going down. heldCategories is how many of Ctrl/Shift/Alt/Win the hook-tracked
// state (seeded from the real keyboard when the recording starts) reports down, this key included:
// a modifier that was already held before recording began makes it more than one, so a later tap of
// another modifier is a chord, not a tap.
func (t *modTap) down(vk uint32, heldCategories int) {
	if t.held[vk] { // auto-repeat
		return
	}
	_, isMod := sidedModifierNames[vk]
	if isMod && len(t.held) == 0 && heldCategories <= 1 {
		t.pending = vk
	} else {
		t.pending = 0
	}
	t.held[vk] = true
}

// up reports the modifier name when vk was tapped alone. noneHeld is the hook-tracked "no
// modifier is down any more" state; it drops keys whose release the hook never saw (focus loss),
// and a release that leaves any modifier held is never a tap: with LCtrl held since before the
// recording, an RCtrl tap is still a chord.
func (t *modTap) up(vk uint32, noneHeld bool) (name string, tapped bool) {
	delete(t.held, vk)
	if n, ok := sidedModifierNames[vk]; ok && t.pending == vk && noneHeld {
		name, tapped = n, true
	}
	if t.pending == vk {
		t.pending = 0
	}
	if noneHeld {
		clear(t.held)
	}
	return name, tapped
}

// chordNames maps every sided modifier VK (Win included) to its hotkey name and family index in
// canonical order (ctrl, alt, shift, win).
var chordNames = map[uint32]struct {
	fam  int
	name string
}{
	0xA2: {0, "lctrl"}, 0xA3: {0, "rctrl"}, 0xA4: {1, "lalt"}, 0xA5: {1, "ralt"},
	0xA0: {2, "lshift"}, 0xA1: {2, "rshift"}, 0x5B: {3, "lwin"}, 0x5C: {3, "rwin"},
}

// chordRec recognises a modifier-only chord: two or more modifier families held together, every
// one released, and no other key down in between. It reports the sided names. The chord is exactly
// the set of modifiers pressed during the gesture, so a gesture that wandered (Ctrl+Shift, then
// Shift released and Alt pressed) or doubled a family (LCtrl then RCtrl) records nothing, as does a
// modifier that was already held when recording began (its side is unknown).
type chordRec struct {
	down, ever, best map[uint32]bool
	keys             map[uint32]bool
	tainted          bool
}

func newChordRec() *chordRec {
	return &chordRec{down: map[uint32]bool{}, ever: map[uint32]bool{}, best: map[uint32]bool{}, keys: map[uint32]bool{}}
}

func chordFamilies(set map[uint32]bool) int {
	var seen [4]bool
	n := 0
	for vk := range set {
		if f := chordNames[vk].fam; !seen[f] {
			seen[f] = true
			n++
		}
	}
	return n
}

func (c *chordRec) reset() {
	clear(c.down)
	clear(c.ever)
	clear(c.best)
	c.tainted = false
}

// key observes a non-modifier key transition.
func (c *chordRec) key(vk uint32, down bool) {
	if !down {
		delete(c.keys, vk)
		return
	}
	c.keys[vk] = true
	if len(c.down) > 0 {
		c.tainted = true
	}
}

// mod observes a sided modifier transition; held is the hook-tracked state after it. It returns the
// recorded chord on the release that leaves nothing held.
func (c *chordRec) mod(vk uint32, down bool, held webview.Held) (model.Hotkey, bool) {
	info, ok := chordNames[vk]
	if !ok {
		return model.Hotkey{}, false
	}
	if down {
		if c.down[vk] {
			return model.Hotkey{}, false
		}
		if len(c.down) == 0 {
			c.reset()
			c.tainted = len(c.keys) > 0
		}
		for fam, on := range [4]bool{held.Ctrl, held.Alt, held.Shift, held.Win} {
			if !on || fam == info.fam {
				continue
			}
			observed := false
			for d := range c.down {
				observed = observed || chordNames[d].fam == fam
			}
			if !observed {
				c.tainted = true
			}
		}
		c.down[vk], c.ever[vk] = true, true
		if chordFamilies(c.down) > chordFamilies(c.best) {
			c.best = map[uint32]bool{}
			for d := range c.down {
				c.best[d] = true
			}
		}
		return model.Hotkey{}, false
	}
	delete(c.down, vk)
	noneHeld := !held.Ctrl && !held.Shift && !held.Alt && !held.Win
	if !noneHeld {
		return model.Hotkey{}, false
	}
	defer c.reset()
	if c.tainted || len(c.best) != len(c.ever) || chordFamilies(c.ever) < 2 || chordFamilies(c.ever) != len(c.ever) {
		return model.Hotkey{}, false
	}
	names := make([]string, 4)
	for v := range c.ever {
		names[chordNames[v].fam] = chordNames[v].name
	}
	out := []string{}
	for _, n := range names {
		if n != "" {
			out = append(out, n)
		}
	}
	return model.Hotkey{Modifiers: out, Key: ""}, true
}

// settingsHotkeyHandler is the Settings recorder's key callback. A non-modifier key down reports
// the combo with the modifiers held at that moment (Esc included: the page treats a bare Escape as
// cancel); a modifier tapped alone reports itself, with its side, on release. Modifier events are
// never swallowed (the hook swallows Alt itself); every other key is, so it never reaches the page.
func settingsHotkeyHandler(sink bridge.CaptureSink, name func(vk uint32) string) func(webview.KeyEvent) bool {
	tap := newModTap()
	gate := &winGate{}
	chord := newChordRec()
	return func(ev webview.KeyEvent) bool {
		if isWinVK(ev.VK) {
			if hk, ok := chord.mod(ev.VK, ev.Down, ev.Held); ok {
				sink.Hotkey(hk)
			}
			if ev.Down { // a Win press is part of a combo/chord: it cancels a pending single-modifier tap
				tap.down(ev.VK, heldCategories(ev.Held))
			} else {
				tap.up(ev.VK, false)
			}
			return gate.swallow(ev)
		}
		if _, isMod := sidedModifierNames[ev.VK]; isMod || ev.VK == 0x10 || ev.VK == 0x11 || ev.VK == 0x12 {
			if hk, ok := chord.mod(ev.VK, ev.Down, ev.Held); ok {
				sink.Hotkey(hk)
			}
			if ev.Down {
				tap.down(ev.VK, heldCategories(ev.Held))
			} else if n, ok := tap.up(ev.VK, !ev.Held.Ctrl && !ev.Held.Shift && !ev.Held.Alt && !ev.Held.Win); ok {
				sink.Hotkey(model.Hotkey{Modifiers: []string{}, Key: n})
			}
			return false
		}
		chord.key(ev.VK, ev.Down)
		if !ev.Down {
			tap.up(ev.VK, false)
			return true
		}
		tap.down(ev.VK, heldCategories(ev.Held))
		key := name(ev.VK)
		if key == "" {
			return true
		}
		mods := comboMods(ev)
		sink.Hotkey(model.Hotkey{Modifiers: mods, Key: key})
		return true
	}
}

func heldCategories(h webview.Held) int {
	n := 0
	for _, b := range []bool{h.Ctrl, h.Shift, h.Alt, h.Win} {
		if b {
			n++
		}
	}
	return n
}
