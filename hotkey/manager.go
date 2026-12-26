//go:build windows

package hotkey

import (
	"fmt"
	"log"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/yanmad27/supcua-v2/latency"
	"github.com/yanmad27/supcua-v2/model"
)

var (
	user32DLL              = syscall.NewLazyDLL("user32.dll")
	procRegisterHotKey     = user32DLL.NewProc("RegisterHotKey")
	procUnregisterHotKey   = user32DLL.NewProc("UnregisterHotKey")
	procPeekMessage        = user32DLL.NewProc("PeekMessageW")
	procGetAsyncKeyState   = user32DLL.NewProc("GetAsyncKeyState")
	procGetCurrentThreadID = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")
)

const (
	wmHotkey = 0x0312
	pmRemove = 0x0001
)

// bareModifierVKCodes are keys that RegisterHotKey cannot use as the hotkey key
// because Windows consumes them as modifiers before hotkey processing.
var bareModifierVKCodes = map[uint32]bool{
	0xA0: true, // VK_LSHIFT
	0xA1: true, // VK_RSHIFT
	0xA2: true, // VK_LCONTROL
	0xA3: true, // VK_RCONTROL
	0xA4: true, // VK_LMENU (LAlt)
	0xA5: true, // VK_RMENU (RAlt)
	0x5B: true, // VK_LWIN
	0x5C: true, // VK_RWIN
}

// HotkeyCallback is invoked when a registered hotkey is pressed; epoch is the EpochSource value
// read on the listener thread when the press was detected.
type HotkeyCallback func(hotkeyID int, epoch uint64)

// Manager handles global hotkey registration and dispatching on Windows.
// All Win32 calls happen on a single locked OS thread.
type Manager struct {
	mu           sync.RWMutex
	callbacks    map[int]HotkeyCallback
	gate         *pressGate
	nextID       int
	registerCh   chan *regRequest
	unregisterCh chan unregRequest

	polls         pollSet
	previewWanted atomic.Bool
	previewRun    previewRunner

	listenerTID atomic.Uint32

	pollMute pollMute
	epoch    func() uint64

	chords *chordEngine

	combos    *comboEngine
	comboFire fireQueue
	comboIDs  map[int]bool // registrations whose WM_HOTKEY goes to the combo engine; listener thread only
}

// SetSuspended marks a Settings recording as active (calls nest). It only affects the polled
// bare-modifier keys: a key seen down while recording does not fire on its later release. Whether
// an action may run is decided by the app controller (SetHotkeyRecording), not here.
func (m *Manager) SetSuspended(on bool) {
	m.pollMute.set(on)
	m.chords.setMuted(on)
	m.combos.setMuted(on)
}

// SetChordHealthObserver registers fn, called with ReasonChordHookUnavailable while the low-level
// hooks cannot be re-installed (modifier-only hotkeys fire nothing then) and with "" once they are
// back. It runs on the hook supervisor goroutine.
func (m *Manager) SetChordHealthObserver(fn func(reason string)) {
	if fn == nil {
		m.chords.health.Store(nil)
		return
	}
	m.chords.health.Store(&fn)
}

// SetInputBlocked marks a keyboard/mouse lock or a key capture as active (calls nest). Those hooks
// swallow physical input, so legacy hotkeys cannot fire meanwhile; modifier-only hotkeys are held
// to the same rule: nothing fires while blocked, and the state is resynced at every transition.
func (m *Manager) SetInputBlocked(on bool) {
	m.chords.setBlocked(on)
	m.combos.setBlocked(on)
}

// ObserveKey reports a physical key event that a keyboard lock or a key capture swallowed, so the
// combo key state stays true through the lock (modifier-only detection is unaffected).
func (m *Manager) ObserveKey(vk, scan, flags uint32, down bool) {
	ev := ComboEvent{VK: SidedModifierVK(vk, scan, flags), Down: down}
	if keyIsDown(ev.VK) {
		ev.Held = heldSelf
	}
	m.combos.observe(ev)
}

