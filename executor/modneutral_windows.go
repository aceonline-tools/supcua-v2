//go:build windows

package executor

import (
	"errors"
	"log"
	"syscall"
	"unsafe"

	"github.com/yanmad27/supcua-v2/diag"
)

func platformModifierDriver() ModifierDriver { return winModifierDriver{} }

// lockPass is read by the keyboard-lock hook (see keyboardHookProc).
var lockPass releasePass

func keyIsDown(vk uint16) bool {
	r, _, _ := procGetAsyncKeyStateGuard.Call(uintptr(vk))
	return int16(r) < 0
}

type winModifierDriver struct{}

func (winModifierDriver) Held(mask ModMask) []uint16 {
	var down []uint16
	for _, m := range sidedModifiers {
		if m.mask&mask != 0 && keyIsDown(m.vk) {
			down = append(down, m.vk)
		}
	}
	return down
}

// Physical answers "not held" when the hook is missing or blind (see Send): the modifier is then released.
func (winModifierDriver) Physical(vk uint16) (held, known bool) {
	held, known = modifierHeldByUser(vk)
	return held && known, true
}

// userModifiersDown lists the modifiers down now that a script is not known to have pressed: a keyboard
// lock must let their release through.
func userModifiersDown() []uint16 {
	var down []uint16
	for _, m := range sidedModifiers {
		if held, known := modifierHeldByUser(m.vk); keyIsDown(m.vk) && (held || !known) {
			down = append(down, m.vk)
		}
	}
	return down
}

func (winModifierDriver) DownKeys() []uint16 {
	var down []uint16
	for vk := uint16(0x08); vk < 0xFF; vk++ {
		if vk >= 0x10 && vk <= 0x12 {
			continue
		}
		if keyIsDown(vk) {
			down = append(down, vk)
		}
	}
	return down
}

func (winModifierDriver) ArmRelease(vks []uint16) { lockPass.Arm(vks) }
func (winModifierDriver) ClearRelease()           { lockPass.Clear() }

// batchFlags is extendedFlags except for the left Ctrl and Alt keys: the extended bit with scan
// code 0x1D / 0x38 names the RIGHT key, so a batch event for 0xA2/0xA4 must go out without it to
// act on the left key. Right keys, Win and the rest keep their flags.
func batchFlags(vk uint16, base uint32) uint32 {
	if vk == 0xA2 || vk == 0xA4 {
		return base
	}
	return extendedFlags(vk, base)
}

func (winModifierDriver) Send(events []RawEvent) error {
	keys := 0
	buf := make([]uint64, 5*len(events)) // INPUT is 40 bytes, 8-aligned
	for i, e := range events {
		p := unsafe.Pointer(&buf[5*i])
		if e.Mouse != 0 {
			down, up := mouseEventFlagLeftDown, mouseEventFlagLeftUp
			if e.Mouse == MouseRight {
				down, up = mouseEventFlagRightDown, mouseEventFlagRightUp
			}
			f := down
			if e.Up {
				f = up
			}
			*(*mouseINPUT)(p) = mouseINPUT{typ: inputTypeMouse, dwFlags: f, extraInfo: uint64(InjectMarker)}
			continue
		}
		keys++
		vk := e.VK
		if e.Key != "" {
			var err error
			if vk, err = resolveVirtualKeyCode(e.Key); err != nil {
				return err
			}
		}
		base := uint32(0)
		if e.Up {
			base = keyEventFlagKeyUp
		}
		*(*keyboardINPUT)(p) = keyboardINPUT{typ: inputTypeKeyboard, wVk: vk, wScan: mapVirtualKeyToScanCode(vk), dwFlags: batchFlags(vk, base), extraInfo: uint64(InjectMarker)}
	}
	injectMu.Lock()
	defer injectMu.Unlock()
	w := injectionWitness.Load()
	var before uint64
	if w != nil {
		before = (*w).InjectedSeen()
	}
	path := diag.TakePath()
	logged := diagBefore(path, buf, events)
	ret, _, err := procSendInput.Call(uintptr(len(events)), uintptr(unsafe.Pointer(&buf[0])), 40)
	if logged {
		diag.InjectAfter(path, int(ret), len(events), sysErrno(err))
	}
	if int(ret) != len(events) {
		log.Printf("SendInput batch inserted %d of %d events: %v", ret, len(events), err)
	}
	if w != nil {
		(*w).ConfirmInjected(before, keys)
	}
	return nil
}

func sysErrno(err error) uint32 {
	var e syscall.Errno
	if errors.As(err, &e) {
		return uint32(e)
	}
	return 0
}

// diagBefore records the modifier events of a batch before SendInput sees them, labelled by the code
// path that built them, and reports whether there was any. Diagnostic build only.
func diagBefore(path diag.Path, buf []uint64, events []RawEvent) bool {
	if !diag.Enabled {
		return false
	}
	any := false
	for i, e := range events {
		k := (*keyboardINPUT)(unsafe.Pointer(&buf[5*i]))
		if e.Mouse != 0 || !diag.IsModifier(k.wVk) {
			continue
		}
		p := path
		if path == diag.PathBatch {
			switch {
			case e.Key != "":
				p = diag.PathBatchInput
			case e.Up:
				p = diag.PathBatchLift
			default:
				p = diag.PathBatchRestore
			}
		}
		diag.InjectBefore(p, k.wVk, k.wScan, k.dwFlags, e.Up, i, len(events))
		any = true
	}
	return any
}
