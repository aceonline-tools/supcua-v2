//go:build windows

package ui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"syscall"
	"time"

	"github.com/lxn/win"

	"github.com/yanmad27/supcua-v2/model"
)

const (
	statesX, statesY = 260, 180
	whiteBackdrop    = 0x00FFFFFF
)

type statesTest struct {
	s    *SelfTest
	h    ProductionHooks
	step func(string, bool, string) bool
	dir  string
}

func (t *statesTest) check(name string, ok bool, detail string) bool {
	return t.step("overlay states: "+name, ok, detail)
}

func delayScript(id, name string, n, delayMs int, extra ...model.Action) model.Script {
	var acts []model.Action
	for i := 0; i < n; i++ {
		acts = append(acts, extra...)
		acts = append(acts, model.Action{Type: model.ActionDelay, DelayMs: delayMs})
	}
	return model.Script{ID: id, Name: name, Enabled: true, RunMode: model.RunModeOnce, Actions: acts}
}

func (t *statesTest) apply(st model.OverlayStyle) {
	t.s.onUI(func() { t.s.Overlay.ApplyStyle(st, statesX, statesY) })
}

func (t *statesTest) paints() (n int64) {
	t.s.onUI(func() {
		if w := t.s.Overlay.Window(); w != nil {
			n = w.Paints()
		}
	})
	return n
}

func (t *statesTest) frame() (ind Indicator, pix []byte, w, h int) {
	t.s.onUI(func() {
		if ow := t.s.Overlay.Window(); ow != nil {
			ind = ow.lastInd
			pix, w, h = ow.Snapshot()
		}
	})
	return ind, pix, w, h
}

func (t *statesTest) start(sc model.Script) bool {
	t.s.Overlay.Controller.StartScript(sc)
	return waitFor(4*time.Second, func() bool { return t.h.RunningScriptID() == sc.ID })
}

func (t *statesTest) stopAndWait() {
	t.s.Overlay.Controller.StopRunningScript()
	waitFor(4*time.Second, func() bool { return t.h.RunningScriptID() == "" })
	time.Sleep(150 * time.Millisecond)
}

func pixAt(pix []byte, w, x, y int) (r, g, b, a byte) {
	i := (y*w + x) * 4
	return pix[i+2], pix[i+1], pix[i], pix[i+3]
}

// overWhite is the colour a premultiplied overlay pixel shows over a white backdrop at the window opacity.
func overWhite(c [3]uint8, opacity float64) [3]float64 {
	var out [3]float64
	for i := range c {
		out[i] = opacity*float64(c[i]) + (1-opacity)*255
	}
	return out
}

func near(got [3]byte, want [3]float64, tol float64) bool {
	for i := range got {
		if math.Abs(float64(got[i])-want[i]) > tol {
			return false
		}
	}
	return true
}

// shotOverWhite captures the overlay's screen rectangle with a white window behind it.
func (t *statesTest) shotOverWhite(w, h int) []byte {
	var white win.HWND
	t.s.onUI(func() {
		ow := t.s.Overlay.Window()
		hwndU, _ := ow.Handle()
		white = newBackdrop("supcua_selftest_white", whiteBackdrop, statesX-overlayShotPad, statesY-overlayShotPad, w+2*overlayShotPad, h+2*overlayShotPad)
		win.SetWindowPos(win.HWND(hwndU), win.HWND_TOPMOST, 0, 0, 0, 0, win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOACTIVATE)
	})
	defer t.s.onUI(func() { win.DestroyWindow(white) })
	for try := 0; try < overlayShotTries; try++ {
		time.Sleep(250 * time.Millisecond)
		if sh, err := captureScreen(statesX, statesY, w, h); err == nil && len(sh) >= 4 {
			return sh
		}
	}
	return nil
}

