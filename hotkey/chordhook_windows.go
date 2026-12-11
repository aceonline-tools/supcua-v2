//go:build windows

package hotkey

import (
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	wmAppReinstall = 0x8001
	wmQuit         = 0x0012
	llmhfInjected  = 0x01

	chordWatchdogTick = 500 * time.Millisecond
	chordStrikesToFix = 2
)

type msllHook struct {
	ptX, ptY  int32
	mouseData uint32
	flags     uint32
	time      uint32
	extra     uintptr
}

var (
	chordKbdCB   = syscall.NewCallback(chordKbdProc)
	chordMouseCB = syscall.NewCallback(chordMouseProc)

	chordSink      atomic.Pointer[chordEngine]
	chordMirror    atomic.Uint32 // bit i = chordWatchVKs[i] down, as the hook saw it (all events)
	chordEventSeq  atomic.Uint64
	chordHooksLive atomic.Bool
)

// chordWatchVKs are the modifiers the watchdog cross-checks against GetAsyncKeyState.
var chordWatchVKs = [8]uint32{0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5, 0x5B, 0x5C}

func watchBit(vk uint32) uint32 {
	for i, w := range chordWatchVKs {
		if w == vk {
			return 1 << i
		}
	}
	return 0
}

// chordKbdProc is the WH_KEYBOARD_LL callback: copy, enqueue, pass on. It never blocks and never
// swallows.
func chordKbdProc(nCode int, wParam, lParam uintptr) uintptr {
	if nCode >= 0 {
		if e := chordSink.Load(); e != nil && (wParam == 0x100 || wParam == 0x104 || wParam == 0x101 || wParam == 0x105) {
			kb := *(**kbdHook)(unsafe.Pointer(&lParam))
			down := wParam == 0x100 || wParam == 0x104
			vk := SidedModifierVK(kb.vkCode, kb.scanCode, kb.flags)
			if b := watchBit(vk); b != 0 {
				if down {
					chordMirror.Or(b)
				} else {
					chordMirror.And(^b)
				}
			}
			chordEventSeq.Add(1)
			e.push(ChordEvent{VK: vk, Down: down, Injected: kb.flags&llkhfInjected != 0})
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return r
}

// chordMouseProc is the WH_MOUSE_LL callback. Mouse moves and wheel never leave it; only button
// downs and ups are queued.
func chordMouseProc(nCode int, wParam, lParam uintptr) uintptr {
	if nCode >= 0 {
		if e := chordSink.Load(); e != nil {
			var vk uint32
			var down bool
			switch wParam {
			case 0x201:
				vk, down = 1, true
			case 0x202:
				vk = 1
			case 0x204:
				vk, down = 2, true
			case 0x205:
				vk = 2
			case 0x207:
				vk, down = 4, true
			case 0x208:
				vk = 4
			case 0x20B:
				vk, down = 5, true
			case 0x20C:
				vk = 5
			}
			if vk != 0 {
				ms := *(**msllHook)(unsafe.Pointer(&lParam))
				chordEventSeq.Add(1)
				e.push(ChordEvent{VK: vk, Down: down, Mouse: true, Injected: ms.flags&llmhfInjected != 0})
			}
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return r
}

// winChordTransport installs the two LL hooks on one locked thread with its own message pump, and
// runs the health watchdog. Hooks exist only between install and uninstall.
type winChordTransport struct {
	mu     sync.Mutex
	tid    uint32
	exited chan struct{}
	wdStop chan struct{}
	wdDone chan struct{}
	engine *chordEngine
}

func (t *winChordTransport) install(e *chordEngine) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.engine = e
	type ready struct {
		tid uint32
		err error
	}
	rc := make(chan ready, 1)
	t.exited = make(chan struct{})
	exited := t.exited
	go func() {
		runtime.LockOSThread()
		defer close(exited)
		var msg [48]byte
		procPeekMessageHook.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0, 0) // creates the thread's queue
		hooks, err := setChordHooks()
		if err != nil {
			rc <- ready{err: err}
			return
		}
		chordMirror.Store(0)
		chordSink.Store(e)
		chordHooksLive.Store(true)
		rc <- ready{tid: currentThreadID()}
		for {
			r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			if *(*uint32)(unsafe.Pointer(&msg[8])) == wmAppReinstall {
				unsetChordHooks(hooks)
				chordHooksLive.Store(false)
				if hooks, err = setChordHooks(); err == nil {
					chordHooksLive.Store(true)
					chordMirror.Store(0)
					e.resync()
				}
			}
		}
		chordSink.Store(nil)
		if chordHooksLive.Swap(false) {
			unsetChordHooks(hooks)
		}
	}()
	res := <-rc
	if res.err != nil {
		<-exited
		return res.err
	}
	t.tid = res.tid
	t.wdStop, t.wdDone = make(chan struct{}), make(chan struct{})
	go t.watchdog(e, t.wdStop, t.wdDone)
	return nil
}

func (t *winChordTransport) uninstall() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.wdStop != nil {
		close(t.wdStop)
		<-t.wdDone
		t.wdStop = nil
	}
	if t.exited != nil {
		procPostThreadMessage.Call(uintptr(t.tid), wmQuit, 0, 0)
		<-t.exited
		t.exited = nil
	}
}

func (t *winChordTransport) postReinstall() {
	t.mu.Lock()
	tid := t.tid
	t.mu.Unlock()
	procPostThreadMessage.Call(uintptr(tid), wmAppReinstall, 0, 0)
}

type chordHooks struct{ kbd, mouse uintptr }

func setChordHooks() (chordHooks, error) {
	k, _, err := procSetWindowsHookEx.Call(13, chordKbdCB, 0, 0)
	if k == 0 {
		return chordHooks{}, err
	}
	m, _, err := procSetWindowsHookEx.Call(14, chordMouseCB, 0, 0)
	if m == 0 {
		procUnhookWindowsHookEx.Call(k)
		return chordHooks{}, err
	}
	return chordHooks{k, m}, nil
}

func unsetChordHooks(h chordHooks) {
	if h.kbd != 0 {
		procUnhookWindowsHookEx.Call(h.kbd)
	}
	if h.mouse != 0 {
		procUnhookWindowsHookEx.Call(h.mouse)
	}
}

func asyncModMask() uint32 {
	var m uint32
	for i, vk := range chordWatchVKs {
		if keyIsDown(vk) {
			m |= 1 << i
		}
	}
	return m
}

// watchdog detects lost events and silently removed hooks. Windows drops an LL hook that exceeds
// LowLevelHooksTimeout without telling the owner. Every tick it compares the modifier state the
// hook saw with GetAsyncKeyState; a mismatch with no event in between that persists for two ticks
// (or a hook that failed to re-install) re-installs the hooks and resyncs the detector.
func (t *winChordTransport) watchdog(e *chordEngine, stop, done chan struct{}) {
	defer close(done)
	tick := time.NewTicker(chordWatchdogTick)
	defer tick.Stop()
	var lastSeq uint64
	strikes := 0
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
		}
		seq := chordEventSeq.Load()
		bad := !chordHooksLive.Load()
		if !bad && e.active() && seq == lastSeq && chordMirror.Load() != asyncModMask() {
			strikes++
			bad = strikes >= chordStrikesToFix
		} else if !bad {
			strikes = 0
		}
		lastSeq = seq
		if bad {
			strikes = 0
			t.postReinstall()
		}
	}
}
