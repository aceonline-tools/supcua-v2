package hotkey

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yanmad27/supcua-v2/model"
)

const (
	chordIDBase     = 1 << 30
	chordQueueLimit = 4096
	chordCtlTimeout = 5 * time.Second

	// ReasonChordHookUnavailable is the structured reason reported while the low-level hooks could
	// not be re-installed. Modifier-only hotkeys stay fenced (they fire nothing) until they are back.
	ReasonChordHookUnavailable = "chord_hook_unavailable"
)

var errChordEngineClosed = errors.New("modifier-only hotkey engine closed")

// IsChordID reports whether id was issued by RegisterChord. Chord ids live in their own range, so
// Unregister can route them and they never collide with RegisterHotKey / polled ids.
func IsChordID(id int) bool { return id >= chordIDBase }

// chordTransport is the platform hook: install starts delivering events through e.push and runs the
// health supervision; uninstall stops both. Both are called only from the dispatcher goroutine.
// uninstall returns an error when the end of the hook lifetime could not be confirmed; the transport
// then keeps owning that lifetime and refuses install until it has ended.
type chordTransport interface {
	install(e *chordEngine) error
	uninstall() error
}

type ctlKind uint8

const (
	ctlMute ctlKind = iota + 1
	ctlBlock
	ctlRegister
	ctlUnregister
	ctlUnregisterAll
	ctlFence
	ctlResync
)

type chordReply struct {
	id  int
	err error
}

// chordCtl is a control message. Control changes travel in the same ordered stream as input events,
// so the dispatcher applies each at an exact point of the event order.
type chordCtl struct {
	kind  ctlKind
	on    bool
	id    int
	hk    model.Hotkey
	cb    HotkeyCallback
	reply chan chordReply
}

// chordMsg is the fixed-size value that crosses the channel: an input event, or (ctl != nil) a
// control message. The hook callbacks only ever send events.
type chordMsg struct {
	ev  ChordEvent
	ctl *chordCtl
}

// chordEngine is one ordered stream with one owner. The hook callbacks do a non-blocking send of
// value-type events into a preallocated channel; every control change (mute, block, register,
// unregister, fence, resync, overflow) is a message in the same stream. The dispatcher goroutine
// exclusively owns the detector, the callbacks, the gate counters and the fence, and makes the fire
// decision and the gate check at processing time. A transition therefore takes effect at the point
// the dispatcher processes it: events queued before it are judged under the old gate, events after
// it under the new one, and nothing fires across a transition (every transition also does
// Invalidate + Reset(snapshot), so a gesture that spans it cannot fire).
type chordEngine struct {
	in       chan chordMsg
	overflow atomic.Bool

	transport chordTransport
	snapshot  func() []uint32
	clock     func() uint32 // ms tick domain of ChordEvent.Time
	staleAge  func() uint32 // ms: a held key not seen for longer is considered released
	epoch     func() uint64 // read at detection, in the dispatcher
	dispatch  func(id int, epoch uint64, cb HotkeyCallback)
	health    atomic.Pointer[func(reason string)]

	// health reports are handed to their own goroutine (latest value wins, order kept), so the
	// observer never runs on the dispatcher or the supervisor and can neither stall nor re-enter them.
	healthMu      sync.Mutex
	healthPending *string
	healthWake    chan struct{}
	healthOnce    sync.Once

	// advisory only: lets the watchdog skip its cross-check while input is blocked. Never read for
	// a fire decision.
	blockedHint atomic.Bool

	startOnce sync.Once
	started   atomic.Bool
	quit      chan struct{}
	done      chan struct{}

	// owned by the dispatcher goroutine
	det       *ChordDetector
	callbacks map[int]HotkeyCallback
	nextID    int
	installed bool
	muted     int
	blocked   int
	fenced    bool
	degraded  bool // an unconfirmed teardown was reported as unavailable
	physMods  map[uint32]bool
	lastSeen  map[uint32]uint32
}

func newChordEngine(t chordTransport, snapshot func() []uint32) *chordEngine {
	return newChordEngineSized(t, snapshot, chordQueueLimit)
}

func newChordEngineSized(t chordTransport, snapshot func() []uint32, size int) *chordEngine {
	return &chordEngine{
		in:         make(chan chordMsg, size),
		transport:  t,
		snapshot:   snapshot,
		clock:      func() uint32 { return uint32(time.Now().UnixMilli()) },
		staleAge:   func() uint32 { return 1200 },
		dispatch:   func(id int, epoch uint64, cb HotkeyCallback) { go cb(id, epoch) },
		quit:       make(chan struct{}),
		healthWake: make(chan struct{}, 1),
		done:       make(chan struct{}),
		det:        NewChordDetector(),
		callbacks:  map[int]HotkeyCallback{},
		nextID:     chordIDBase,
		physMods:   map[uint32]bool{},
		lastSeen:   map[uint32]uint32{},
	}
}

func (e *chordEngine) run() {
	e.startOnce.Do(func() { e.started.Store(true); go e.loop() })
}