// look asserts the buffer and on-screen pixels of the current state: the background and a glyph pixel
// carry exactly the configured colours (buffer) and the expected blend over a white backdrop (screen).
func (t *statesTest) look(label, wantText string, wantFG, wantBG [3]uint8, opacity float64) (pix []byte, w, h int) {
	o := t.s.waitOverlay(func(o overlayObs) bool { return len(o.text) >= len(wantText) && o.text[:len(wantText)] == wantText })
	pix, w, h = o.pix, o.w, o.h
	t.check(label+": text and colour reach the layered window", len(o.text) >= len(wantText) && o.text[:len(wantText)] == wantText && o.rgb == wantFG,
		fmt.Sprintf("text=%q rgb=%v want=%q/%v", o.text, o.rgb, wantText, wantFG))
	if len(pix) == 0 {
		return pix, w, h
	}
	br, bg, bb, ba := pixAt(pix, w, 6, h/2)
	t.check(label+": background pixel is the configured colour", [3]uint8{br, bg, bb} == wantBG && ba == 255, fmt.Sprintf("buffer=(%d,%d,%d,a%d) want=%v", br, bg, bb, ba, wantBG))
	gx, gy, n := -1, -1, solidGlyphPixels(o, wantFG)
	for y := 0; y < h && gx < 0; y++ {
		for x := 0; x < w && gx < 0; x++ {
			if r, g, b, a := pixAt(pix, w, x, y); a == 255 && [3]uint8{r, g, b} == wantFG {
				gx, gy = x, y
			}
		}
	}
	t.check(label+": glyph pixels in the configured colour", n >= 10 && gx >= 0, fmt.Sprintf("solid glyph pixels=%d", n))
	shot := t.shotOverWhite(w, h)
	if len(shot) == 0 || gx < 0 {
		t.check(label+": on-screen pixels", false, "no screen capture or glyph pixel")
		return pix, w, h
	}
	scr := func(x, y int) [3]byte { i := (y*w + x) * 4; return [3]byte{shot[i+2], shot[i+1], shot[i]} }
	t.check(label+": on-screen background = colour at overlay opacity over white", near(scr(6, h/2), overWhite(wantBG, opacity), 14), fmt.Sprintf("screen=%v want=%.0f", scr(6, h/2), overWhite(wantBG, opacity)))
	t.check(label+": on-screen glyph = text colour at overlay opacity over white", near(scr(gx, gy), overWhite(wantFG, opacity), 14), fmt.Sprintf("screen=%v want=%.0f at (%d,%d)", scr(gx, gy), overWhite(wantFG, opacity), gx, gy))
	if t.dir != "" {
		savePNG(filepath.Join(t.dir, "states-"+label+".png"), shot, w, h, 4)
	}
	return pix, w, h
}

// glyphExtent is the rightmost x (>= minX) of a solid pixel in colour c, or -1.
func glyphExtent(pix []byte, w, h, minX int, c [3]uint8) int {
	best := -1
	for y := 0; y < h; y++ {
		for x := minX; x < w; x++ {
			if r, g, b, a := pixAt(pix, w, x, y); a == 255 && [3]uint8{r, g, b} == c {
				best = max(best, x)
			}
		}
	}
	return best
}

func countSolid(pix []byte, w, h, x0, x1 int, c [3]uint8) (n int) {
	for y := 0; y < h; y++ {
		for x := x0; x < min(x1, w); x++ {
			if r, g, b, a := pixAt(pix, w, x, y); a == 255 && [3]uint8{r, g, b} == c {
				n++
			}
		}
	}
	return n
}

func median(v []float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if len(s) == 0 {
		return 0
	}
	return s[len(s)/2]
}

func p95(v []float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if len(s) == 0 {
		return 0
	}
	return s[min(len(s)-1, int(float64(len(s))*0.95))]
}

func cpuMs() float64 {
	var c, e, k, u syscall.Filetime
	h, _ := syscall.GetCurrentProcess()
	if syscall.GetProcessTimes(h, &c, &e, &k, &u) != nil {
		return -1
	}
	return float64(uint64(k.HighDateTime)<<32|uint64(k.LowDateTime)+uint64(u.HighDateTime)<<32|uint64(u.LowDateTime)) / 1e4
}

