package diag

import (
	"fmt"
	"sync/atomic"
	"time"
)

// SlowAfter is the hook callback duration, in microseconds, from which it is logged.
const SlowAfter = 5000

// Recorder owns the ring, the sink and the detector. Producers call put only; one goroutine runs step.
type Recorder struct {
	r      *ring
	start  time.Time
	seqN   atomic.Uint64
	fnSeq  func() uint64
	fnNow  func() int64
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
		wake: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
	rc.fnSeq = func() uint64 { return rc.seqN.Add(1) }
	rc.fnNow = rc.now
	return rc
}

func (rc *Recorder) now() int64 { return time.Since(rc.start).Microseconds() }

// put is the only call a hook or an injection path makes: sanitize, take a slot, copy. The wake after
// a run end is a non-blocking send made from the script goroutine, never from a hook.
func (rc *Recorder) put(e Entry) {
	rc.r.put(sanitize(e), rc.fnSeq, rc.fnNow)
	if e.Kind == KRun && e.Aux == RunEndCode {
		select {
		case rc.wake <- struct{}{}:
		default:
		}
	}
}

func (rc *Recorder) line(s string) {
	rc.buf = fmt.Appendf(rc.buf, "seq=%d t=%dus %s\n", rc.fnSeq(), rc.now(), s)
}

// step drains the ring into the sink and runs the detector once.
func (rc *Recorder) step() {
	rc.buf = rc.buf[:0]
	runEnded := false
	for {
		e, ok := rc.r.pop()
		if !ok {
			break
		}
		rc.det.Feed(e)
		rc.buf = append(append(rc.buf, e.Line()...), '\n')
		if e.Kind == KRun && e.Aux == RunEndCode {
			runEnded = true
		}
	}
	if n := rc.r.dropped.Swap(0); n > 0 {
		rc.line(fmt.Sprintf("DROPPED %d entries lost: the buffer was full", n))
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