// ModifierHeldByUser reports whether the user physically holds the sided modifier vk, whatever scripts
// did to its key state. known is false while no combo hook is installed.
func (m *Manager) ModifierHeldByUser(vk uint32) (held, known bool) { return m.combos.heldByUser(vk) }

// InjectedSeen counts this app's key events the combo hook has reported.
func (m *Manager) InjectedSeen() uint64 { return m.combos.ours.Load() }

// ConfirmInjected reports whether the hook reported n more of them than before; if not, it is blind and what
// it knew about held modifiers is forgotten.
func (m *Manager) ConfirmInjected(before uint64, n int) bool { return m.combos.confirm(before, n) }

// SetEpochSource sets the stamp read for every hotkey event at detection, before it is dispatched.
// Call it before ListenForHotkeys.
func (m *Manager) SetEpochSource(f func() uint64) { m.epoch = f }

func (m *Manager) stamp() uint64 {
	if m.epoch == nil {
		return 0
	}
	return m.epoch()
}

// registerThreadHook, when set (tests only), receives the OS thread id RegisterHotKey ran on.
var registerThreadHook func(tid uint32)

func currentThreadID() uint32 {
	id, _, _ := procGetCurrentThreadID.Call()
	return uint32(id)
}

// ListenerThreadID is the OS thread that owns every registration and receives WM_HOTKEY (0
// until ListenForHotkeys has started).
func (m *Manager) ListenerThreadID() uint32 { return m.listenerTID.Load() }

// NewManager creates a hotkey Manager.
func NewManager() *Manager {
	m := &Manager{
		callbacks:    make(map[int]HotkeyCallback),
		comboIDs:     make(map[int]bool),
		nextID:       1,
		registerCh:   make(chan *regRequest, 32),
		unregisterCh: make(chan unregRequest, 32),
	}
	m.gate = newPressGate()
	m.chords = newChordEngine(&winChordTransport{}, func() []uint32 { return snapshotVKs(keyIsDown) })
	m.chords.epoch = m.stamp
	m.combos = newComboEngine(&winComboTransport{}, func() []uint32 { return snapshotVKs(keyIsDown) })
	m.combos.epoch = m.stamp
	m.combos.fire = func(id int, epoch uint64, cb HotkeyCallback) {
		m.comboFire.push(fireItem{id: id, epoch: epoch, cb: cb, run: m.fire, still: m.combos.owns})
	}
	m.chords.clock = tickCount
	m.chords.staleAge = keyboardRepeatWindow
	m.previewRun.install = installPreviewHook(&m.polls.mask)
	m.previewRun.handle = func(ev previewEvent) {
		m.polls.key(ev.vk, ev.down, m.pollMute.muted(), m.stamp)
	}
	return m
}

// KeyNameToVirtualKeyCode converts a key name string to a Win32 virtual key code.
func KeyNameToVirtualKeyCode(keyName string) uint32 {
	return convertKeyNameToVirtualKeyCode(keyName)
}

