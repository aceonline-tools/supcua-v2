package diag

import (
	"fmt"
	"time"
)

// SlowAfter is the hook callback duration, in microseconds, from which it is logged.
const SlowAfter = 5000

// Recorder owns the ring, the sink and the detector. Producers call put only; one goroutine runs step.
type Recorder struct {
	r      *ring
	start  time.Time
	fnNow  func() int64
	texts  map[int64]string // consumer only: the text of pending KText entries
	textID int64
	sink   *sink
	det    Detector
	sample func() Sample
	wake   chan struct{}
	stop   chan struct{}
	done   chan struct{}
	buf    []byte
	fg     uint8
	snapAt int64 // time of the second run-end snapshot, 0 when none is due
}

func newRecorder(s *sink, size int, sample func() Sample) *Recorder {
	rc := &Recorder{r: newRing(size), start: time.Now(), sink: s, sample: sample,
		texts: map[int64]string{}, wake: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
	rc.fnNow = rc.now
	return rc
}

func (rc *Recorder) now() int64 { return time.Since(rc.start).Microseconds() }

// put is the only call a hook or an injection path makes: sanitize, take a slot, copy. The wake after
// a run end is a non-blocking send made from the script goroutine, never from a hook.
func (rc *Recorder) put(e Entry) {
	rc.r.put(sanitize(e), rc.fnNow)
	if e.Kind == KRun && e.Aux == RunEndCode {
		select {
		case rc.wake <- struct{}{}:
		default:
		}
	}
}

// line queues a consumer-made line through the ring, so it takes its seq and place like any entry.
func (rc *Recorder) line(s string) {
	rc.textID++
	rc.texts[rc.textID] = s
	if !rc.r.put(Entry{Kind: KText, N: rc.textID}, rc.fnNow) {
		delete(rc.texts, rc.textID)
	}
}

// drain writes every queued entry in slot order.
func (rc *Recorder) drain() (runEnded bool) {
	for {
		e, ok := rc.r.pop()
		if !ok {
			return
		}
		rc.det.Feed(e)
		if e.Kind == KText {
			rc.buf = fmt.Appendf(rc.buf, "seq=%d t=%dus %s\n", e.Seq, e.T, rc.texts[e.N])
			delete(rc.texts, e.N)
			continue
		}
		rc.buf = append(append(rc.buf, e.Line()...), '\n')
		if e.Kind == KRun && e.Aux == RunEndCode {
			runEnded = true
		}
	}
}

// step drains the ring into the sink and runs the detector once.
func (rc *Recorder) step() {
	rc.buf = rc.buf[:0]
	runEnded := rc.drain()
	if n := rc.r.dropped.Swap(0); n > 0 {
		rc.det.Invalidate() // events were lost: the hardware view may have missed some
		rc.line(fmt.Sprintf("DROPPED %d entries lost: the buffer was full; the hardware view is unknown until its next event", n))
	}
	s := rc.sample()
	if s.Fg != rc.fg {
		rc.fg = s.Fg
		rc.put(Entry{Kind: KState, Src: SrcDiag, Aux: [...]uint8{StFgUnknown, StFgNormal, StFgElevated}[min(int(s.Fg), 2)]})
	}
	now := rc.now()
	if runEnded {
		rc.line(rc.det.Snapshot("run-end", s))
		rc.snapAt = now + 500_000
	} else if rc.snapAt != 0 && now >= rc.snapAt {
		rc.line(rc.det.Snapshot("run-end+500ms", s))
		rc.snapAt = 0
	}
	for _, l := range rc.det.Tick(now, s) {
		rc.line(l)
	}
	rc.drain() // the lines made above, and what arrived meanwhile
	rc.sink.write(rc.buf)
}

func (rc *Recorder) loop() {
	defer close(rc.done)
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-rc.stop:
			rc.step()
			return
		case <-t.C:
		case <-rc.wake:
		}
		rc.step()
	}
}

func (rc *Recorder) close() {
	close(rc.stop)
	<-rc.done
	rc.sink.close()
}
