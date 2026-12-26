package diag

import (
	"fmt"
	"strings"
)

func vkName(vk uint16) string {
	switch vk {
	case 0x10:
		return "Shift?"
	case 0x11:
		return "Ctrl?"
	case 0x12:
		return "Alt?"
	case 0xA0:
		return "LShift"
	case 0xA1:
		return "RShift"
	case 0xA2:
		return "LCtrl"
	case 0xA3:
		return "RCtrl"
	case 0xA4:
		return "LAlt"
	case 0xA5:
		return "RAlt"
	case 0x5B:
		return "LWin"
	case 0x5C:
		return "RWin"
	}
	return "other-key"
}

func (s Src) String() string {
	return [...]string{"none", "combo", "lock", "capture", "preview", "chord", "diag"}[min(int(s), 6)]
}

func (p Path) String() string {
	return [...]string{"unknown", "plain", "batch", "batch-lift", "batch-input", "batch-restore", "script-key", "settle", "finish"}[min(int(p), 8)]
}

func (v Verdict) String() string {
	return [...]string{"?", "swallowed", "pass-injected", "pass-release", "pass"}[min(int(v), 4)]
}

func dir(up bool) string {
	if up {
		return "up"
	}
	return "down"
}

func classText(c uint8) string {
	return [...]string{"none", "ours", "other"}[min(int(c), 2)]
}

// llFlags names the KBDLLHOOKSTRUCT flags (LLKHF_*).
func llFlags(f uint32) string {
	var p []string
	for _, b := range []struct {
		bit  uint32
		name string
	}{{0x01, "ext"}, {0x02, "lower-il-injected"}, {0x10, "injected"}, {0x20, "altdown"}, {0x80, "up"}} {
		if f&b.bit != 0 {
			p = append(p, b.name)
		}
	}
	if len(p) == 0 {
		return "-"
	}
	return strings.Join(p, ",")
}

// State codes of a KState entry.
const (
	StHookInstalled uint8 = iota + 1
	StHookFailed
	StHookReplaced
	StHookRemoved
	StHookLost
	StLockOn
	StLockOff
	StCaptureOn
	StCaptureOff
	StFgElevated
	StFgNormal
	StFgUnknown
	StRecover
)

var stateText = [...]string{"?", "hook-installed", "hook-install-failed", "hook-replaced", "hook-removed", "hook-lost",
	"lock-on", "lock-off", "capture-on", "capture-off", "foreground-elevated", "foreground-normal",
	"foreground-unknown", "supervisor-recover"}

// Decision codes of a KDecision entry.
const (
	DecSettle     uint8 = iota + 1 // settle compared Physical with the injected state
	DecFinishSkip                  // finish left a script modifier alone: the user holds it
	DecFinishLift                  // finish releases a script modifier
	DecKeyUpSkip                   // the script's release was not sent: the user holds the key
)

var decText = [...]string{"?", "settle", "finish-skip", "finish-release", "script-keyup-skipped"}

// Run codes of a KRun entry (Aux). N is the trigger modifier mask, M the end reason.
const (
	RunBeginCode uint8 = iota + 1
	RunEndCode
)

// Family bits, in the order of executor.ModMask so a mask passes straight through.
const (
	FamCtrl = 1 << iota
	FamAlt
	FamShift
	FamWin
)

// RunModeCode and the end reasons keep names out of the ring.
const (
	ModeOnce = iota + 1
	ModeInfinite
)

const (
	EndDone = iota + 1
	EndStopped
	EndError
)

func modsText(m int64) string {
	var p []string
	for _, b := range []struct {
		bit  int64
		name string
	}{{FamCtrl, "ctrl"}, {FamShift, "shift"}, {FamAlt, "alt"}, {FamWin, "win"}} {
		if m&b.bit != 0 {
			p = append(p, b.name)
		}
	}
	if len(p) == 0 {
		return "none"
	}
	return strings.Join(p, "+")
}

