package hotkey

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yanmad27/supcua-v2/model"
)

// The combo engine has the shape of the modifier-only engine (chordengine.go): the keyboard hook
// callbacks do a non-blocking send of value events into one ordered channel, control changes
// travel in the same stream, and ONE dispatcher goroutine owns the detector and decides every fire.
// It is a separate engine rather than a mode of chordEngine because the chord transport always
// installs the mouse hook too (it would run on every mouse move for users with no modifier-only
// hotkey), its health mask covers the mouse buttons, and its lifetime follows the chord bindings.

const comboQueueLimit = 4096

// comboReportWait bounds how long a script waits for the hook to report the script's own events. SendInput
// runs the low-level hooks before it returns, so with a working hook there is nothing to wait for.
const comboReportWait = 20 * time.Millisecond

type comboTransport interface {
	// install starts delivering events through e.push and runs the health supervision; uninstall
	// stops both. Both are called only from the dispatcher goroutine.
	install(e *comboEngine) error
	uninstall() error
	// reinstall replaces the hook, bounded; from its return on every event reaches e.push again.
	reinstall() error
}

type comboCtlKind uint8

const (
	cctlRegister comboCtlKind = iota + 1
	cctlUnregister
	cctlUnregisterAll
	cctlMute
	cctlBlock
	cctlRecover
	cctlHotkey
	cctlDrained
)

type comboCtl struct {
	kind  comboCtlKind
	on    bool
	id    int
	vk    uint32
	hk    model.Hotkey
	cb    HotkeyCallback
	at    comboBarrier // cctlHotkey, cctlDrained: read by the listener before it peeked
	epoch uint64       // cctlHotkey: stamped when the message was read
	reply chan error
}

// comboBarrier is a position in the hook events and in the ends of mute/block periods.
type comboBarrier struct{ seq, open uint64 }

type comboMsg struct {
	ev  ComboEvent
	ctl *comboCtl
}

type comboEngine struct {
	in   chan comboMsg
	seq  atomic.Uint64 // hook events so far
	open atomic.Uint64 // ends of mute/block periods so far
	mods modTrack

	// ours counts our own events the hook reported: the proof that it sees. wake (capacity 1) signals each.
	ours       atomic.Uint64
	wake       chan struct{}
	reportWait time.Duration
	missed     atomic.Uint64    // ours+1 when a report last failed to come, 0 for never
	scriptGone [4]atomic.Uint64 // per family (comboMaskVKs pairs): e.open when a script last let go of it

	transport comboTransport
	snapshot  func() []uint32
	epoch     func() uint64 // read at the event, in the dispatcher
	fire      func(id int, epoch uint64, cb HotkeyCallback)

	// hooked is true while the hook is known to be installed: only then is mods a statement about the
	// user. A failed re-install clears it; a success or the next hook event sets it.
	hooked atomic.Bool
	mu     sync.RWMutex
	bound  map[int]bool

	// advisory: the supervisor skips its state cross-check while input is blocked
	blockedHint atomic.Bool

	startOnce sync.Once
	started   atomic.Bool
	quit      chan struct{}
	done      chan struct{}

	// owned by the dispatcher
	det       *ComboDetector
	callbacks map[int]HotkeyCallback
	installed bool
	muted     int
	blocked   int
	opened    uint64 // e.open when the last mute/block period ended ...
	drained   uint64 // ... and the last value the listener had read when its queue was empty

	lastBarrier comboBarrier // owned by the listener
}

var errComboEngineClosed = errors.New("combo engine closed")

func newComboEngine(t comboTransport, snapshot func() []uint32) *comboEngine {
	return newComboEngineSized(t, snapshot, comboQueueLimit)
}

func newComboEngineSized(t comboTransport, snapshot func() []uint32, size int) *comboEngine {
	return &comboEngine{
		in:         make(chan comboMsg, size),
		transport:  t,
		snapshot:   snapshot,
		wake:       make(chan struct{}, 1),
		reportWait: comboReportWait,
		fire:       func(id int, epoch uint64, cb HotkeyCallback) { go cb(id, epoch) },
		quit:       make(chan struct{}),
		done:       make(chan struct{}),
		bound:      map[int]bool{},
		det:        NewComboDetector(),
		callbacks:  map[int]HotkeyCallback{},
	}
}