func (e *chordEngine) loop() {
	defer close(e.done)
	for {
		select {
		case m := <-e.in:
			e.process(m)
		case <-e.quit:
			return
		}
	}
}

// close stops the dispatcher (tests, app shutdown). Hooks are removed by UnregisterAll first.
func (e *chordEngine) close() {
	e.run()
	select {
	case <-e.quit:
	default:
		close(e.quit)
	}
	<-e.done
}

// push runs inside the hook callback: a non-blocking send of a value, no lock, no allocation. A full
// channel drops the event and raises the overflow flag; the dispatcher then discards what is queued,
// invalidates and resyncs from a snapshot.
func (e *chordEngine) push(ev ChordEvent) {
	select {
	case e.in <- chordMsg{ev: ev}:
	default:
		e.overflow.Store(true)
	}
}

// send puts a control message into the ordered stream. stop, when non-nil, abandons the wait.
func (e *chordEngine) send(c *chordCtl, stop <-chan struct{}) error {
	e.run()
	select {
	case e.in <- chordMsg{ctl: c}:
		return nil
	case <-e.quit:
		return errChordEngineClosed
	case <-stop:
		return errChordEngineClosed
	}
}

func (e *chordEngine) call(c *chordCtl) (chordReply, error) {
	c.reply = make(chan chordReply, 1)
	if err := e.send(c, nil); err != nil {
		return chordReply{}, err
	}
	select {
	case r := <-c.reply:
		return r, nil
	case <-time.After(chordCtlTimeout):
		return chordReply{}, errors.New("modifier-only hotkey engine did not answer")
	}
}

func (e *chordEngine) register(hk model.Hotkey, cb HotkeyCallback) (int, error) {
	if !ValidChord(hk) {
		return 0, ErrChordTooFew
	}
	r, err := e.call(&chordCtl{kind: ctlRegister, hk: hk, cb: cb})
	if err != nil {
		return 0, err
	}
	return r.id, r.err
}

func (e *chordEngine) unregister(id int) bool {
	r, err := e.call(&chordCtl{kind: ctlUnregister, id: id})
	return err == nil && r.err == nil
}

func (e *chordEngine) unregisterAll() {
	if e.started.Load() {
		_, _ = e.call(&chordCtl{kind: ctlUnregisterAll})
	}
}

func (e *chordEngine) setMuted(on bool)   { _ = e.send(&chordCtl{kind: ctlMute, on: on}, nil) }
func (e *chordEngine) setBlocked(on bool) { _ = e.send(&chordCtl{kind: ctlBlock, on: on}, nil) }

// fence stops every fire until resync; the hook supervisor calls it BEFORE touching the hooks. It
// returns once the dispatcher has APPLIED the fence (fenced set, detector invalidated), not when the
// message was queued; stop or engine close abandons the wait.
func (e *chordEngine) fence(stop <-chan struct{}) error {
	c := &chordCtl{kind: ctlFence, reply: make(chan chordReply, 1)}
	if err := e.send(c, stop); err != nil {
		return err
	}
	select {
	case <-c.reply:
		return nil
	case <-e.quit:
		return errChordEngineClosed
	case <-stop:
		return errChordEngineClosed
	}
}

// resync takes the snapshot, resets the detector from it and lifts the fence.
func (e *chordEngine) resync(stop <-chan struct{}) error {
	return e.send(&chordCtl{kind: ctlResync}, stop)
}

// reportHealth never blocks: it replaces any undelivered report and wakes the delivery goroutine.
func (e *chordEngine) reportHealth(reason string) {
	e.healthMu.Lock()
	e.healthPending = &reason
	e.healthMu.Unlock()
	e.healthOnce.Do(func() { go e.deliverHealth() })
	select {
	case e.healthWake <- struct{}{}:
	default:
	}
}

func (e *chordEngine) deliverHealth() {
	for {
		select {
		case <-e.healthWake:
		case <-e.quit:
			return
		}
		e.healthMu.Lock()
		p := e.healthPending
		e.healthPending = nil
		e.healthMu.Unlock()
		if p == nil {
			continue
		}
		if fn := e.health.Load(); fn != nil {
			(*fn)(*p)
		}
	}
}

// process handles one message. It runs only on the dispatcher goroutine (tests may call it directly
// while no dispatcher runs).
// On overflow every queued input event is discarded, but controls are still applied in strict FIFO
// order: m (the oldest) first, then the queued ones, then one resync from a snapshot.
func (e *chordEngine) process(m chordMsg) {
	if e.overflow.Swap(false) {
		if m.ctl != nil {
			e.applyCtl(m.ctl)
		}
		e.recoverFromOverflow()
		return
	}
	if m.ctl != nil {
		e.applyCtl(m.ctl)
		return
	}
	e.feed(m.ev)
}

func (e *chordEngine) recoverFromOverflow() {
	for {
		select {
		case q := <-e.in:
			if q.ctl != nil {
				e.applyCtl(q.ctl)
			}
		default:
			e.resetNow()
			return
		}
	}
}