// Line formats e without a newline.
func (e Entry) Line() string {
	head := fmt.Sprintf("seq=%d t=%dus ", e.Seq, e.T)
	switch e.Kind {
	case KHook:
		return head + fmt.Sprintf("HOOK src=%s key=%s %s scan=%02X flags=%s marker=%s", e.Src, vkName(e.VK), dir(e.Up), e.Scan, llFlags(e.Flags), classText(e.Class))
	case KKeyOther:
		return head + fmt.Sprintf("KEY src=%s other-key %s marker=%s", e.Src, dir(e.Up), classText(e.Class))
	case KInjBefore:
		return head + fmt.Sprintf("INJECT-BEFORE path=%s key=%s %s scan=%02X sendflags=%#x idx=%d of=%d", e.Path, vkName(e.VK), dir(e.Up), e.Scan, e.Flags, e.N, e.M)
	case KInjAfter:
		return head + fmt.Sprintf("INJECT-AFTER path=%s accepted=%d of=%d err=%d", e.Path, e.N, e.M, e.Err)
	case KSwallow:
		return head + fmt.Sprintf("DECIDE src=%s %s key=%s %s scan=%02X flags=%s marker=%s user-holds=%t", e.Src, Verdict(e.Aux), vkName(e.VK), dir(e.Up), e.Scan, llFlags(e.Flags), classText(e.Class), e.Held)
	case KRun:
		if e.Aux == RunBeginCode {
			mode := [...]string{"?", "once", "infinite"}[min(int(e.M), 2)]
			return head + fmt.Sprintf("RUN-START mode=%s trigger-mods=%s", mode, modsText(e.N))
		}
		why := [...]string{"?", "done", "stopped", "error"}[min(int(e.M), 3)]
		return head + fmt.Sprintf("RUN-END reason=%s", why)
	case KState:
		extra := ""
		if e.Src != SrcNone {
			extra = " src=" + e.Src.String()
		}
		if e.Err != 0 {
			extra += fmt.Sprintf(" err=%d", e.Err)
		}
		return head + "STATE " + stateText[min(int(e.Aux), len(stateText)-1)] + extra
	case KSlow:
		return head + fmt.Sprintf("SLOW-HOOK src=%s callback=%dus", e.Src, e.N)
	case KDecision:
		return head + fmt.Sprintf("DECISION %s key=%s physical-held=%t known=%t want=%s", decText[min(int(e.Aux), len(decText)-1)], vkName(e.VK), e.Held, e.Known, dir(e.Up))
	case KMem:
		o, n := e.N&0xFFFF, e.N>>16&0xFFFF
		return head + fmt.Sprintf("MEM reason=%s user-held=%s->%s logical=%s->%s", memText[min(int(e.Aux), len(memText)-1)], sidedText(o&0xFF), sidedText(n&0xFF), sidedText(o>>8), sidedText(n>>8))
	case KLive:
		if e.M < e.N {
			return head + fmt.Sprintf("LIVENESS hook=BLIND reported=%d of=%d memory-forgotten", e.M, e.N)
		}
		return head + fmt.Sprintf("LIVENESS hook=alive reported=%d of=%d", e.M, e.N)
	case KCombo:
		return head + fmt.Sprintf("COMBO bound-hotkey-key %s user-held=%s logical=%s windows-sampled=%s", comboText[min(int(e.Aux), len(comboText)-1)], modsText(e.N&0xFF), modsText(e.N>>8&0xFF), modsText(e.N>>16&0xFF))
	}
	return head + "?"
}

// Reasons of a KMem entry: why the hook's modifier memory changed.
const (
	MemHookUser  uint8 = iota + 1 // a user event the hook saw
	MemHookOurs                   // an event of ours the hook saw
	MemSwallowed                  // a physical event a lock or capture swallowed
	MemSampleFix                  // a correction from the key state sampled at a main key
	MemLearn                      // learn: modifiers Windows reads down that no event explains
	MemReset                      // reset from a snapshot of the key state
	MemForget                     // the hook did not report our batch: everything forgotten
)

var memText = [...]string{"?", "hook-user-event", "hook-our-event", "swallowed-event", "correction-from-sample", "learn", "reset-from-snapshot", "forget-blind-hook"}

// Verdicts of a KCombo entry: what was decided for a press of a bound hotkey key.
const (
	CmbFiredHook      uint8 = iota + 1 // the hook decided: fire
	CmbUndecided                       // the hook left it to WM_HOTKEY
	CmbNotFiredHook                    // the hook decided: no fire
	CmbFiredUndecided                  // WM_HOTKEY of an undecided press: fired
	CmbFiredUnseen                     // WM_HOTKEY of a press the hook missed: fired
	CmbSeenNoFire                      // WM_HOTKEY of a press already decided: nothing
	CmbSuppressed                      // unseen press not fired (muted, blocked, a script holds a modifier)
	CmbRepeat                          // unseen repeat of a held key: not fired
)

var comboText = [...]string{"?", "fired-by-hook", "left-undecided-by-hook", "not-fired-by-hook", "fired-by-undecided-path",
	"fired-by-WM_HOTKEY-unseen", "WM_HOTKEY-already-decided-not-fired", "unseen-press-suppressed-not-fired", "unseen-repeat-not-fired"}

func sidedText(m int64) string {
	var p []string
	for i, vk := range modifierVK {
		if m&(1<<i) != 0 {
			p = append(p, vkName(vk))
		}
	}
	if len(p) == 0 {
		return "[]"
	}
	return "[" + strings.Join(p, ",") + "]"
}
