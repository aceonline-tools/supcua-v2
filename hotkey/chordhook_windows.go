//go:build windows

package hotkey

import (
	"errors"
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
)

var (
	procGetTickCount      = syscall.NewLazyDLL("kernel32.dll").NewProc("GetTickCount")
	procGetSystemMetrics  = user32DLL.NewProc("GetSystemMetrics")
	procSystemParamsInfoW = user32DLL.NewProc("SystemParametersInfoW")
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
	chordMirror    atomic.Uint32 // chordMaskVKs bits as the hook saw them (all events, injected too)
	chordEventSeq  atomic.Uint64
	chordHooksLive atomic.Bool
)

func tickCount() uint32 {
	r, _, _ := procGetTickCount.Call()
	return uint32(r)
}

// keyboardRepeatWindow is how long a held key may go without a down/repeat event before it is
// considered released: the keyboard delay, one repeat period and a margin, capped at 1.2 s.
func keyboardRepeatWindow() uint32 {
	var delay, speed uint32 // SPI_GETKEYBOARDDELAY 0x16 (0..3 -> 250..1000 ms), SPI_GETKEYBOARDSPEED 0x0A (0..31)
	procSystemParamsInfoW.Call(0x16, 0, uintptr(unsafe.Pointer(&delay)), 0)
	procSystemParamsInfoW.Call(0x0A, 0, uintptr(unsafe.Pointer(&speed)), 0)
	return repeatWindowMs(delay, speed)
}

// chordKbdProc is the WH_KEYBOARD_LL callback: copy, send, pass on. No lock, no allocation, never
// swallows.
func chordKbdProc(nCode int, wParam, lParam uintptr) uintptr {
	if nCode >= 0 {
		if e := chordSink.Load(); e != nil && (wParam == 0x100 || wParam == 0x104 || wParam == 0x101 || wParam == 0x105) {
			kb := *(**kbdHook)(unsafe.Pointer(&lParam))
			down := wParam == 0x100 || wParam == 0x104
			vk := SidedModifierVK(kb.vkCode, kb.scanCode, kb.flags)
			if b := chordMaskBit(vk); b != 0 {
				if down {
					chordMirror.Or(b)
				} else {
					chordMirror.And(^b)
				}
			}
			chordEventSeq.Add(1)
			e.push(ChordEvent{VK: vk, Down: down, Injected: kb.flags&llkhfInjected != 0, Time: kb.time})
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return r
}

// chordMouseProc is the WH_MOUSE_LL callback. Moves and wheel never leave it; only button downs and
// ups are sent.
func chordMouseProc(nCode int, wParam, lParam uintptr) uintptr {
	if nCode >= 0 {
		if e := chordSink.Load(); e != nil {
			var vk uint32
			var down bool
			ms := *(**msllHook)(unsafe.Pointer(&lParam))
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
			case 0x20B, 0x20C:
				vk, down = 5, wParam == 0x20B
				if ms.mouseData>>16 == 2 {
					vk = 6
				}
			}
			if vk != 0 {
				if b := chordMaskBit(vk); b != 0 {
					if down {
						chordMirror.Or(b)
					} else {
						chordMirror.And(^b)
					}
				}
				chordEventSeq.Add(1)
				e.push(ChordEvent{VK: vk, Down: down, Mouse: true, Injected: ms.flags&llmhfInjected != 0, Time: ms.time})
			}
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return r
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

// asyncMask is the GetAsyncKeyState view of the health mask.
func asyncMask() uint32 {
	var m uint32
	for i, vk := range chordMaskVKs {
		if keyIsDown(vk) {
			m |= 1 << i
		}
	}
	if r, _, _ := procGetSystemMetrics.Call(23); r != 0 { // SM_SWAPBUTTON
		m = swapMouseBits(m)
	}
	return m
}

// winChordTransport installs the two LL hooks on one locked thread with its own message pump, and
// runs the health supervisor. Hooks exist only between install and uninstall.
type winChordTransport struct {
	mu      sync.Mutex
	tid     uint32
	exited  chan struct{}
	reres   chan error
	sup     *chordSupervisor
	closing bool
}

func (t *winChordTransport) install(e *chordEngine) error {
	type ready struct {
		tid uint32
		err error
	}
	rc := make(chan ready, 1)
	exited := make(chan struct{})
	reres := make(chan error, 1)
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
		chordMirror.Store(asyncMask())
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
				var rerr error
				if hooks, rerr = setChordHooks(); rerr == nil {
					chordMirror.Store(asyncMask())
					chordHooksLive.Store(true)
				}
				select {
				case reres <- rerr:
				default:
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
	sup := &chordSupervisor{
		e: e, tick: chordSuperTick,
		mirror: chordMirror.Load, async: asyncMask, seq: chordEventSeq.Load, live: chordHooksLive.Load,
		reinstall: t.reinstall,
	}
	t.mu.Lock()
	t.tid, t.exited, t.reres, t.sup, t.closing = res.tid, exited, reres, sup, false
	t.mu.Unlock()
	sup.start()
	return nil
}

// reinstall asks the hook thread to unhook and re-hook, and waits for its answer.
func (t *winChordTransport) reinstall(stop <-chan struct{}) error {
	t.mu.Lock()
	tid, reres, closing := t.tid, t.reres, t.closing
	t.mu.Unlock()
	if closing {
		return errors.New("chord hooks are shutting down")
	}
	select { // drop a stale answer
	case <-reres:
	default:
	}
	if r, _, err := procPostThreadMessage.Call(uintptr(tid), wmAppReinstall, 0, 0); r == 0 {
		return err
	}
	select {
	case err := <-reres:
		return err
	case <-stop:
		return errors.New("stopped")
	case <-time.After(3 * time.Second):
		return errors.New("hook thread did not answer")
	}
}

// uninstall takes its state under the mutex, releases it, then joins: the supervisor first (so no
// re-install can be posted afterwards), then the hook thread, both bounded.
func (t *winChordTransport) uninstall() {
	t.mu.Lock()
	tid, exited, sup := t.tid, t.exited, t.sup
	t.closing = true
	t.exited, t.sup = nil, nil
	t.mu.Unlock()
	if sup != nil {
		sup.stop()
	}
	if exited == nil {
		return
	}
	if r, _, _ := procPostThreadMessage.Call(uintptr(tid), wmQuit, 0, 0); r == 0 {
		chordSink.Store(nil) // thread already gone; callbacks must not reach the engine
	}
	select {
	case <-exited:
	case <-time.After(2 * time.Second):
		chordSink.Store(nil)
	}
}
