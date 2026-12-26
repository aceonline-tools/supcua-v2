package hotkey

import "github.com/yanmad27/supcua-v2/model"

// ModelEngine is the real combo engine (dispatcher, detector, ordered fire queue) behind a fake
// transport, for the keyboard models in package hotkey_test (which also need the executor and the app
// controller, so they cannot be internal tests of this package).
type ModelEngine struct {
	e      *comboEngine
	q      fireQueue
	isDown func(vk uint32) bool
}

type modelTransport struct{ reinstallHook func() }

func (t *modelTransport) install(*comboEngine) error { return nil }
func (t *modelTransport) uninstall() error           { return nil }
func (t *modelTransport) reinstall() error {
	if t.reinstallHook != nil {
		t.reinstallHook()
	}
	return nil
}

// NewModelEngine builds the engine. isDown is Windows' key state; reinstall is called when the engine
// replaces its hook. The engine calls both from its own goroutine.
func NewModelEngine(isDown func(vk uint32) bool, reinstall func(), epoch func() uint64) *ModelEngine {
	m := &ModelEngine{isDown: isDown}
	m.e = newComboEngine(&modelTransport{reinstall}, func() []uint32 { return snapshotVKs(isDown) })
	m.e.epoch = epoch
	m.e.reportWait = 0 // the model's hook runs inside Send
	m.e.fire = func(id int, ep uint64, cb HotkeyCallback) {
		m.q.push(fireItem{id: id, epoch: ep, cb: cb, run: func(id int, ep uint64, cb HotkeyCallback) { cb(id, ep) }, still: m.e.owns})
	}
	return m
}

func (m *ModelEngine) Register(id int, vk uint32, hk model.Hotkey, cb HotkeyCallback) error {
	return m.e.register(id, vk, hk, cb)
}
func (m *ModelEngine) Unregister(id int) { m.e.unregister(id) }

// Hook is the hook callback for one event; was is Windows' key state before it.
func (m *ModelEngine) Hook(vk uint32, down, ours bool, was func(uint32) bool) {
	m.e.push(ComboEvent{VK: vk, Down: down, Ours: ours, Held: sampleHeld(vk, was)})
}

// Observe reports a physical event a lock swallowed; self is Windows' state of the key.
func (m *ModelEngine) Observe(vk uint32, down, self bool) {
	ev := ComboEvent{VK: vk, Down: down}
	if self {
		ev.Held = heldSelf
	}
	m.e.observe(ev)
}

// Listen is one pass of the listener loop: next pops a WM_HOTKEY, or reports an empty queue.
func (m *ModelEngine) Listen(next func() (id int, ok bool)) bool {
	at := m.e.barrier()
	id, ok := next()
	if ok {
		m.e.hotkey(id, at, 0)
	} else {
		m.e.idle(at)
	}
	return ok
}
func (m *ModelEngine) Physical(vk uint16) (held, known bool) { return m.e.heldByUser(uint32(vk)) }
func (m *ModelEngine) InjectedSeen() uint64                  { return m.e.ours.Load() }
func (m *ModelEngine) ModifierHeldSince(vk uint32, seen uint64) (held, known bool) {
	return m.e.heldSince(vk, seen)
}
func (m *ModelEngine) ScriptModifier(vk uint32, down bool) { m.e.scriptModifier(vk, down) }
func (m *ModelEngine) Recover()                            { _ = m.e.recover(nil) }
func (m *ModelEngine) SetBlocked(on bool)                  { m.e.setBlocked(on) }
func (m *ModelEngine) SetMuted(on bool)                    { m.e.setMuted(on) }
func (m *ModelEngine) Close()                              { m.e.close() }

// Settle returns once the dispatcher and the fire queue have handled everything sent before it.
func (m *ModelEngine) Settle() {
	_ = m.e.call(&comboCtl{kind: cctlUnregister, id: -1})
	done := make(chan struct{})
	m.q.push(fireItem{still: func(int) bool { close(done); return false }})
	<-done
}
