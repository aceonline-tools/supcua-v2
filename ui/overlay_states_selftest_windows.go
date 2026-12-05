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
	bgX, bgY         = 3, 2 // above the text line, clear of glyphs and the indicator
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
	br, bg, bb, ba := pixAt(pix, w, bgX, bgY)
	t.check(label+": background pixel is the configured colour", [3]uint8{br, bg, bb} == wantBG && ba == 255, fmt.Sprintf("buffer=(%d,%d,%d,a%d) at (%d,%d) want=%v", br, bg, bb, ba, bgX, bgY, wantBG))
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
	t.check(label+": on-screen background = colour at overlay opacity over white", near(scr(bgX, bgY), overWhite(wantBG, opacity), 14), fmt.Sprintf("screen=%v want=%.0f", scr(bgX, bgY), overWhite(wantBG, opacity)))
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

func ft64(f syscall.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }

// cpuMs is the process's kernel+user CPU time in ms, or -1 on error.
func cpuMs() float64 {
	var c, e, k, u syscall.Filetime
	h, err := syscall.GetCurrentProcess()
	if err != nil || syscall.GetProcessTimes(h, &c, &e, &k, &u) != nil {
		return -1
	}
	return float64(ft64(k)+ft64(u)) / 1e4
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
	idleStyle := model.OverlayStyle{IdleText: model.StrPtr("WAIT"), IdleTextColor: "#FFCC00", IdleBackground: "#003366"}
	runStyle := model.OverlayStyle{RunText: model.StrPtr("GO"), RunTextColor: "#00FFFF", RunBackground: "#660033"}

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

	t.ampersandText()
	t.emptyText()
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
	t.s.onUI(func() { t.s.Overlay.Window().ResetPeak() })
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
	var sawIdle bool
	var peakAt, idleAt time.Time
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		ind, pix, w, h := t.frame()
		if t.h.RunningScriptID() == "" && (ind.Mode == "" || ind.Mode == IndicatorIdle) {
			sawIdle, idleAt = true, time.Now()
			break // the run ended and the ring finished its sweep and hold
		}
		if len(pix) > 0 && ind.Mode == model.OverlayProgressRing {
			if peakAt.IsZero() && ind.Fraction >= 0.999 {
				peakAt = time.Now()
			}
			samples = append(samples, sample{ind.Fraction, countSolid(pix, w, h, 0, 34, fg)})
			if !shotSaved && ind.Fraction > 0.5 && t.dir != "" {
				savePNG(filepath.Join(t.dir, "states-progress-ring.png"), pix, w, h, 4)
				shotSaved = true
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	var peak float64
	t.s.onUI(func() { _, peak = t.s.Overlay.Window().RenderedProgress() })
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
	t.check("progress goes 0 -> 100 on the fixture script", first.f <= 0.06 && peak >= 0.999 && mono,
		fmt.Sprintf("samples=%d first=%.3f last sampled=%.3f max sampled=%.3f peak rendered=%.3f monotonic=%v (displayed value is eased: 100%% only after the pass completes and the sweep finishes)", len(samples), first.f, last.f, maxF, peak, mono))
	lo, hi := samples[0], samples[0]
	for _, sm := range samples {
		if sm.f < lo.f {
			lo = sm
		}
		if sm.f > hi.f {
			hi = sm
		}
	}
	// The fixture's real progress is smooth (10 delays of 300 ms, no jump), so the sweep must show several
	// distinct values strictly between the start and 100%.
	mids := map[int]bool{}
	for _, sm := range samples {
		if sm.f > first.f+0.02 && sm.f < 0.98 {
			mids[int(sm.f*100)] = true
		}
	}
	t.check("ring shows intermediate values", len(mids) >= 2, fmt.Sprintf("%d distinct intermediate percentages between %.2f and 1.0", len(mids), first.f))
	// Generous margin: the sweep and hold are 0.7 s at most after the run ends; CI runners can stall.
	holdOK := sawIdle && !peakAt.IsZero() && idleAt.Sub(peakAt) <= progressSweep+progressHold+2*time.Second
	t.check("ring holds at 100% then the overlay goes idle", holdOK, fmt.Sprintf("idle observed=%v peak->idle=%v", sawIdle, idleAt.Sub(peakAt)))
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
	type pframe struct {
		f    float64
		text string
		pix  []byte
		w, h int
	}
	grab := func() (pf pframe) {
		t.s.onUI(func() {
			ow := t.s.Overlay.Window()
			ind := ow.lastInd
			pf.f, pf.text = ind.Fraction, ow.lastPct
			pf.pix, pf.w, pf.h = ow.Snapshot()
		})
		return pf
	}
	time.Sleep(900 * time.Millisecond)
	a := grab()
	time.Sleep(2000 * time.Millisecond)
	b := grab()
	zone := func(pf pframe) int { return countSolid(pf.pix, pf.w, pf.h, 92, pf.w, fg) }
	differ := false
	for y := 0; y < a.h && len(a.pix) == len(b.pix); y++ {
		for x := 92; x < a.w; x++ {
			if ra, ga, ba, _ := pixAt(a.pix, a.w, x, y); true {
				if rb, gb, bb, _ := pixAt(b.pix, b.w, x, y); ra != rb || ga != gb || ba != bb {
					differ = true
				}
			}
		}
	}
	if t.dir != "" && len(b.pix) > 0 {
		savePNG(filepath.Join(t.dir, "states-progress-percent.png"), b.pix, b.w, b.h, 4)
	}
	t.check("percent mode displays the percentage matching the progress", a.text == percentText(a.f) && b.text == percentText(b.f) && a.text != b.text && a.text != "" && zone(a) >= 10 && zone(b) >= 10 && differ,
		fmt.Sprintf("early label %q (fraction %.3f, %d glyph px), later label %q (fraction %.3f, %d glyph px), pixels differ=%v", a.text, a.f, zone(a), b.text, b.f, zone(b), differ))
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
	counters := t.s.Overlay.Controller.OverlayProgress()
	defer t.s.Overlay.Controller.SetProgress(counters)
	// representative mix: input-free actions, a short delay, and a stored-position move, repeated
	mix := []model.Action{
		{Type: model.ActionMouseStorePos}, {Type: model.ActionDelay, DelayMs: 10}, {Type: model.ActionMouseMoveStored},
		{Type: model.ActionLoop, LoopCount: 3, Actions: []model.Action{{Type: model.ActionMouseStorePos}, {Type: model.ActionDelay, DelayMs: 5}}},
		{Type: model.ActionMouseStorePos},
	}
	run := func(st model.OverlayStyle, instrumented bool, id string) float64 {
		if instrumented {
			t.s.Overlay.Controller.SetProgress(counters)
		} else {
			t.s.Overlay.Controller.SetProgress(nil)
		}
		t.apply(st)
		time.Sleep(100 * time.Millisecond)
		var acts []model.Action
		for i := 0; i < 30; i++ {
			acts = append(acts, mix...)
		}
		start := time.Now()
		if !t.start(model.Script{ID: id, Name: "Fixture Timing", Enabled: true, RunMode: model.RunModeOnce, Actions: acts}) {
			return -1
		}
		for t.h.RunningScriptID() == id && time.Since(start) < 15*time.Second {
			time.Sleep(time.Millisecond)
		}
		if t.h.RunningScriptID() == id {
			t.s.Overlay.Controller.StopRunningScript()
			return -1 // never finished within 15 s
		}
		return float64(time.Since(start).Milliseconds())
	}
	var tNone, tCount, tAnim []float64
	for i := 0; i < runs; i++ {
		tNone = append(tNone, run(off, false, fmt.Sprintf("fx-time-none-%d", i)))
		tCount = append(tCount, run(off, true, fmt.Sprintf("fx-time-count-%d", i)))
		tAnim = append(tAnim, run(on, true, fmt.Sprintf("fx-time-anim-%d", i)))
	}
	allOK := func(v []float64) bool {
		for _, x := range v {
			if x <= 0 {
				return false
			}
		}
		return len(v) == runs
	}
	if !allOK(tNone) || !allOK(tCount) || !allOK(tAnim) {
		t.check("script timing: every run in all three configurations completed", false,
			fmt.Sprintf("a run failed to start or finish (-1): counters off=%v on=%v animating=%v", tNone, tCount, tAnim))
		return
	}
	mNone, mCount, mAnim := median(tNone), median(tCount), median(tAnim)
	t.check("script timing: progress counters on vs off (representative action mix)", mNone > 0 && mCount <= mNone*1.05+30,
		fmt.Sprintf("median wall time: counters off %.0f ms, on %.0f ms (delta %+.0f ms, %+.1f%%; limit 5%% + 30 ms); off=%v on=%v", mNone, mCount, mCount-mNone, (mCount-mNone)/mNone*100, tNone, tCount))
	t.check("script timing unchanged with the overlay animating", mNone > 0 && mAnim <= mNone*1.05+30,
		fmt.Sprintf("median wall time: counters off %.0f ms, counters on + ring animating %.0f ms (delta %+.0f ms, %+.1f%%; limit 5%% + 30 ms); animating=%v", mNone, mAnim, mAnim-mNone, (mAnim-mNone)/mNone*100, tAnim))

	// Limit: the RCtrl/hotkey SendInput path is not re-driven under animation (it toggles the global
	// state, which ends the animating script); the UI-thread dispatch latency below is the path the
	// hotkey preview uses to reach the overlay.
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
		c1 := cpuMs()
		if running {
			t.stopAndWait()
		}
		if c0 < 0 || c1 < 0 {
			return -1
		}
		return (c1 - c0) / time.Since(t0).Seconds() / 10 // percent of one core
	}
	cOff, cOn := cpu(false), cpu(true)
	t.check("overlay animation CPU cost is small", cOff >= 0 && cOn >= 0 && cOn-cOff <= 15, fmt.Sprintf("process CPU (%% of one core): idle %.2f%%, running+animating %.2f%% (delta %+.2f pp)", cOff, cOn, cOn-cOff))
}

func maxF(v []float64) (m float64) {
	for _, x := range v {
		m = math.Max(m, x)
	}
	return m
}

// ampersandText checks that a '&' in the user's overlay text is drawn (DT_NOPREFIX) instead of being
// swallowed as a mnemonic prefix: "A&B" must be wider than "AB" and "A&&B" must show both ampersands.
func (t *statesTest) ampersandText() {
	extent := func(text string) (int, string) {
		t.apply(model.OverlayStyle{IdleText: model.StrPtr(text), IdleTextColor: "#FFFFFF", IdleBackground: "#000000"})
		o := t.s.waitOverlay(func(o overlayObs) bool { return o.text == text })
		return countSolid(o.pix, o.w, o.h, 0, o.w, [3]uint8{255, 255, 255}), o.text
	}
	plain, _ := extent("AB")
	amp, txt := extent("A&B")
	dbl, _ := extent("A&&B")
	t.check("an ampersand in the overlay text is drawn, not swallowed as a mnemonic", txt == "A&B" && amp > plain+8 && dbl > amp,
		fmt.Sprintf("solid glyph pixels: AB=%d A&B=%d A&&B=%d", plain, amp, dbl))
}

// emptyText: a deliberately empty idle text draws no label at all (no "?" fallback). lastText records
// the request before any fallback, so the proof is pixels: with white text on a black background the
// frame must contain no white pixel and be fully background.
func (t *statesTest) emptyText() {
	t.apply(model.OverlayStyle{IdleText: model.StrPtr(""), IdleTextColor: "#FFFFFF", IdleBackground: "#000000"})
	o := t.s.waitOverlay(func(o overlayObs) bool {
		return o.text == "" && o.w > 0 && countSolid(o.pix, o.w, o.h, 0, o.w, [3]uint8{0, 0, 0}) > 0
	})
	textZone := indicatorPad + 24 + indicatorGap // right of the idle state icon
	white := countSolid(o.pix, o.w, o.h, textZone, o.w, [3]uint8{255, 255, 255})
	icon := countSolid(o.pix, o.w, o.h, 0, textZone, [3]uint8{255, 255, 255})
	bg := countSolid(o.pix, o.w, o.h, 0, o.w, [3]uint8{0, 0, 0})
	t.check("an empty idle text draws no glyph (no \"?\" fallback)", white == 0 && bg > 0 && icon > 0,
		fmt.Sprintf("text-zone white pixels=%d icon white pixels=%d background pixels=%d of %d", white, icon, bg, o.w*o.h))
}