func (e *comboEngine) run() {
	e.startOnce.Do(func() { e.started.Store(true); go e.loop() })
}

func (e *comboEngine) loop() {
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

func (e *comboEngine) close() {
	e.run()
	select {
	case <-e.quit:
	default:
		close(e.quit)
	}
	<-e.done
}

// push runs inside the hook callback: atomics and a non-blocking send of a value, no lock, no
// allocation. A full channel drops the event; the hole in Seq tells the dispatcher.
func (e *comboEngine) push(ev ComboEvent) {
	e.mods.stamp(&ev)
	ev.Seq = e.seq.Add(1)
	if !e.hooked.Load() {
		e.hooked.Store(true)
	}
	if ev.Ours {
		e.ours.Add(1) // after stamp: whoever reads the count also reads every earlier user event
		select {
		case e.wake <- struct{}{}:
		default:
		}
	}
	e.offer(ev)
}

func (e *comboEngine) offer(ev ComboEvent) {
	select {
	case e.in <- comboMsg{ev: ev}:
	default:
	}
}

func (e *comboEngine) send(c *comboCtl, stop <-chan struct{}) error {
	e.run()
	select {
	case e.in <- comboMsg{ctl: c}:
		return nil
	case <-e.quit:
		return errComboEngineClosed
	case <-stop:
		return errComboEngineClosed
	}
}

func (e *comboEngine) call(c *comboCtl) error {
	c.reply = make(chan error, 1)
	if err := e.send(c, nil); err != nil {
		return err
	}
	select {
	case err := <-c.reply:
		return err
	case <-time.After(chordCtlTimeout):
		return errors.New("combo engine did not answer")
	}
}

// owns reports whether the engine holds id (a combo bound to the event stream).
func (e *comboEngine) owns(id int) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.bound[id]
}

// heldByUser reports whether the user holds the sided modifier vk; known is false without a hook.
func (e *comboEngine) heldByUser(vk uint32) (held, known bool) {
	return e.mods.held(vk), e.hooked.Load()
}

// heldSince is heldByUser with proof: known only if the hook has reported seen of our events (the caller
// adds the number it sent to the count from before). A hook that did not is blind, whatever the reason: what
// is remembered of the user's hand is then dropped, not only distrusted now.
func (e *comboEngine) heldSince(vk uint32, seen uint64) (held, known bool) {
	if !e.reported(seen) || !e.hooked.Load() {
		e.mods.forget()
		return false, false
	}
	return e.mods.held(vk), true
}

// reported waits, bounded, until the hook has reported seen of our events. After one miss it does not wait
// again until the hook reports something. Only the running script calls it.
func (e *comboEngine) reported(seen uint64) bool {
	n := e.ours.Load()
	if n >= seen {
		return true
	}
	if !e.hooked.Load() || e.missed.Load() == n+1 {
		return false
	}
	t := time.NewTimer(e.reportWait)
	defer t.Stop()
	for e.ours.Load() < seen {
		select {
		case <-e.wake:
		case <-t.C:
			n := e.ours.Load()
			e.missed.Store(n + 1)
			return n >= seen
		}
	}
	return true
}

// scriptModifier is told of a script's own modifier: before it presses it, and after it let go.
func (e *comboEngine) scriptModifier(vk uint32, down bool) {
	if down {
		e.mods.scriptDown(vk, e.modsDown)
		return
	}
	if s, _ := e.mods.load(); s.script&comboMaskBit(vk) != 0 {
		// a WM_HOTKEY posted while the script held it may still be unread (see claim)
		e.scriptGone[familyIndex(vk)].Store(e.open.Add(1))
	}
	e.mods.scriptUp(vk)
}

func (e *comboEngine) modsDown() uint32 { return modMask(e.snapshot()) }

func familyIndex(vk uint32) int {
	for i, v := range comboMaskVKs {
		if v == vk {
			return i / 2
		}
	}
	return 0
}

// scriptHeldSince reports whether a script alone held one of the families until after the listener last
// emptied its queue: a WM_HOTKEY read now may come from that time.
func (e *comboEngine) scriptHeldSince(fams uint8) bool {
	for i := range e.scriptGone {
		if fams&(1<<chordVKs[comboMaskVKs[2*i]].Fam) != 0 && e.drained < e.scriptGone[i].Load() {
			return true
		}
	}
	return false
}

