//go:build ctrldiag

package diag

import (
	"errors"
	"fmt"
	"sync/atomic"
	"time"
)

// Enabled is true only in the diagnostic build (-tags ctrldiag).
const Enabled = true

// Config is what Start needs; the diagnostic build's main fills it in.
type Config struct {
	Version  string
	Elevated bool
	Dirs     []string // the log goes into the first directory that accepts it
	Marker   uintptr  // dwExtraInfo of the events this app injects
}

var (
	cur         atomic.Pointer[Recorder]
	pendingPath atomic.Uint32
	hookView    atomic.Pointer[func() (mirror, user, logical uint32)]
	stopRaw     func()
)

const maxFileBytes = 4 << 20

func samplePlatform() Sample {
	s := platformSample()
	if v := hookView.Load(); v != nil {
		s.HookMirror, s.HookUser, s.HookLogical = (*v)()
	}
	return s
}

// Start opens the log and begins recording. It reports the file it writes.
func Start(c Config) (string, error) {
	if cur.Load() != nil {
		return "", errors.New("diag already started")
	}
	s, err := openSink(c.Dirs, maxFileBytes)
	if err != nil {
		return "", err
	}
	marker.Store(c.Marker)
	rc := newRecorder(s, 8192, samplePlatform)
	hdr := fmt.Sprintf("\n=== SESSION-START app=%s diag-build=yes windows=%s elevated=%t utc=%s ===\n",
		c.Version, platformInfo(), c.Elevated, time.Now().UTC().Format("2006-01-02T15:04:05Z"))
	s.write([]byte(hdr))
	cur.Store(rc)
	go rc.loop()
	stop, rerr := startRaw(rc)
	if rerr != nil {
		rc.put(Entry{Kind: KState, Src: SrcRaw, Aux: StRawFailed, Err: errno(rerr)})
	} else {
		stopRaw = stop
		rc.put(Entry{Kind: KState, Src: SrcRaw, Aux: StRawReady})
	}
	return s.path, nil
}

// Stop ends recording and flushes the file.
func Stop() {
	rc := cur.Swap(nil)
	if rc == nil {
		return
	}
	if stopRaw != nil {
		stopRaw()
		stopRaw = nil
	}
	rc.close()
}

// Now is a timestamp for Slow.
func Now() int64 {
	if rc := cur.Load(); rc != nil {
		return rc.now()
	}
	return 0
}

// Hook records a key event a hook saw. A key that is not a modifier is recorded without its code.
func Hook(src Src, vk, scan, flags uint32, extra uintptr, up bool) {
	if rc := cur.Load(); rc != nil {
		rc.put(Entry{Kind: KHook, Src: src, VK: uint16(vk), Scan: uint16(scan), Flags: flags, Up: up, Class: classOf(extra)})
	}
}

// Decide records what a hook did with an event: swallowed or let through.
func Decide(src Src, v Verdict, vk, scan, flags uint32, extra uintptr, up, held bool) {
	if rc := cur.Load(); rc != nil && IsModifier(uint16(vk)) { // only modifiers: no verdict is kept for an ordinary key
		rc.put(Entry{Kind: KSwallow, Src: src, Aux: uint8(v), VK: uint16(vk), Scan: uint16(scan), Flags: flags, Up: up, Held: held, Class: classOf(extra)})
	}
}

// InjectBefore records a modifier event just before it goes into SendInput.
func InjectBefore(p Path, vk, scan uint16, flags uint32, up bool, i, n int) {
	if rc := cur.Load(); rc != nil && IsModifier(vk) {
		rc.put(Entry{Kind: KInjBefore, Path: p, VK: vk, Scan: scan, Flags: flags, Up: up, N: int64(i), M: int64(n)})
	}
}

// InjectAfter records what SendInput answered.
func InjectAfter(p Path, accepted, n int, errno uint32) {
	if rc := cur.Load(); rc != nil {
		rc.put(Entry{Kind: KInjAfter, Path: p, N: int64(accepted), M: int64(n), Err: errno})
	}
}

// SetPath names the code path of the next batch the driver sends; TakePath reads and clears it.
func SetPath(p Path) { pendingPath.Store(uint32(p)) }
func TakePath() Path { return Path(pendingPath.Swap(0)) }

// Slow records a hook callback that began at t0 (from Now) if it took long.
func Slow(src Src, t0 int64) {
	if rc := cur.Load(); rc != nil {
		if d := rc.now() - t0; d >= SlowAfter {
			rc.put(Entry{Kind: KSlow, Src: src, N: d})
		}
	}
}

// State records a hook, lock, capture or foreground change.
func State(src Src, code uint8, err uint32) {
	if rc := cur.Load(); rc != nil {
		rc.put(Entry{Kind: KState, Src: src, Aux: code, Err: err})
	}
}

// Decision records a neutraliser decision (what Physical answered, and whether it knew).
func Decision(code uint8, vk uint16, held, known, wantDown bool) {
	if rc := cur.Load(); rc != nil {
		rc.put(Entry{Kind: KDecision, Aux: code, VK: vk, Held: held, Known: known, Up: !wantDown})
	}
}

// RunBegin and RunEnd bracket a script run: mode is model's run mode, mask the trigger families.
func RunBegin(mode string, mask uint8) {
	if rc := cur.Load(); rc != nil {
		m := int64(0)
		switch mode {
		case "once":
			m = ModeOnce
		case "infinite":
			m = ModeInfinite
		}
		rc.put(Entry{Kind: KRun, Aux: RunBeginCode, N: int64(mask), M: m})
	}
}

func RunEnd(reason int) {
	if rc := cur.Load(); rc != nil {
		rc.put(Entry{Kind: KRun, Aux: RunEndCode, M: int64(reason)})
	}
}

// Mem records a change of the hook's modifier memory (sided masks before and after).
func Mem(why uint8, oldP, oldL, newP, newL uint32) {
	if rc := cur.Load(); rc != nil {
		rc.put(Entry{Kind: KMem, Aux: why, N: int64(oldP&0xFF | oldL&0xFF<<8 | newP&0xFF<<16 | newL&0xFF<<24)})
	}
}

// Combo records a decision for a press of a bound hotkey key: family masks in the order of executor.ModMask.
func Combo(verdict uint8, user, logical, sampled uint8) {
	if rc := cur.Load(); rc != nil {
		rc.put(Entry{Kind: KCombo, Aux: verdict, N: int64(user) | int64(logical)<<8 | int64(sampled)<<16})
	}
}

// SetHookView registers the reader of the combo hook's memory (nil clears it).
func SetHookView(f func() (mirror, user, logical uint32)) {
	if f == nil {
		hookView.Store(nil)
		return
	}
	hookView.Store(&f)
}