// overlayStates exercises the per-state look, the script-name toggle, the progress indicator, and
// measures what the animation costs: repaint counts, script timing, UI-thread latency and CPU.
func (s *SelfTest) overlayStates(h ProductionHooks, step func(string, bool, string) bool) {
	if s.Overlay == nil || s.Overlay.Controller == nil || s.Overlay.Window() == nil {
		step("overlay states: overlay available", false, "no overlay window")
		return
	}
	t := &statesTest{s: s, h: h, step: step, dir: os.Getenv(overlayShotsEnv)}
	if t.dir != "" {
		_ = os.MkdirAll(t.dir, 0o755)
	}
	opacity := model.OverlayDefaultOpacity
	idleStyle := model.OverlayStyle{IdleText: "WAIT", IdleTextColor: "#FFCC00", IdleBackground: "#003366"}
	runStyle := model.OverlayStyle{RunText: "GO", RunTextColor: "#00FFFF", RunBackground: "#660033"}

	t.apply(idleStyle)
	t.look("idle custom", "WAIT", [3]uint8{0xFF, 0xCC, 0}, [3]uint8{0, 0x33, 0x66}, opacity)

	t.apply(runStyle)
	if !t.start(delayScript("fx-states-1", "Fixture Progress", 40, 300)) {
		t.check("running script started", false, "script did not start")
		return
	}
	pixOn, w, hh := t.look("running custom", "GO: fixture_progress", [3]uint8{0, 0xFF, 0xFF}, [3]uint8{0x66, 0, 0x33}, opacity)
	extOn := glyphExtent(pixOn, w, hh, 0, [3]uint8{0, 0xFF, 0xFF})

	hide := runStyle
	hide.RunHideName = true
	t.apply(hide)
	o := t.s.waitOverlay(func(o overlayObs) bool { return o.text == "GO" })
	extOff := glyphExtent(o.pix, o.w, o.h, 0, [3]uint8{0, 0xFF, 0xFF})
	t.check("name toggle off hides the script name", o.text == "GO" && extOff > 0 && extOn-extOff >= 20, fmt.Sprintf("text=%q glyph right edge on=%d off=%d", o.text, extOn, extOff))
	t.apply(runStyle)
	o = t.s.waitOverlay(func(o overlayObs) bool { return o.text == "GO: fixture_progress" })
	t.check("name toggle on shows the script name again", o.text == "GO: fixture_progress", fmt.Sprintf("text=%q", o.text))

	narrow := runStyle
	narrow.Width, narrow.Height = 90, 28
	t.apply(narrow)
	o = t.s.waitOverlay(func(o overlayObs) bool { return o.w == 90 && len(o.pix) > 0 })
	var rect win.RECT
	t.s.onUI(func() { hw, _ := t.s.Overlay.Window().Handle(); win.GetWindowRect(win.HWND(hw), &rect) })
	extNarrow := glyphExtent(o.pix, o.w, o.h, 0, [3]uint8{0, 0xFF, 0xFF})
	t.check("long name is truncated to fit and never resizes the overlay", rect.Right-rect.Left == 90 && rect.Bottom-rect.Top == 28 && extNarrow >= 90-16 && extNarrow < 90,
		fmt.Sprintf("window=%dx%d text=%q glyph right edge=%d of 90", rect.Right-rect.Left, rect.Bottom-rect.Top, o.text, extNarrow))
	t.stopAndWait()

	t.progressRing(runStyle)
	t.percentMode(runStyle)
	t.repaintBounds(runStyle)
	t.timingImpact(runStyle)
	t.apply(model.OverlayStyle{})
}