func convertKeyNameToVirtualKeyCode(keyName string) uint32 {
	keyNameLower := strings.ToLower(keyName)
	virtualKeyCodeMap := map[string]uint32{
		"f1": 0x70, "f2": 0x71, "f3": 0x72, "f4": 0x73,
		"f5": 0x74, "f6": 0x75, "f7": 0x76, "f8": 0x77,
		"f9": 0x78, "f10": 0x79, "f11": 0x7A, "f12": 0x7B,
		"0": 0x30, "1": 0x31, "2": 0x32, "3": 0x33, "4": 0x34,
		"5": 0x35, "6": 0x36, "7": 0x37, "8": 0x38, "9": 0x39,
		"a": 0x41, "b": 0x42, "c": 0x43, "d": 0x44, "e": 0x45,
		"f": 0x46, "g": 0x47, "h": 0x48, "i": 0x49, "j": 0x4A,
		"k": 0x4B, "l": 0x4C, "m": 0x4D, "n": 0x4E, "o": 0x4F,
		"p": 0x50, "q": 0x51, "r": 0x52, "s": 0x53, "t": 0x54,
		"u": 0x55, "v": 0x56, "w": 0x57, "x": 0x58, "y": 0x59,
		"z":         0x5A,
		"backspace": 0x08, "delete": 0x2E, "insert": 0x2D,
		"home": 0x24, "end": 0x23, "pageup": 0x21, "pagedown": 0x22,
		"left": 0x25, "up": 0x26, "right": 0x27, "down": 0x28,
		"arrowleft": 0x25, "arrowup": 0x26, "arrowright": 0x27, "arrowdown": 0x28,
		"space": 0x20, "enter": 0x0D, "escape": 0x1B, "tab": 0x09,
		"lctrl": 0xA2, "rctrl": 0xA3,
		"lshift": 0xA0, "rshift": 0xA1,
		"lalt": 0xA4, "ralt": 0xA5,
		"lwin": 0x5B, "rwin": 0x5C,
		";": 0xBA, "=": 0xBB, ",": 0xBC, "-": 0xBD, ".": 0xBE, "/": 0xBF,
		"`": 0xC0, "[": 0xDB, `\`: 0xDC, "]": 0xDD, "'": 0xDE,
	}
	if virtualKeyCode, exists := virtualKeyCodeMap[keyNameLower]; exists {
		return virtualKeyCode
	}
	if len(keyNameLower) == 1 {
		return uint32(keyNameLower[0]) - 0x20
	}
	return 0
}

// Register sends a registration request to the listener goroutine (same OS thread as RegisterHotKey).
func (m *Manager) Register(hotkey model.Hotkey, callback HotkeyCallback) (int, error) {
	id, err := registerBounded(m.registerCh, hotkey, callback, RegisterTimeout)
	if err == nil && IsCombo(hotkey) {
		// RegisterHotKey stays registered (OS refusals, the key never reaches the foreground app, and
		// its WM_HOTKEY is the backup for a press the hook missed); the engine decides every fire.
		if err := m.combos.register(id, convertKeyNameToVirtualKeyCode(hotkey.Key), hotkey, callback); err != nil {
			_ = m.Unregister(id)
			return 0, err
		}
	}
	return id, err
}

// Unregister sends an unregistration request to the listener goroutine.
func (m *Manager) Unregister(hotkeyID int) error {
	if IsChordID(hotkeyID) {
		if !m.chords.unregister(hotkeyID) {
			return fmt.Errorf("unknown hotkey id %d", hotkeyID)
		}
		return nil
	}
	if m.combos.owns(hotkeyID) {
		m.combos.unregister(hotkeyID) // silences the event path first
	}
	return unregisterBounded(m.unregisterCh, hotkeyID, RegisterTimeout)
}

// UnregisterAll removes all registered hotkeys.
func (m *Manager) UnregisterAll() {
	m.mu.RLock()
	ids := make([]int, 0, len(m.callbacks))
	for id := range m.callbacks {
		ids = append(ids, id)
	}
	m.mu.RUnlock()
	for _, id := range ids {
		m.Unregister(id)
	}
	m.chords.unregisterAll()
	m.combos.unregisterAll()
}

// registerOnListener performs one registration. It runs only on the ListenForHotkeys thread,
// the thread that owns every RegisterHotKey/UnregisterHotKey and receives WM_HOTKEY.
func (m *Manager) registerOnListener(hk model.Hotkey, cb HotkeyCallback) regReply {
	id := m.nextID
	m.nextID++
	modFlags, err := RegisterFlags(hk)
	if err != nil {
		return regReply{0, fmt.Errorf("RegisterHotKey rejected %+v: %w", hk, err)}
	}
	vk := convertKeyNameToVirtualKeyCode(hk.Key)

	// Bare modifier keys can't use RegisterHotKey — use GetAsyncKeyState polling.
	if len(hk.Modifiers) == 0 && bareModifierVKCodes[vk] {
		m.polls.add(pollKeyEntry{id: id, vkCode: vk, callback: cb})
		m.ensurePreviewHook()
		return regReply{id, nil}
	}
	if registerThreadHook != nil {
		registerThreadHook(currentThreadID())
	}
	ret, _, callErr := procRegisterHotKey.Call(0, uintptr(id), uintptr(modFlags), uintptr(vk))
	if ret == 0 {
		return regReply{0, fmt.Errorf("RegisterHotKey failed for %+v: %v", hk, callErr)}
	}
	if IsCombo(hk) {
		m.comboIDs[id] = true
	} else {
		m.gate.add(id, vk) // MOD_NOREPEAT alone does not hold once injected input interleaves
	}
	m.mu.Lock()
	m.callbacks[id] = cb
	m.mu.Unlock()
	return regReply{id, nil}
}

// unregisterOnListener releases one registration (listener thread only): it drops the callback
// first, so a released hotkey can never fire it.
func (m *Manager) unregisterOnListener(id int) error {
	m.gate.remove(id)
	delete(m.comboIDs, id)
	if m.polls.remove(id) {
		return nil
	}
	return removeRegistration(&m.mu, m.callbacks, id, func(id int) error {
		ret, _, err := procUnregisterHotKey.Call(0, uintptr(id))
		if ret == 0 {
			return err
		}
		return nil
	})
}

// ListenForHotkeys starts the Windows message loop on a locked OS thread.
// This blocks — run in a goroutine.
func (m *Manager) ListenForHotkeys() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	m.listenerTID.Store(currentThreadID())

	type msgStruct struct {
		hwnd    uintptr
		message uint32
		wParam  uintptr
		lParam  uintptr
		time    uint32
		ptX     int32
		ptY     int32
	}

	var pollSeen uint64
	for {
		// Process pending registrations/unregistrations
		for {
			select {
			case req := <-m.registerCh:
				req.serve(m.registerOnListener, func(id int) { _ = m.unregisterOnListener(id) })

			case req := <-m.unregisterCh:
				req.reply <- m.unregisterOnListener(req.id)
			default:
				goto doneChannels
			}
		}
	doneChannels:

		// Check for WM_HOTKEY messages (non-blocking)
		at := m.combos.barrier() // read before the peek
		var msg msgStruct
		ret, _, _ := procPeekMessage.Call(
			uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmRemove,
		)
		if ret != 0 && msg.message == wmHotkey {
			pressedID := int(msg.wParam)
			m.mu.RLock()
			cb, ok := m.callbacks[pressedID]
			m.mu.RUnlock()
			if m.comboIDs[pressedID] {
				m.combos.hotkey(pressedID, at, m.stamp())
			} else if ok && m.gate.accept(pressedID, keyIsDown) {
				go m.fire(pressedID, m.stamp(), cb)
			}
		} else if ret == 0 {
			m.combos.idle(at)
		}

		m.gate.tick(keyIsDown)

		// Poll bare modifier keys via GetAsyncKeyState, fire on key-up.
		muted := m.pollMute.sample(&pollSeen)
		m.polls.tick(keyIsDown, muted, func(f pollFire) {
			epoch := m.stamp()
			go func() {
				m.fire(f.id, epoch, f.callback)
				if f.token != 0 && f.preview != nil {
					f.preview.Cancel(f.token) // the action did not end it (e.g. it started a script that was refused)
				}
			}()
		})

		time.Sleep(10 * time.Millisecond)
	}
}

func keyIsDown(vk uint32) bool {
	state, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return uint16(state)&0x8000 != 0
}

func (m *Manager) fire(id int, epoch uint64, cb HotkeyCallback) {
	latency.Mark(latency.Detect)
	log.Printf("hotkey fired: id=%d", id)
	cb(id, epoch)
}

// RegisterChord registers a modifier-only binding on the low-level hook transport; chords never
// go through RegisterHotKey. The hooks exist only while at least one chord is registered.
func (m *Manager) RegisterChord(hk model.Hotkey, cb HotkeyCallback) (int, error) {
	return m.chords.register(hk, cb)
}
