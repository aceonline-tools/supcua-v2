package hotkey

import (
	"sync"
	"sync/atomic"

	"github.com/yanmad27/supcua-v2/model"
)

const (
	chordIDBase     = 1 << 30
	chordQueueLimit = 4096
)

// IsChordID reports whether id was issued by RegisterChord. Chord ids live in their own range, so
// Unregister can route them and they never collide with RegisterHotKey / polled ids.
func IsChordID(id int) bool { return id >= chordIDBase }

// chordTransport is the platform hook: install starts delivering events through the engine's push,
// uninstall stops them. snapshot is a one-time scan of the VKs down now.
type chordTransport interface {
	install(e *chordEngine) error
	uninstall()
}

// chordEngine owns the chord detector, the bounded event queue between the hook callback and the
// dispatcher, the registration count that decides whether a hook exists, and the mute/block gate.
// It is platform neutral; the Windows hook feeds it through push.
type chordEngine struct {
	det       *ChordDetector
	transport chordTransport
	snapshot  func() []uint32
	epoch     func() uint64
	limit     int

	regMu     sync.Mutex   // serialises register/unregister/install/uninstall
	cbMu      sync.RWMutex // guards callbacks; the dispatcher takes it, never regMu
	callbacks map[int]HotkeyCallback
	nextID    int
	installed bool

	resets   atomic.Int32    // Invalidate+Reset rounds taken (diagnostics, tests)
	physMods map[uint32]bool // physical modifiers down as the dispatcher saw them; dispatcher goroutine only

	qMu      sync.Mutex
	queue    []ChordEvent
	overflow bool
	need     bool // a reset was requested (mute/block change, re-install)
	wake     chan struct{}
	stop     chan struct{}
	done     chan struct{}

	gateMu  sync.Mutex
	muted   int
	blocked int

	dispatch func(id int, epoch uint64, cb HotkeyCallback)
}

func newChordEngine(t chordTransport, snapshot func() []uint32) *chordEngine {
	return &chordEngine{
		det:       NewChordDetector(),
		transport: t,
		snapshot:  snapshot,
		limit:     chordQueueLimit,
		callbacks: map[int]HotkeyCallback{},
		nextID:    chordIDBase,
		dispatch:  func(id int, epoch uint64, cb HotkeyCallback) { go cb(id, epoch) },
	}
}

func (e *chordEngine) active() bool {
	e.gateMu.Lock()
	defer e.gateMu.Unlock()
	return e.muted == 0 && e.blocked == 0
}

// register adds a binding; the first one installs the hook.
func (e *chordEngine) register(hk model.Hotkey, cb HotkeyCallback) (int, error) {
	if !ValidChord(hk) {
		return 0, ErrChordTooFew
	}
	e.regMu.Lock()
	defer e.regMu.Unlock()
	id := e.nextID
	if err := e.det.Add(id, hk); err != nil {
		return 0, err
	}
	if !e.installed {
		e.start()
		if err := e.transport.install(e); err != nil {
			e.shutdown()
			e.det.Remove(id)
			return 0, err
		}
		e.installed = true
		e.requestReset()
	}
	e.nextID++
	e.cbMu.Lock()
	e.callbacks[id] = cb
	e.cbMu.Unlock()
	return id, nil
}

// unregister drops a binding; the last one removes the hook.
func (e *chordEngine) unregister(id int) bool {
	e.regMu.Lock()
	defer e.regMu.Unlock()
	e.cbMu.Lock()
	_, ok := e.callbacks[id]
	delete(e.callbacks, id)
	n := len(e.callbacks)
	e.cbMu.Unlock()
	if !ok {
		return false
	}
	e.det.Remove(id)
	if n == 0 && e.installed {
		e.transport.uninstall()
		e.installed = false
		e.shutdown()
	}
	return true
}

func (e *chordEngine) start() {
	e.stop = make(chan struct{})
	e.done = make(chan struct{})
	e.wake = make(chan struct{}, 1)
	e.qMu.Lock()
	e.queue, e.overflow, e.need = nil, false, false
	e.qMu.Unlock()
	go e.run(e.stop, e.done, e.wake)
}

func (e *chordEngine) shutdown() {
	if e.stop == nil {
		return
	}
	close(e.stop)
	<-e.done
	e.stop = nil
}