func (t *statesTest) progressRing(base model.OverlayStyle) {
	ring := base
	ring.RunProgress = model.OverlayProgressRing
	t.apply(ring)
	fg := [3]uint8{0, 0xFF, 0xFF}
	if !t.start(delayScript("fx-states-2", "Fixture Progress", 10, 300)) {
		t.check("progress script started", false, "script did not start")
		return
	}
	type sample struct {
		f   float64
		arc int
	}
	var samples []sample
	var shotSaved bool
	deadline := time.Now().Add(6 * time.Second)
	for t.h.RunningScriptID() != "" && time.Now().Before(deadline) {
		ind, pix, w, h := t.frame()
		if len(pix) > 0 && ind.Mode == model.OverlayProgressRing {
			samples = append(samples, sample{ind.Fraction, countSolid(pix, w, h, 0, 34, fg)})
			if !shotSaved && ind.Fraction > 0.5 && t.dir != "" {
				savePNG(filepath.Join(t.dir, "states-progress-ring.png"), pix, w, h, 4)
				shotSaved = true
			}
		}
		time.Sleep(60 * time.Millisecond)
	}
	if len(samples) < 8 {
		t.check("progress ring sampled", false, fmt.Sprintf("only %d samples", len(samples)))
		return
	}
	first, last, maxF, mono := samples[0], samples[len(samples)-1], 0.0, true
	for i, sm := range samples {
		maxF = math.Max(maxF, sm.f)
		if i > 0 && sm.f+1e-9 < samples[i-1].f {
			mono = false
		}
	}
	t.check("progress goes 0 -> 100 on the fixture script", first.f <= 0.2 && maxF >= 0.9 && mono,
		fmt.Sprintf("samples=%d first=%.2f last=%.2f max=%.2f monotonic=%v", len(samples), first.f, last.f, maxF, mono))
	lo, hi := samples[0], samples[0]
	for _, sm := range samples {
		if sm.f < lo.f {
			lo = sm
		}
		if sm.f > hi.f {
			hi = sm
		}
	}
	t.check("ring pixels fill with progress (pixel count grows)", hi.arc >= lo.arc*3/2+4, fmt.Sprintf("solid ring pixels at %.2f=%d, at %.2f=%d", lo.f, lo.arc, hi.f, hi.arc))
	t.stopAndWait()
}

func (t *statesTest) percentMode(base model.OverlayStyle) {
	pct := base
	pct.RunProgress = model.OverlayProgressPercent
	t.apply(pct)
	fg := [3]uint8{0, 0xFF, 0xFF}
	if !t.start(delayScript("fx-states-3", "Fixture Progress", 20, 300)) {
		t.check("percent script started", false, "script did not start")
		return
	}
	time.Sleep(1500 * time.Millisecond)
	_, pix, w, h := t.frame()
	right := countSolid(pix, w, h, 92, w, fg)
	if t.dir != "" && len(pix) > 0 {
		savePNG(filepath.Join(t.dir, "states-progress-percent.png"), pix, w, h, 4)
	}
	t.check("percent mode draws the percentage in the right zone", right >= 10, fmt.Sprintf("solid glyph pixels right of x=92: %d", right))
	t.stopAndWait()
}

func (t *statesTest) repaintBounds(base model.OverlayStyle) {
	ring := base
	ring.RunProgress = model.OverlayProgressRing
	t.apply(ring)
	time.Sleep(300 * time.Millisecond)
	p0 := t.paints()
	time.Sleep(1500 * time.Millisecond)
	idle := t.paints() - p0
	t.check("zero repaints while idle (progress on)", idle == 0, fmt.Sprintf("%d paints in 1.5 s", idle))

	t.s.Overlay.Controller.ToggleGlobalStatus()
	waitFor(4*time.Second, func() bool { return !t.h.GlobalActive() })
	time.Sleep(300 * time.Millisecond)
	p0 = t.paints()
	time.Sleep(1500 * time.Millisecond)
	off := t.paints() - p0
	t.check("zero repaints while disabled", off == 0, fmt.Sprintf("%d paints in 1.5 s", off))
	t.s.Overlay.Controller.ToggleGlobalStatus()
	waitFor(4*time.Second, t.h.GlobalActive)

	t.start(delayScript("fx-states-4", "Fixture Progress", 20, 300))
	time.Sleep(500 * time.Millisecond)
	p0, t0 := t.paints(), time.Now()
	time.Sleep(3 * time.Second)
	n, secs := t.paints()-p0, time.Since(t0).Seconds()
	fps := float64(n) / secs
	t.check(fmt.Sprintf("repaint rate while running is bounded (<= %d fps)", IndicatorFPS+3), fps >= 6 && fps <= IndicatorFPS+3, fmt.Sprintf("%d paints in %.2f s = %.1f fps", n, secs, fps))
	t.stopAndWait()

	t.apply(base)
	t.start(delayScript("fx-states-5", "Fixture Progress", 20, 300))
	time.Sleep(500 * time.Millisecond)
	p0 = t.paints()
	time.Sleep(2 * time.Second)
	flat := t.paints() - p0
	t.check("progress off: no animation repaints while running", flat <= 1, fmt.Sprintf("%d paints in 2 s", flat))
	t.stopAndWait()
}

