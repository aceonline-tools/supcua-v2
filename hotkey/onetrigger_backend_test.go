package hotkey_test

import (
	"github.com/yanmad27/supcua-v2/hotkey"
	"github.com/yanmad27/supcua-v2/model"
)

// backend is where the keyboard model sends its key events. This one is the real combo engine
// (dispatcher, detector, ordered fire queue) behind a fake transport.
type backend interface {
	register(id int, vk uint32, hk model.Hotkey, cb hotkey.HotkeyCallback)
	event(vk uint32, down, ours bool, was func(uint32) bool) // every key event the hook sees, in stream order
	observe(vk uint32, down, self bool)                      // a physical event a lock swallowed, reported by its observer
	physical(vk uint16) (held, known bool)
	setBlocked(on bool)
	close()
}

type engineBackend struct{ m *hotkey.ModelEngine }

func newBackend(isDown func(uint32) bool, epoch func() uint64) backend {
	return &engineBackend{hotkey.NewModelEngine(isDown, nil, epoch)}
}

func (b *engineBackend) register(id int, vk uint32, hk model.Hotkey, cb hotkey.HotkeyCallback) {
	if err := b.m.Register(id, vk, hk, cb); err != nil {
		panic(err)
	}
}
func (b *engineBackend) event(vk uint32, down, ours bool, was func(uint32) bool) {
	b.m.Hook(vk, down, ours, was)
}
func (b *engineBackend) observe(vk uint32, down, self bool)    { b.m.Observe(vk, down, self) }
func (b *engineBackend) physical(vk uint16) (held, known bool) { return b.m.Physical(vk) }
func (b *engineBackend) setBlocked(on bool)                    { b.m.SetBlocked(on) }
func (b *engineBackend) close()                                { b.m.Close() }