// resetNow is Invalidate followed by Reset(snapshot): the one resync primitive.
func (e *chordEngine) resetNow() {
	e.det.Invalidate()
	held := e.snapshot()
	e.det.Reset(held)
	now := e.clock()
	e.physMods = map[uint32]bool{}
	e.lastSeen = map[uint32]uint32{}
	for _, vk := range held {
		if _, ok := chordVKs[vk]; ok {
			e.physMods[vk] = true
		} else {
			e.lastSeen[vk] = now
		}
	}
}

func (e *chordEngine) gateOpen() bool { return e.muted == 0 && e.blocked == 0 && !e.fenced }

func (e *chordEngine) applyCtl(c *chordCtl) {
	switch c.kind {
	case ctlMute:
		e.muted = adjust(e.muted, c.on)
		e.resetNow()
	case ctlBlock:
		e.blocked = adjust(e.blocked, c.on)
		e.blockedHint.Store(e.blocked > 0)
		e.resetNow()
	case ctlFence:
		e.fenced = true
		e.det.Invalidate()
		if c.reply != nil {
			c.reply <- chordReply{}
		}
	case ctlResync:
		e.resetNow()
		e.fenced = false
	case ctlRegister:
		c.reply <- e.doRegister(c)
	case ctlUnregister:
		_, ok := e.callbacks[c.id]
		if !ok {
			c.reply <- chordReply{err: errors.New("unknown chord id")}
			return
		}
		e.drop(c.id)
		c.reply <- chordReply{}
	case ctlUnregisterAll:
		for id := range e.callbacks {
			e.drop(id)
		}
		c.reply <- chordReply{}
	}
}

func adjust(n int, on bool) int {
	if on {
		return n + 1
	}
	if n > 0 {
		return n - 1
	}
	return 0
}

func (e *chordEngine) doRegister(c *chordCtl) chordReply {
	id := e.nextID
	if err := e.det.Add(id, c.hk); err != nil {
		return chordReply{err: err}
	}
	if !e.installed {
		if err := e.transport.install(e); err != nil {
			e.det.Remove(id)
			return chordReply{err: err}
		}
		e.installed = true
		e.fenced = false
		e.resetNow()
		if e.degraded {
			e.degraded = false
			e.reportHealth("")
		}
	}
	e.nextID++
	e.callbacks[id] = c.cb
	return chordReply{id: id}
}

// drop removes one binding; the last one removes the hooks and discards what they had queued.
func (e *chordEngine) drop(id int) {
	delete(e.callbacks, id)
	e.det.Remove(id)
	if len(e.callbacks) == 0 && e.installed {
		if err := e.transport.uninstall(); err != nil {
			e.degraded = true
			e.reportHealth(ReasonChordHookUnavailable)
		}
		e.installed = false
		e.fenced = false
		for {
			select {
			case q := <-e.in:
				if q.ctl != nil {
					e.applyCtl(q.ctl)
				}
				continue
			default:
			}
			break
		}
		e.overflow.Store(false)
		e.resetNow()
	}
}

func (e *chordEngine) feed(ev ChordEvent) {
	_, isMod := chordVKs[ev.VK]
	isMod = isMod && !ev.Mouse
	physical := !ev.Injected || e.det.injectedPhysical()
	switch {
	case isMod && physical:
		if !ev.Down {
			delete(e.physMods, ev.VK)
		} else {
			if len(e.physMods) == 0 {
				e.dropStale(ev.Time)
			}
			e.physMods[ev.VK] = true
		}
	case !isMod && !ev.Mouse && physical:
		if ev.Down {
			e.lastSeen[ev.VK] = ev.Time
		} else {
			delete(e.lastSeen, ev.VK)
		}
	}
	ids := e.det.Feed(ev)
	if len(ids) == 0 || !e.gateOpen() {
		return
	}
	var epoch uint64
	if e.epoch != nil {
		epoch = e.epoch()
	}
	for _, id := range ids {
		if cb := e.callbacks[id]; cb != nil {
			e.dispatch(id, epoch, cb)
		}
	}
}

// dropStale runs at every neutral -> first-modifier-down transition: a held key last seen (down or
// auto-repeat) longer ago than the keyboard repeat window has most likely had its key-up lost (an
// elevated window had focus, an event was dropped); it is forgotten, so a fresh press of it during
// this gesture cancels it. A key that is held and still repeating is kept. Residual: a key-up lost
// within the repeat window just before the gesture. Mouse buttons need none of this: they have no
// repeats, any button down during a gesture is fresh, and a pre-held button sends no new down.
func (e *chordEngine) dropStale(now uint32) {
	limit := e.staleAge()
	var stale []uint32
	for vk, t := range e.lastSeen {
		if now-t > limit {
			stale = append(stale, vk)
			delete(e.lastSeen, vk)
		}
	}
	if len(stale) > 0 {
		e.det.DropHeldKeys(stale)
	}
}