func (t *statesTest) timingImpact(base model.OverlayStyle) {
	off, on := base, base
	on.RunProgress = model.OverlayProgressRing
	const runs = 5
	run := func(st model.OverlayStyle, id string) float64 {
		t.apply(st)
		time.Sleep(100 * time.Millisecond)
		start := time.Now()
		if !t.start(delayScript(id, "Fixture Timing", 40, 20, model.Action{Type: model.ActionMouseStorePos})) {
			return -1
		}
		for t.h.RunningScriptID() == id && time.Since(start) < 10*time.Second {
			time.Sleep(time.Millisecond)
		}
		return float64(time.Since(start).Milliseconds())
	}
	var tOff, tOn []float64
	for i := 0; i < runs; i++ {
		tOff = append(tOff, run(off, fmt.Sprintf("fx-time-off-%d", i)))
		tOn = append(tOn, run(on, fmt.Sprintf("fx-time-on-%d", i)))
	}
	mOff, mOn := median(tOff), median(tOn)
	t.check("script timing unchanged with the overlay animating", mOff > 0 && mOn <= mOff*1.10+40,
		fmt.Sprintf("median wall time per pass: animation off %.0f ms, on %.0f ms (delta %+.0f ms, %+.1f%%); off=%v on=%v", mOff, mOn, mOn-mOff, (mOn-mOff)/mOff*100, tOff, tOn))

	latency := func(running bool) []float64 {
		t.apply(map[bool]model.OverlayStyle{true: on, false: off}[running])
		if running {
			t.start(delayScript("fx-lat", "Fixture Latency", 60, 300))
			time.Sleep(400 * time.Millisecond)
		}
		var out []float64
		for i := 0; i < 120; i++ {
			posted := time.Now()
			done := make(chan time.Time, 1)
			t.s.UI.Post(func() { done <- time.Now() })
			select {
			case at := <-done:
				out = append(out, float64(at.Sub(posted).Microseconds())/1000)
			case <-time.After(2 * time.Second):
				out = append(out, 2000)
			}
			time.Sleep(11 * time.Millisecond)
		}
		if running {
			t.stopAndWait()
		}
		return out
	}
	lOff, lOn := latency(false), latency(true)
	t.check("UI-thread dispatch latency (hotkey/RCtrl preview path) unchanged while animating", median(lOn) <= median(lOff)+3 && p95(lOn) <= p95(lOff)+15,
		fmt.Sprintf("post-to-run ms: idle median %.2f p95 %.2f max %.2f; animating median %.2f p95 %.2f max %.2f", median(lOff), p95(lOff), maxF(lOff), median(lOn), p95(lOn), maxF(lOn)))

	cpu := func(running bool) float64 {
		t.apply(map[bool]model.OverlayStyle{true: on, false: off}[running])
		if running {
			t.start(delayScript("fx-cpu", "Fixture CPU", 60, 300))
			time.Sleep(400 * time.Millisecond)
		}
		c0, t0 := cpuMs(), time.Now()
		time.Sleep(4 * time.Second)
		used := cpuMs() - c0
		if running {
			t.stopAndWait()
		}
		return used / time.Since(t0).Seconds() / 10 // percent of one core
	}
	cOff, cOn := cpu(false), cpu(true)
	t.check("overlay animation CPU cost is small", cOn >= 0 && cOn-cOff <= 15, fmt.Sprintf("process CPU (%% of one core): idle %.2f%%, running+animating %.2f%% (delta %+.2f pp)", cOff, cOn, cOn-cOff))
}

func maxF(v []float64) (m float64) {
	for _, x := range v {
		m = math.Max(m, x)
	}
	return m
}
