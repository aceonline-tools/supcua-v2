package hotkey

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

const (
	chordSuperTick   = 500 * time.Millisecond
	chordStrikes     = 2
	chordBackoffMin  = time.Second
	chordBackoffMax  = 30 * time.Second
	chordStopTimeout = 2 * time.Second
)

// Health mask: bits 0-7 are the modifiers the hook tracks, bits 8-12 the mouse buttons it reports.
var chordMaskVKs = [13]uint32{0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5, 0x5B, 0x5C, 0x01, 0x02, 0x04, 0x05, 0x06}

func chordMaskBit(vk uint32) uint32 {
	for i, v := range chordMaskVKs {
		if v == vk {
			return 1 << i
		}
	}
	return 0
}

// swapMouseBits exchanges the left and right button bits (GetAsyncKeyState reports physical buttons,
// the hook logical ones, and they differ when the buttons are swapped).
func swapMouseBits(m uint32) uint32 {
	l, r := uint32(1<<8), uint32(1<<9)
	out := m &^ (l | r)
	if m&l != 0 {
		out |= r
	}
	if m&r != 0 {
		out |= l
	}
	return out
}

// chordSupervisor is the hook health watchdog. Windows silently removes a low-level hook that
// exceeds its timeout. Every tick it compares the key/button state the hook saw (mirror) with
// GetAsyncKeyState (async); a mismatch with no event in between that persists for chordStrikes ticks,
// or hooks that are not live, starts a recovery: FENCE first (nothing fires), then re-install, then
// resync (snapshot + unfence). A failed re-install leaves the fence up, reports
// ReasonChordHookUnavailable and retries with exponential backoff.
type chordSupervisor struct {
	e         *chordEngine
	tick      time.Duration
	mirror    func() uint32
	async     func() uint32
	seq       func() uint64
	live      func() bool
	reinstall func(stop <-chan struct{}) error

	beforeReinstall        func()           // tests only
	ticks                  <-chan time.Time // tests only: replaces the ticker
	now                    func() time.Time // tests only: replaces time.Now
	backoffMin, backoffMax time.Duration    // zero: chordBackoffMin / chordBackoffMax

	stopCh   chan struct{}
	doneCh   chan struct{}
	stopping atomic.Bool
	once     sync.Once
}

func (s *chordSupervisor) start() {
	s.stopCh, s.doneCh = make(chan struct{}), make(chan struct{})
	go s.loop()
}

// stop ends the supervisor: no re-install starts after it returns or while it runs, and the join is
// bounded (a recovery parked in a callback is abandoned, it cannot touch the hooks afterwards).
func (s *chordSupervisor) stop() {
	s.once.Do(func() {
		s.stopping.Store(true)
		close(s.stopCh)
		select {
		case <-s.doneCh:
		case <-time.After(chordStopTimeout):
		}
	})
}

func (s *chordSupervisor) loop() {
	defer close(s.doneCh)
	ticks, now := s.ticks, s.now
	if ticks == nil {
		t := time.NewTicker(s.tick)
		defer t.Stop()
		ticks = t.C
	}
	if now == nil {
		now = time.Now
	}
	var lastSeq uint64
	strikes := 0
	lo, hi := s.backoffMin, s.backoffMax
	if lo == 0 {
		lo = chordBackoffMin
	}
	if hi == 0 {
		hi = chordBackoffMax
	}
	backoff := lo
	var retryAt time.Time
	failed := false // the last recovery failed: every retry waits for retryAt, whatever live() says
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticks:
		}
		seq := s.seq()
		need := false
		switch {
		case failed:
			need = !now().Before(retryAt)
		case !s.live():
			need = true
		case seq == lastSeq && !s.e.blockedHint.Load() && s.mirror() != s.async():
			strikes++
			need = strikes >= chordStrikes
		default:
			strikes = 0
		}
		lastSeq = seq
		if !need {
			continue
		}
		strikes = 0
		ok := s.recover()
		if s.stopping.Load() {
			return // an abandoned recovery reports nothing, success or failure
		}
		if ok {
			backoff, failed = lo, false
			s.e.reportHealth("")
			continue
		}
		failed = true
		s.e.reportHealth(ReasonChordHookUnavailable)
		retryAt = now().Add(backoff)
		if backoff *= 2; backoff > hi {
			backoff = hi
		}
	}
}

func (s *chordSupervisor) recover() bool {
	if s.stopping.Load() || s.e.fence(s.stopCh) != nil {
		return false
	}
	if s.beforeReinstall != nil {
		s.beforeReinstall()
	}
	if s.stopping.Load() {
		return false
	}
	if err := s.reinstall(s.stopCh); err != nil {
		return false
	}
	return s.e.resync(s.stopCh) == nil
}

var errChordHookBusy = errors.New("previous modifier-only hook thread has not exited")

// chordLifetime owns one hook-thread lifetime at a time. A lifetime whose exit was not confirmed
// stays owned together with its quit request: every later retire (the next uninstall or install
// attempt) re-sends the quit and waits again, bounded. begin refuses a successor until the owned
// thread has exited, so two hook threads, and their cleanup of the shared hook globals, never overlap.
type chordLifetime struct {
	mu     sync.Mutex
	exited <-chan struct{}
	quit   func() bool // asks the thread to exit; false: the request could not be sent
}

// begin retires a still-owned lifetime (waiting up to d) and, once it has exited, takes ownership
// of the new one.
func (l *chordLifetime) begin(exited <-chan struct{}, quit func() bool, d time.Duration) error {
	if !l.retire(d) {
		return errChordHookBusy
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.exited != nil {
		return errChordHookBusy
	}
	l.exited, l.quit = exited, quit
	return nil
}

// retire sends the owned thread its quit request (again, if an earlier one failed or went
// unanswered) and waits up to d for it to exit. It reports whether no lifetime is owned anymore.
func (l *chordLifetime) retire(d time.Duration) bool {
	l.mu.Lock()
	ex, quit := l.exited, l.quit
	l.mu.Unlock()
	if ex == nil {
		return true
	}
	select {
	case <-ex:
	default:
		if quit != nil {
			quit()
		}
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-ex:
		case <-t.C:
			return false
		}
	}
	l.mu.Lock()
	if l.exited == ex {
		l.exited, l.quit = nil, nil
	}
	l.mu.Unlock()
	return true
}

// chordReplyBox carries the hook thread's answer to one re-install request. Each request has its
// own sequence number; an answer to an earlier, abandoned request is discarded, never taken as the
// answer to a later one.
type chordReplyBox struct {
	seq atomic.Uint64
	ch  chan chordSeqReply
}

type chordSeqReply struct {
	seq uint64
	err error
}

func newChordReplyBox() *chordReplyBox { return &chordReplyBox{ch: make(chan chordSeqReply, 1)} }

// next allocates the sequence number of a new request.
func (b *chordReplyBox) next() uint64 { return b.seq.Add(1) }

// answer is the hook thread's side: it never blocks and replaces an unread older answer.
func (b *chordReplyBox) answer(seq uint64, err error) {
	for {
		select {
		case b.ch <- chordSeqReply{seq, err}:
			return
		default:
			select {
			case <-b.ch:
			default:
			}
		}
	}
}

var errChordReplyTimeout = errors.New("hook thread did not answer")

// wait returns the answer to request seq, discarding answers to other requests.
func (b *chordReplyBox) wait(seq uint64, stop <-chan struct{}, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	for {
		select {
		case r := <-b.ch:
			if r.seq == seq {
				return r.err
			}
		case <-stop:
			return errors.New("stopped")
		case <-t.C:
			return errChordReplyTimeout
		}
	}
}