// The listener forwards every WM_HOTKEY of a combo into the stream (hotkey) and says when its queue was
// empty (idle), with a barrier it read BEFORE it peeked. Windows posts a press's WM_HOTKEY after the
// hook callbacks for that press returned, so the press always comes first; and once the queue is empty
// after a later event of the same origin began, no more WM_HOTKEY can come from the earlier press.
func (e *comboEngine) barrier() comboBarrier {
	return comboBarrier{seq: e.seq.Load(), open: e.open.Load()}
}

func (e *comboEngine) hotkey(id int, at comboBarrier, epoch uint64) {
	_ = e.send(&comboCtl{kind: cctlHotkey, id: id, at: at, epoch: epoch}, nil)
}

func (e *comboEngine) idle(at comboBarrier) {
	if at != e.lastBarrier && e.started.Load() {
		e.lastBarrier = at
		_ = e.send(&comboCtl{kind: cctlDrained, at: at}, nil)
	}
}

func (e *comboEngine) register(id int, vk uint32, hk model.Hotkey, cb HotkeyCallback) error {
	return e.call(&comboCtl{kind: cctlRegister, id: id, vk: vk, hk: hk, cb: cb})
}

func (e *comboEngine) unregister(id int) {
	_ = e.call(&comboCtl{kind: cctlUnregister, id: id})
}

func (e *comboEngine) unregisterAll() {
	if e.started.Load() {
		_ = e.call(&comboCtl{kind: cctlUnregisterAll})
	}
}

func (e *comboEngine) setMuted(on bool)   { _ = e.send(&comboCtl{kind: cctlMute, on: on}, nil) }
func (e *comboEngine) setBlocked(on bool) { _ = e.send(&comboCtl{kind: cctlBlock, on: on}, nil) }

// observe feeds one physical key event the hooks of a keyboard lock or a key capture swallowed, so the
// key state stays true through the lock. An event the combo hook also saw changes nothing more.
func (e *comboEngine) observe(ev ComboEvent) {
	if e.started.Load() {
		ev.Swallowed = true
		e.mods.stamp(&ev)
		e.offer(ev)
	}
}

// recover asks the dispatcher to replace the hook (the watchdog's request).
func (e *comboEngine) recover(stop <-chan struct{}) error {
	c := &comboCtl{kind: cctlRecover, reply: make(chan error, 1)}
	if err := e.send(c, stop); err != nil {
		return err
	}
	select {
	case err := <-c.reply:
		return err
	case <-e.quit:
		return errComboEngineClosed
	case <-stop:
		return errComboEngineClosed
	}
}

func (e *comboEngine) process(m comboMsg) {
	if m.ctl != nil {
		e.applyCtl(m.ctl)
		return
	}
	e.feed(m.ev)
}

func (e *comboEngine) applyCtl(c *comboCtl) {
	switch c.kind {
	case cctlMute:
		if c.on {
			e.muted++
		} else if e.muted > 0 {
			e.muted--
			e.opened = e.open.Add(1)
		}
	case cctlBlock:
		if c.on {
			e.blocked++
		} else if e.blocked > 0 {
			e.blocked--
			e.opened = e.open.Add(1)
		}
		e.blockedHint.Store(e.blocked > 0)
	case cctlRecover:
		c.reply <- e.restoreHook()
	case cctlHotkey:
		e.claim(c)
	case cctlDrained:
		e.seenBefore(c.at.seq)
		e.det.Drained(c.at.seq)
		e.drained = c.at.open
	case cctlRegister:
		c.reply <- e.doRegister(c)
	case cctlUnregister:
		e.drop(c.id)
		c.reply <- nil
	case cctlUnregisterAll:
		for id := range e.callbacks {
			e.drop(id)
		}
		c.reply <- nil
	}
}

// seenBefore accounts for the events before seq: they were pushed before this message, or dropped.
func (e *comboEngine) seenBefore(seq uint64) {
	if seq > 0 {
		e.det.SeenUpTo(seq - 1)
	}
}