// push runs inside the hook callback: it never blocks beyond the short queue lock. A full queue
// drops the event and raises the overflow flag; the dispatcher then invalidates and resyncs.
func (e *chordEngine) push(ev ChordEvent) {
	e.qMu.Lock()
	if len(e.queue) >= e.limit {
		e.overflow = true
	} else {
		e.queue = append(e.queue, ev)
	}
	w := e.wake
	e.qMu.Unlock()
	if w != nil {
		select {
		case w <- struct{}{}:
		default:
		}
	}
}

// requestReset asks the dispatcher to Invalidate and Reset(snapshot). Queued events are older than
// the snapshot and are discarded with it.
func (e *chordEngine) requestReset() {
	e.qMu.Lock()
	e.need = true
	w := e.wake
	e.qMu.Unlock()
	if w != nil {
		select {
		case w <- struct{}{}:
		default:
		}
	}
}

// resync is the transport's health path (lost event or re-installed hook).
func (e *chordEngine) resync() { e.requestReset() }

func (e *chordEngine) setMuted(on bool) {
	e.gateMu.Lock()
	if on {
		e.muted++
	} else if e.muted > 0 {
		e.muted--
	}
	e.gateMu.Unlock()
	e.gateChanged()
}

func (e *chordEngine) setBlocked(on bool) {
	e.gateMu.Lock()
	if on {
		e.blocked++
	} else if e.blocked > 0 {
		e.blocked--
	}
	e.gateMu.Unlock()
	e.gateChanged()
}

// gateChanged invalidates synchronously, so nothing fires between the change and the dispatcher's
// resync, then asks for the snapshot.
func (e *chordEngine) gateChanged() {
	e.det.Invalidate()
	e.requestReset()
}

func (e *chordEngine) run(stop, done chan struct{}, wake chan struct{}) {
	defer close(done)
	for {
		select {
		case <-stop:
			return
		case <-wake:
		}
		e.drain()
	}
}

func (e *chordEngine) drain() {
	for {
		e.qMu.Lock()
		batch, over, need := e.queue, e.overflow, e.need
		e.queue, e.overflow, e.need = nil, false, false
		e.qMu.Unlock()
		if over || need {
			e.resets.Add(1)
			e.det.Invalidate()
			held := e.snapshot()
			e.det.Reset(held)
			e.physMods = map[uint32]bool{}
			for _, vk := range held {
				if _, ok := chordVKs[vk]; ok {
					e.physMods[vk] = true
				}
			}
			continue
		}
		if len(batch) == 0 {
			return
		}
		active := e.active()
		for _, ev := range batch {
			e.beforeFeed(ev)
			ids := e.det.Feed(ev)
			if !active || len(ids) == 0 {
				continue
			}
			e.fire(ids)
		}
	}
}

func (e *chordEngine) fire(ids []int) {
	var epoch uint64
	if e.epoch != nil {
		epoch = e.epoch()
	}
	e.cbMu.RLock()
	cbs := make([]HotkeyCallback, len(ids))
	for i, id := range ids {
		cbs[i] = e.callbacks[id]
	}
	e.cbMu.RUnlock()
	for i, id := range ids {
		if cbs[i] != nil {
			e.dispatch(id, epoch, cbs[i])
		}
	}
}

// beforeFeed corrects stale held keys at every neutral -> first-modifier-down transition: a key
// the detector thinks is held but is not physically down (its key-up was never seen) is dropped, so
// a fresh press of it during this gesture cancels it. Keys are only ever removed here.
func (e *chordEngine) beforeFeed(ev ChordEvent) {
	if e.physMods == nil {
		e.physMods = map[uint32]bool{}
	}
	if _, ok := chordVKs[ev.VK]; !ok || ev.Mouse || (ev.Injected && !e.det.InjectedAsPhysical) {
		return
	}
	if !ev.Down {
		delete(e.physMods, ev.VK)
		return
	}
	if len(e.physMods) == 0 {
		e.det.PruneHeldKeys(e.snapshot())
	}
	e.physMods[ev.VK] = true
}

func (e *chordEngine) ids() []int {
	e.cbMu.RLock()
	defer e.cbMu.RUnlock()
	out := make([]int, 0, len(e.callbacks))
	for id := range e.callbacks {
		out = append(out, id)
	}
	return out
}
