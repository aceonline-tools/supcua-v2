//go:build windows

package hotkey

import (
	"errors"
	"github.com/yanmad27/supcua-v2/diag"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/yanmad27/supcua-v2/executor"
)

// The combo hook is a keyboard-only WH_KEYBOARD_LL hook on its own locked thread with its own
// message pump (no mouse hook), installed while at least one modifier+key hotkey is registered.
// It observes only: its callback copies the event into the engine's channel and calls
// CallNextHookEx, never swallows, takes no lock and allocates nothing. For a main key's down it also
// samples GetAsyncKeyState, which still reads the state BEFORE this event (LowLevelKeyboardProc docs)
// and after the earlier ones. A SendInput batch is not atomic while a low-level hook is installed, so a
// sample may miss our event just before it; ComboDetector allows for that.

var (
	comboKbdCB    = syscall.NewCallback(comboKbdProc)
	comboSink     atomic.Pointer[comboEngine]
	comboMirror   atomic.Uint32 // modifier bits as the hook saw them (all events, ours too)
	comboHookLive atomic.Bool
)

func comboKbdProc(nCode int, wParam, lParam uintptr) uintptr {
	t0 := diag.Now()
	if nCode >= 0 {
		if e := comboSink.Load(); e != nil && (wParam == 0x100 || wParam == 0x104 || wParam == 0x101 || wParam == 0x105) {
			kb := *(**kbdHook)(unsafe.Pointer(&lParam))
			down := wParam == 0x100 || wParam == 0x104
			vk := SidedModifierVK(kb.vkCode, kb.scanCode, kb.flags)
			diag.Hook(diag.SrcCombo, vk, kb.scanCode, kb.flags, kb.extra, !down)
			if b := comboMaskBit(vk); b != 0 {
				if down {
					comboMirror.Or(b)
				} else {
					comboMirror.And(^b)
				}
			}
			ev := ComboEvent{VK: vk, Down: down, Ours: kb.extra == executor.InjectMarker}
			if comboMaskBit(vk) == 0 {
				if down {
					ev.Held = sampleHeld(vk, keyIsDown)
				}
			} else if ev.Ours && keyIsDown(vk) {
				ev.Held = heldSelf
			}
			e.push(ev)
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	diag.Slow(diag.SrcCombo, t0)
	return r
}

func asyncModMask() uint32 {
	var m uint32
	for i, vk := range comboMaskVKs {
		if keyIsDown(vk) {
			m |= 1 << i
		}
	}
	return m
}

func setComboHook() (uintptr, error) {
	h, _, err := procSetWindowsHookEx.Call(13, comboKbdCB, 0, 0)
	if h == 0 {
		diag.State(diag.SrcCombo, diag.StHookFailed, diagErrno(err))
		return 0, err
	}
	diag.State(diag.SrcCombo, diag.StHookInstalled, 0)
	return h, nil
}

type winComboTransport struct {
	life chordLifetime
	mu   sync.Mutex
	cur  *winComboRun
}

type winComboRun struct {
	tid     uint32
	replies *chordReplyBox
	sup     *comboSupervisor
	closing atomic.Bool
}

func (t *winComboTransport) install(e *comboEngine) error {
	type ready struct {
		tid uint32
		err error
	}
	rc := make(chan ready, 1)
	exited := make(chan struct{})
	var tid atomic.Uint32
	quit := func() bool {
		r, _, _ := procPostThreadMessage.Call(uintptr(tid.Load()), wmQuit, 0, 0)
		return r != 0
	}
	if err := t.life.begin(exited, quit, 200*time.Millisecond); err != nil {
		return err
	}
	replies := newChordReplyBox()
	go func() {
		runtime.LockOSThread()
		defer close(exited)
		var msg [48]byte
		procPeekMessageHook.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0, 0) // creates the thread's queue
		hk, err := setComboHook()
		if err != nil {
			rc <- ready{err: err}
			return
		}
		comboMirror.Store(asyncModMask())
		comboSink.Store(e)
		if diag.Enabled {
			diag.SetHookView(func() (uint32, uint32, uint32) {
				s := e.mods.st.Load()
				return comboMirror.Load(), s & 0xFF, s >> 8 & 0xFF
			})
		}
		comboHookLive.Store(true)
		tid.Store(currentThreadID())
		rc <- ready{tid: tid.Load()}
		for {
			r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			if *(*uint32)(unsafe.Pointer(&msg[8])) == wmAppReinstall {
				procUnhookWindowsHookEx.Call(hk)
				diag.State(diag.SrcCombo, diag.StHookRemoved, 0)
				comboHookLive.Store(false)
				var rerr error
				if hk, rerr = setComboHook(); rerr == nil {
					diag.State(diag.SrcCombo, diag.StHookReplaced, 0)
					comboMirror.Store(asyncModMask())
					comboHookLive.Store(true)
				}
				replies.answer(uint64(*(*uintptr)(unsafe.Pointer(&msg[16]))), rerr)
			}
		}
		comboSink.Store(nil)
		if comboHookLive.Swap(false) {
			procUnhookWindowsHookEx.Call(hk)
			diag.State(diag.SrcCombo, diag.StHookRemoved, 0)
		}
	}()
	res := <-rc
	if res.err != nil {
		<-exited
		return res.err
	}
	run := &winComboRun{tid: res.tid, replies: replies}
	run.sup = &comboSupervisor{e: e}
	t.mu.Lock()
	t.cur = run
	t.mu.Unlock()
	run.sup.start()
	return nil
}

// comboReinstallTimeout bounds how long the dispatcher waits for the hook thread, which only pumps.
const comboReinstallTimeout = 500 * time.Millisecond

func (t *winComboTransport) reinstall() error {
	t.mu.Lock()
	r := t.cur
	t.mu.Unlock()
	if r == nil {
		return errors.New("combo hook is not installed")
	}
	return r.reinstall()
}

func (r *winComboRun) reinstall() error {
	if r.closing.Load() {
		return errors.New("combo hook is shutting down")
	}
	seq := r.replies.next()
	if ok, _, err := procPostThreadMessage.Call(uintptr(r.tid), wmAppReinstall, uintptr(seq), 0); ok == 0 {
		return err
	}
	return r.replies.wait(seq, nil, comboReinstallTimeout)
}

func (t *winComboTransport) uninstall() error {
	t.mu.Lock()
	run := t.cur
	t.cur = nil
	t.mu.Unlock()
	if run != nil {
		run.closing.Store(true)
		run.sup.stop()
	}
	if !t.life.retire(2 * time.Second) {
		comboSink.Store(nil)
		return errChordHookBusy
	}
	return nil
}

// comboSupervisor is the hook health watchdog (Windows silently removes a low-level hook that
// exceeds its timeout). Every tick it asks the dispatcher for a re-install when the hook is not live, or
// when the modifier state the hook saw differs from GetAsyncKeyState with no event in between for two
// ticks; a failure is retried with backoff. No trigger depends on it: a press the hook missed comes
// through its WM_HOTKEY, which re-installs the hook at once.
type comboSupervisor struct {
	e        *comboEngine
	stopCh   chan struct{}
	doneCh   chan struct{}
	stopping atomic.Bool
	once     sync.Once
}

func (s *comboSupervisor) start() {
	s.stopCh, s.doneCh = make(chan struct{}), make(chan struct{})
	go s.loop()
}

func (s *comboSupervisor) stop() {
	s.once.Do(func() {
		s.stopping.Store(true)
		close(s.stopCh)
		select {
		case <-s.doneCh:
		case <-time.After(chordStopTimeout):
		}
	})
}

func (s *comboSupervisor) loop() {
	defer close(s.doneCh)
	t := time.NewTicker(chordSuperTick)
	defer t.Stop()
	var lastSeq uint64
	strikes := 0
	backoff, retryAt, failed := chordBackoffMin, time.Time{}, false
	for {
		select {
		case <-s.stopCh:
			return
		case <-t.C:
		}
		seq := s.e.seq.Load()
		need := false
		switch {
		case failed:
			need = !time.Now().Before(retryAt)
		case !comboHookLive.Load():
			need = true
			diag.State(diag.SrcCombo, diag.StHookLost, 0)
		case seq == lastSeq && !s.e.blockedHint.Load() && comboMirror.Load() != asyncModMask():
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
		diag.State(diag.SrcCombo, diag.StRecover, 0)
		ok := !s.stopping.Load() && s.e.recover(s.stopCh) == nil
		if s.stopping.Load() {
			return
		}
		if ok {
			backoff, failed = chordBackoffMin, false
			continue
		}
		failed = true
		retryAt = time.Now().Add(backoff)
		if backoff *= 2; backoff > chordBackoffMax {
			backoff = chordBackoffMax
		}
	}
}

func diagErrno(err error) uint32 {
	var e syscall.Errno
	if errors.As(err, &e) {
		return uint32(e)
	}
	return 0
}