// restoreHook installs the hook, or replaces it. What is known to be held is kept: the next events and
// their samples correct it.
func (e *comboEngine) restoreHook() error {
	if e.installed {
		err := e.transport.reinstall()
		e.hooked.Store(err == nil)
		return err
	}
	if err := e.transport.install(e); err != nil {
		return err
	}
	e.installed = true
	held := e.snapshot()
	e.det.Reset(held)
	e.mods.reset(modMask(held))
	e.hooked.Store(true)
	return nil
}

func modMask(vks []uint32) uint32 {
	var m uint32
	for _, vk := range vks {
		m |= comboMaskBit(vk)
	}
	return m
}

// claim decides one WM_HOTKEY. A press the hook saw was decided there. A press it missed fires here,
// once, unless only a script holds one of the modifiers; that miss is also the evidence that the hook is
// gone or blind, so it is replaced first: the script this starts must be seen typing.
func (e *comboEngine) claim(c *comboCtl) {
	e.seenBefore(c.at.seq)
	cb := e.callbacks[c.id]
	if cb == nil {
		return
	}
	b := e.det.binding(c.id)
	verdict := e.det.Claim(c.id)
	if verdict == ClaimSeen {
		return
	}
	if verdict != ClaimFire {
		user, scripted := e.mods.userFams(), e.scriptHeldSince(b.fams)
		_ = e.restoreHook()
		if verdict == ClaimRepeat {
			return
		}
		held := e.snapshot()
		down := false
		for _, vk := range held {
			down = down || vk == b.vk
		}
		e.det.Missed(b.vk, down)
		// a message read before the listener emptied its queue may belong to the period that just ended
		if e.muted > 0 || e.blocked > 0 || e.drained < e.opened || b.fams&^user != 0 || scripted {
			return
		}
	}
	e.mods.learn(e.modsDown)
	e.fire(c.id, c.epoch, cb)
}

// doRegister binds the combo. A hook that cannot be installed is not an error: every press then comes
// through its WM_HOTKEY, and each one tries the hook again.
func (e *comboEngine) doRegister(c *comboCtl) error {
	if err := e.det.Add(c.id, c.vk, c.hk); err != nil {
		return err
	}
	e.callbacks[c.id] = c.cb
	e.mu.Lock()
	e.bound[c.id] = true
	e.mu.Unlock()
	if !e.installed {
		_ = e.restoreHook()
	}
	return nil
}

func (e *comboEngine) drop(id int) {
	delete(e.callbacks, id)
	e.det.Remove(id)
	e.mu.Lock()
	delete(e.bound, id)
	e.mu.Unlock()
	if len(e.callbacks) == 0 && e.installed {
		_ = e.transport.uninstall()
		e.installed = false
		e.hooked.Store(false)
	}
}

func (e *comboEngine) feed(ev ComboEvent) {
	// user events only update state while a lock or a capture is active; ours still fire
	allow := e.muted == 0 && (ev.Ours || e.blocked == 0)
	id := e.det.Feed(ev, allow)
	if id == 0 {
		return
	}
	cb := e.callbacks[id]
	if cb == nil {
		return
	}
	var epoch uint64
	if e.epoch != nil {
		epoch = e.epoch()
	}
	e.fire(id, epoch, cb)
}

// fireQueue runs callbacks one at a time in the order they were queued, on its own goroutine, so
// the dispatcher never blocks and R, T, Y presses reach the controller as R, T, Y. A callback that
// the engine no longer owns when its turn comes is skipped (unregister silences).
type fireQueue struct {
	mu    sync.Mutex
	items []fireItem
	wake  chan struct{}
	once  sync.Once
}

type fireItem struct {
	id    int
	epoch uint64
	cb    HotkeyCallback
	run   func(id int, epoch uint64, cb HotkeyCallback)
	still func(id int) bool
}

func (q *fireQueue) push(it fireItem) {
	q.once.Do(func() {
		q.wake = make(chan struct{}, 1)
		go q.loop()
	})
	q.mu.Lock()
	q.items = append(q.items, it)
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *fireQueue) loop() {
	for range q.wake {
		for {
			q.mu.Lock()
			if len(q.items) == 0 {
				q.mu.Unlock()
				break
			}
			it := q.items[0]
			q.items[0] = fireItem{}
			q.items = q.items[1:]
			q.mu.Unlock()
			if it.still(it.id) {
				it.run(it.id, it.epoch, it.cb)
			}
		}
	}
}
