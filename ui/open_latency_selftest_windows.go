//go:build windows

package ui

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"

	"github.com/yanmad27/supcua-v2/locale"
	"github.com/yanmad27/supcua-v2/otrace"
)

var user32dll = syscall.NewLazyDLL("user32.dll")

type mouseInput struct {
	typ   uint32
	_     uint32
	dx    int32
	dy    int32
	data  uint32
	flags uint32
	time  uint32
	_     uint32
	extra uintptr
}

const (
	inputMouse       = 0
	mouseEventLeftDn = 0x0002
	mouseEventLeftUp = 0x0004
)

// SendMouseButton sends one left-button event at the current cursor position.
func SendMouseButton(up bool) error {
	fl := uint32(mouseEventLeftDn)
	if up {
		fl = mouseEventLeftUp
	}
	in := mouseInput{typ: inputMouse, flags: fl}
	n, _, err := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	if n != 1 {
		return err
	}
	return nil
}

// clickAt moves the real cursor to the screen point and clicks it (clicks=2 is a double-click). It
// returns the time just before the button-up that completes the last click.
func clickAt(x, y, clicks int) (time.Time, error) {
	if !win.SetCursorPos(int32(x), int32(y)) {
		return time.Time{}, fmt.Errorf("SetCursorPos(%d,%d) failed", x, y)
	}
	time.Sleep(60 * time.Millisecond)
	var t time.Time
	for i := 0; i < clicks; i++ {
		if err := SendMouseButton(false); err != nil {
			return t, err
		}
		time.Sleep(15 * time.Millisecond)
		t = time.Now()
		if err := SendMouseButton(true); err != nil {
			return t, err
		}
		if i+1 < clicks {
			time.Sleep(40 * time.Millisecond)
		}
	}
	return t, nil
}

// elemJS returns the centre of the first element matching the selector (optionally whose text starts
// with the prefix) in CSS pixels, after scrolling it into view; the host converts it to screen pixels.
func elemJS(sel, prefix string) string {
	return fmt.Sprintf(`(function(){var l=[].slice.call(document.querySelectorAll(%q));var e=null;
for(var i=0;i<l.length;i++){if(!%q||(l[i].textContent||'').trim().indexOf(%q)===0){e=l[i];break}}
if(!e)return null;e.scrollIntoView({block:'nearest'});var r=e.getBoundingClientRect();
return {x:r.left+r.width/2,y:r.top+r.height/2,dpr:window.devicePixelRatio,disabled:!!e.disabled}})()`, sel, prefix, prefix)
}

func (s *SelfTest) screenPoint(sel, prefix string) (x, y int, err error) {
	r, err := s.drive(fmt.Sprintf("pt-%d", time.Now().UnixNano()), elemJS(sel, prefix), 5*time.Second)
	if err != nil {
		return 0, 0, err
	}
	var p *struct {
		X, Y, Dpr float64
		Disabled  bool
	}
	if err := json.Unmarshal(r.V, &p); err != nil || p == nil {
		return 0, 0, fmt.Errorf("element %q %q not found", sel, prefix)
	}
	if p.Disabled {
		return 0, 0, fmt.Errorf("element %q is disabled", sel)
	}
	pt := win.POINT{}
	win.ClientToScreen(win.HWND(s.UI.HWND()), &pt)
	return int(pt.X) + int(math.Round(p.X*p.Dpr)), int(pt.Y) + int(math.Round(p.Y*p.Dpr)), nil
}

// frameStats classifies a BGRA frame: dominant is the share of the single most common colour, white
// the share of near-white pixels. A frame that is uniform or mostly white is blank.
type frameStats struct {
	W, H     int
	Dominant float64
	White    float64
}

func (f frameStats) Blank() bool { return f.W == 0 || f.Dominant > 0.985 || f.White > 0.97 }
func (f frameStats) String() string {
	return fmt.Sprintf("%dx%d dominant=%.3f white=%.3f", f.W, f.H, f.Dominant, f.White)
}

func analyzeFrame(pix []byte, w, h int) frameStats {
	st := frameStats{W: w, H: h}
	if w*h == 0 || len(pix) < w*h*4 {
		return st
	}
	cnt := map[uint32]int{}
	white := 0
	for i := 0; i < w*h; i++ {
		b, g, r := pix[i*4], pix[i*4+1], pix[i*4+2]
		cnt[uint32(b)|uint32(g)<<8|uint32(r)<<16]++
		if b >= 0xF4 && g >= 0xF4 && r >= 0xF4 {
			white++
		}
	}
	top := 0
	for _, c := range cnt {
		if c > top {
			top = c
		}
	}
	st.Dominant, st.White = float64(top)/float64(w*h), float64(white)/float64(w*h)
	return st
}

var procGetLayeredWindowAttributes = user32dll.NewProc("GetLayeredWindowAttributes")

// editorRevealed: visible and not the transparent staging state (alpha 255 or not layered).
func editorRevealed(h uintptr) bool {
	if !win.IsWindowVisible(win.HWND(h)) {
		return false
	}
	var key, alpha uint32
	var flags uint32
	r, _, _ := procGetLayeredWindowAttributes.Call(h, uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&alpha)), uintptr(unsafe.Pointer(&flags)))
	return r == 0 || alpha == 255
}

func captureClient(h uintptr) ([]byte, int, int, error) {
	var cr win.RECT
	if !win.GetClientRect(win.HWND(h), &cr) {
		return nil, 0, 0, fmt.Errorf("GetClientRect failed")
	}
	pt := win.POINT{}
	win.ClientToScreen(win.HWND(h), &pt)
	w, ht := int(cr.Right-cr.Left), int(cr.Bottom-cr.Top)
	if w <= 0 || ht <= 0 {
		return nil, 0, 0, fmt.Errorf("empty client %dx%d", w, ht)
	}
	pix, err := captureScreen(int(pt.X), int(pt.Y), w, ht)
	return pix, w, ht, err
}

var revealByPainted, revealByGrace int

type openTrial struct {
	Kind        string
	path        string
	Visible     time.Duration
	Usable      time.Duration
	Frame       frameStats
	AnyBlank    bool
	BlankFrames int
	ClientW     int
	ClientH     int
	FirstW      int
	FirstH      int
	EarlyFocus  bool // the transparent editor held the foreground before it was revealed
	ActMs       float64
	FocusBack   bool // at the last pre-reveal sample the foreground was the main window
	ByPainted   bool
	ByGrace     bool
	Stages      string
	StageMs     map[string]float64
	err         error
}

const readyJS = `(function(){var n=document.getElementById('ed-name');var m=window.__editorMetrics?window.__editorMetrics():null;
return {name:n?n.value:null,measuring:m?m.measuring:true,w:innerWidth,h:innerHeight}})()`

// openByClick clicks the real main-page control(s) and times the editor's appearance and readiness.
func (s *SelfTest) openByClick(kind, wantName string, shotName string, afterClick func()) openTrial {
	tr := openTrial{Kind: kind}
	main := win.HWND(s.UI.HWND())
	win.ShowWindow(main, win.SW_RESTORE)
	win.SetForegroundWindow(main)
	time.Sleep(150 * time.Millisecond)
	row := func() (int, int, error) { return s.screenPoint(".card.table .tr.row", wantName) }
	var clicks int
	var x, y int
	var err error
	switch kind {
	case "new":
		x, y, err = s.screenPoint(".page-head button.primary", "")
		clicks = 1
	case "dblclick":
		x, y, err = row()
		clicks = 2
	case "edit":
		var rx, ry int
		if rx, ry, err = row(); err == nil {
			if _, err = clickAt(rx, ry, 1); err == nil {
				time.Sleep(250 * time.Millisecond)
				x, y, err = s.screenPoint(".toolbar button", locale.T("common.edit"))
			}
		}
		clicks = 1
	}
	if err != nil {
		tr.err = err
		return tr
	}
	otrace.Reset()
	otrace.At("armed")
	s.Host.ResetLog()
	type vis struct {
		t  time.Time
		h  uintptr
		fr frameStats
		px []byte
		ok bool

		act    bool    // the transparent editor held the foreground
		actMs  float64 // first to last sample while it did
		lastFG win.HWND
	}
	visCh := make(chan vis, 1)
	stop := make(chan struct{})
	go func() {
		var actFirst, actLast time.Time
		var lastFG win.HWND
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case <-stop:
				return
			default:
			}
			if ed := s.UI.Editor(); ed != nil {
				// Foreground on the still-transparent window is recorded as data (first/last sample); the
				// foreground at the last unrevealed sample says where the focus is before the reveal.
				if hw := ed.HWND(); hw != 0 && !editorRevealed(hw) {
					lastFG = win.GetForegroundWindow()
					if lastFG == win.HWND(hw) {
						if actFirst.IsZero() {
							actFirst = time.Now()
						}
						actLast = time.Now()
					}
				}
				if hw := ed.HWND(); hw != 0 && editorRevealed(hw) {
					v := vis{t: time.Now(), h: hw, lastFG: lastFG}
					if !actFirst.IsZero() {
						v.actMs, v.act = ms(actLast.Sub(actFirst)), true
					}
					if px, w, h, err := captureClient(hw); err == nil {
						v.px, v.fr, v.ok = px, analyzeFrame(px, w, h), true
					}
					visCh <- v
					return
				}
			}
			time.Sleep(time.Millisecond)
		}
		visCh <- vis{}
	}()
	t0, err := clickAt(x, y, clicks)
	if afterClick != nil {
		go afterClick()
	}
	if err != nil {
		close(stop)
		tr.err = err
		return tr
	}
	v := <-visCh
	if v.h == 0 {
		tr.err = fmt.Errorf("editor never became visible")
		return tr
	}
	tr.Visible, tr.Frame = v.t.Sub(t0), v.fr
	tr.FirstW, tr.FirstH = v.fr.W, v.fr.H
	if !v.ok || v.fr.Blank() {
		tr.AnyBlank = true
		tr.BlankFrames++
	}
	if dir := os.Getenv(edShotsEnv); dir != "" && shotName != "" && v.ok {
		_ = os.MkdirAll(dir, 0o755)
		savePNG(filepath.Join(dir, shotName+".png"), v.px, v.fr.W, v.fr.H, 1)
	}
	// Usable: the page reports the real content (name field, out of measure mode) AND a screen
	// capture of the editor right then is not blank.
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := s.driveEd(readyJS, 3*time.Second)
		if err == nil {
			var r struct {
				Name      *string
				Measuring bool
			}
			_ = json.Unmarshal(raw, &r)
			if r.Name != nil && !r.Measuring && (wantName == "" && kind == "new" || *r.Name == wantName) {
				px, w, h, cerr := captureClient(v.h)
				if cerr == nil {
					fr := analyzeFrame(px, w, h)
					if !fr.Blank() {
						tr.Usable = time.Since(t0)
						tr.ClientW, tr.ClientH = w, h
						break
					}
					tr.AnyBlank, tr.BlankFrames = true, tr.BlankFrames+1
				}
			}
		}
	}
	tr.EarlyFocus, tr.ActMs, tr.FocusBack = v.act, v.actMs, v.lastFG == main
	for _, m := range otrace.Marks() {
		switch m.Name {
		case "reveal-by-painted":
			tr.ByPainted = true
			revealByPainted++
		case "reveal-by-grace":
			tr.ByGrace = true
			revealByGrace++
		}
	}
	tr.StageMs = s.stageMarks(t0)
	tr.Stages = stageLine(tr.StageMs)
	return tr
}

const marksJS = `(function(){var o=performance.timeOrigin,r={};performance.getEntriesByType('mark').forEach(function(m){if(m.name.indexOf('eo:')===0)r[m.name.slice(3)]=o+m.startTime});
var n=performance.getEntriesByType('navigation')[0];if(n){r.dcl=o+n.domContentLoadedEventEnd;r.nav=o+n.responseStart;r['nav-start']=o+n.startTime;r['nav-fetch']=o+n.fetchStart;r['nav-resp-end']=o+n.responseEnd;r['nav-interactive']=o+n.domInteractive;if(n.loadEventEnd>0)r['nav-load']=o+n.loadEventEnd}
var f=0,l=0;performance.getEntriesByType('resource').forEach(function(e){if(/\.js(\?|$)/.test(e.name)){if(!f||e.startTime<f)f=e.startTime;if(e.responseEnd>l)l=e.responseEnd}});if(f){r['js-first-start']=o+f;r['js-last-end']=o+l}return r})()`

// stageMarks merges the host marks and the page marks into ms-from-click values per stage name.
func (s *SelfTest) stageMarks(t0 time.Time) map[string]float64 {
	out := map[string]float64{}
	for _, k := range otrace.Marks() {
		out[k.Name] = ms(k.At.Sub(t0))
	}
	if raw, err := s.driveEd(marksJS, 3*time.Second); err == nil {
		var pm map[string]float64
		if json.Unmarshal(raw, &pm) == nil {
			for k, v := range pm {
				out["page:"+k] = v - float64(t0.UnixNano())/1e6
			}
		}
	}
	return out
}

// stageLine renders the stage marks as one ordered "name=ms" line from the click.
func stageLine(all map[string]float64) string {
	names := make([]string, 0, len(all))
	for k := range all {
		names = append(names, k)
	}
	sort.SliceStable(names, func(i, j int) bool { return all[names[i]] < all[names[j]] })
	var b strings.Builder
	for _, k := range names {
		fmt.Fprintf(&b, " %s=%.0f", k, all[k])
	}
	return b.String()
}

func (s *SelfTest) closeEditorAndWait() bool {
	ed := s.UI.Editor()
	if ed == nil {
		return true
	}
	h := ed.HWND()
	win.PostMessage(win.HWND(h), win.WM_CLOSE, 0, 0)
	_, gone := s.waitEditorGone(h, 15*time.Second)
	return gone && waitFor(5*time.Second, func() bool { return !s.EditOpen() })
}

// openLatency clicks the real main-page New button, double-clicks a script row and clicks Edit, n+1
// times each (the first open of each kind, then n repeats), and reports click→visible and
// click→usable plus the stage breakdown.
func (s *SelfTest) openLatency(scriptName string, step func(string, bool, string) bool) {
	otrace.Enable()
	const repeats = 5
	report := olReport{}
	defer func() { report.write() }()
	defer s.Host.SetWarm(true)
	for _, kind := range []string{"new", "dblclick", "edit"} {
		okKind := true
		var summary []string
		for _, mode := range []string{"cold", "warm"} {
			s.Host.SetWarm(mode == "warm")
			var first openTrial
			var vis, use []float64
			rec := olScenario{Kind: kind, Path: mode}
			okAll, blank := true, 0
			for i := 0; i <= repeats; i++ {
				want := scriptName
				if kind == "new" {
					want = ""
				}
				shot := ""
				if i == 0 {
					shot = "open-first-frame-" + kind
				}
				if mode == "warm" {
					waitFor(5*time.Second, s.Host.WarmReady)
				}
				tr := s.openByClick(kind, want, shot, nil)
				tr.path = "cold"
				if slices.Contains(s.Host.Log(), "adopt") {
					tr.path = "warm"
				}
				if tr.err != nil || tr.Usable == 0 {
					step(fmt.Sprintf("open latency: %s #%d", kind, i), false, fmt.Sprint(tr.err))
					okAll = false
					s.closeEditorAndWait()
					continue
				}
				fmt.Printf("open-latency %s #%d visible=%.0fms usable=%.0fms firstFrame=[%s] blankFrames=%d |%s\n",
					kind, i, ms(tr.Visible), ms(tr.Usable), tr.Frame, tr.BlankFrames, tr.Stages)
				blank += tr.BlankFrames
				rec.Trials = append(rec.Trials, olTrial{N: i, Path: tr.path, VisibleMs: ms(tr.Visible), UsableMs: ms(tr.Usable), Stages: tr.StageMs})
				if !strings.Contains(tr.Stages, "page:measured-sent") || tr.Visible > 2*time.Second {
					step(fmt.Sprintf("open latency: %s #%d used the measured natural size (no fallback)", kind, i), false, tr.Stages)
					okAll = false
				}
				if !tr.ByPainted || tr.ByGrace {
					step(fmt.Sprintf("open latency: %s #%d revealed by editor.painted, not the grace timer", kind, i), false, tr.Stages)
					okAll = false
				}
				if tr.EarlyFocus || tr.FirstW != tr.ClientW || tr.FirstH != tr.ClientH {
					step(fmt.Sprintf("open latency: %s #%d no focus on the transparent window before the reveal, no resize after it", kind, i), false, fmt.Sprintf("earlyFocus=%v first=%dx%d usable=%dx%d", tr.EarlyFocus, tr.FirstW, tr.FirstH, tr.ClientW, tr.ClientH))
					okAll = false
				}
				if tr.BlankFrames > 0 {
					step(fmt.Sprintf("open latency: %s #%d never showed a blank frame", kind, i), false, tr.Frame.String())
					okAll = false
				}
				if m, merr := s.edMetrics(); merr != nil || m.M == nil || !m.noScroll() || !m.layoutOK() {
					step(fmt.Sprintf("open latency: %s #%d fits its content at the opened size (no root scroll, flush column bottom, one-row add menus, 6–10px zone slack)", kind, i), false, fmt.Sprint(merr, " ", m))
					okAll = false
				}
				if i == 0 {
					first = tr
				} else {
					vis, use = append(vis, ms(tr.Visible)), append(use, ms(tr.Usable))
				}
				if !s.closeEditorAndWait() {
					step("open latency: close "+kind, false, "editor did not close")
					return
				}
				time.Sleep(400 * time.Millisecond)
			}
			vm, vx := medMax(vis)
			um, ux := medMax(use)
			rec.Visible, rec.Usable = summarizeMs(vis), summarizeMs(use)
			report.Scenarios = append(report.Scenarios, rec)
			// CI-tolerant bounds (shared runner, BitBlt + eval polling floor ~90 ms in "usable"): the stall this
			// guards against was 5000 ms, so these catch any return of it with margin.
			okAll = okAll && vm <= 400 && vx <= 800 && um <= 500 && ux <= 900
			okKind = okKind && okAll
			summary = append(summary, fmt.Sprintf("%s: first visible=%.0fms usable=%.0fms | repeat n=%d visible med=%.0f max=%.0f usable med=%.0f max=%.0f ms | blank frames=%d",
				mode, ms(first.Visible), ms(first.Usable), len(vis), vm, vx, um, ux, blank))
		}
		step("open latency: "+kind, okKind, strings.Join(summary, " || "))
	}
}

// stagingEdgeCases verifies fixed editor styles and rejects both command and API maximization,
// then checks repeated opens while transparent. Main retains its normal resize/maximize styles.
func (s *SelfTest) stagingEdgeCases(scriptName string, step func(string, bool, string) bool) {
	check := func(name string, tr openTrial) {
		ok := tr.err == nil && tr.Usable > 0 && !tr.EarlyFocus && tr.ByPainted && !tr.ByGrace && tr.BlankFrames == 0 && tr.FirstW == tr.ClientW && tr.FirstH == tr.ClientH
		step("staging: "+name, ok, fmt.Sprintf("err=%v earlyFocus=%v painted=%v blank=%d first=%dx%d final=%dx%d visible=%.0fms", tr.err, tr.EarlyFocus, tr.ByPainted, tr.BlankFrames, tr.FirstW, tr.FirstH, tr.ClientW, tr.ClientH, ms(tr.Visible)))
	}
	trial := s.openByClick("dblclick", scriptName, "fixed-editor-first-frame", nil)
	check("fixed editor first frame", trial)
	if ed := s.UI.Editor(); ed != nil {
		done := make(chan struct{})
		s.UI.Post(func() {
			defer close(done)
			h := win.HWND(ed.HWND())
			style := win.GetWindowLong(h, win.GWL_STYLE)
			step("fixed editor: no sizing frame or maximize box", style&(win.WS_THICKFRAME|win.WS_MAXIMIZEBOX) == 0, fmt.Sprintf("style=%#x", style))
			mainStyle := win.GetWindowLong(win.HWND(s.UI.HWND()), win.GWL_STYLE)
			step("main still resizable and maximizable", mainStyle&(win.WS_THICKFRAME|win.WS_MAXIMIZEBOX) == win.WS_THICKFRAME|win.WS_MAXIMIZEBOX, fmt.Sprintf("style=%#x", mainStyle))
			var before, after win.RECT
			win.GetWindowRect(h, &before)
			for _, api := range []bool{false, true} {
				if api {
					win.ShowWindow(h, win.SW_MAXIMIZE)
				} else {
					win.SendMessage(h, win.WM_SYSCOMMAND, win.SC_MAXIMIZE, 0)
				}
				win.GetWindowRect(h, &after)
				var placement win.WINDOWPLACEMENT
				placement.Length = uint32(unsafe.Sizeof(placement))
				ok := win.GetWindowPlacement(h, &placement) && placement.ShowCmd != win.SW_SHOWMAXIMIZED && before == after
				step(fmt.Sprintf("fixed editor: maximize rejected (ShowWindow=%v)", api), ok, fmt.Sprintf("before=%v after=%v show=%d", before, after, placement.ShowCmd))
			}
		})
		<-done
		h := win.HWND(ed.HWND())
		var before, after win.RECT
		win.GetWindowRect(h, &before)
		for _, g := range []struct {
			name string
			key  uint16
		}{{"Win+Up", win.VK_UP}, {"Win+Left", win.VK_LEFT}, {"Win+Right", win.VK_RIGHT}, {"title-bar double-click", 0}} {
			if !activate(h) {
				step("fixed editor: "+g.name+" leaves rectangle unchanged", false, "editor did not become foreground; input not sent")
				continue
			}
			var err error
			if g.key == 0 {
				_, err = clickAt(int(before.Left)+120, int(before.Top)+15, 2)
			} else {
				err = SendKey(win.VK_LWIN, false)
				for _, flags := range []uint32{keyEventExtended, keyEventExtended | keyEventKeyUp} {
					input := kbInput{typ: inputKeyboard, vk: g.key, flags: flags}
					n, _, e := procSendInput.Call(1, uintptr(unsafe.Pointer(&input)), unsafe.Sizeof(input))
					if n != 1 && err == nil {
						err = e
					}
				}
				if e := SendKey(win.VK_LWIN, true); err == nil {
					err = e
				}
			}
			time.Sleep(600 * time.Millisecond) // let the shell finish any snap/maximize animation
			got := win.GetWindowRect(h, &after)
			step("fixed editor: "+g.name+" leaves rectangle unchanged", err == nil && got && before == after, fmt.Sprintf("err=%v before=%v after=%v", err, before, after))
		}
	}
	s.closeEditorAndWait()
	time.Sleep(1500 * time.Millisecond)

	// repeated open while the first is still being created / measured / waiting for its paint.
	tr := s.openByClick("new", "", "staging-double-open-first-frame", func() {
		for _, d := range []time.Duration{30, 60, 120} {
			time.Sleep(d * time.Millisecond)
			_, _ = s.call("editor.openWindow", `{"id":null}`)
		}
	})
	check("repeated open during creation/measure/paint reveals once and never takes the focus while transparent", tr)
	s.closeEditorAndWait()
	step("open latency: reveal cause", revealByGrace == 0 && revealByPainted > 0, fmt.Sprintf("revealed by editor.painted=%d, by grace timer=%d", revealByPainted, revealByGrace))
}

type olTrial struct {
	N         int                `json:"n"`
	Path      string             `json:"path"`
	VisibleMs float64            `json:"visibleMs"`
	UsableMs  float64            `json:"usableMs"`
	Stages    map[string]float64 `json:"stagesMs"`
}

type olSummary struct {
	N      int     `json:"n"`
	Median float64 `json:"median"`
	P90    float64 `json:"p90"`
	Max    float64 `json:"max"`
}

type olScenario struct {
	Kind    string    `json:"kind"`
	Path    string    `json:"path"`
	Visible olSummary `json:"visible"`
	Usable  olSummary `json:"usable"`
	Trials  []olTrial `json:"trials"`
}

type olReport struct {
	Scenarios []olScenario `json:"scenarios"`
}

// summarizeMs is over the repeat trials (the first open of each kind is in Trials only).
func summarizeMs(v []float64) olSummary {
	if len(v) == 0 {
		return olSummary{}
	}
	c := append([]float64(nil), v...)
	sort.Float64s(c)
	return olSummary{N: len(c), Median: c[len(c)/2], P90: c[int(math.Ceil(0.9*float64(len(c))))-1], Max: c[len(c)-1]}
}

// write stores the per-trial JSON at SUPCUA_OPEN_LATENCY_JSON (CI points it into the results artifact).
func (r olReport) write() {
	path := os.Getenv("SUPCUA_OPEN_LATENCY_JSON")
	if path == "" {
		exe, err := os.Executable()
		if err != nil {
			return
		}
		path = exe + ".open-latency.json"
	}
	b, err := json.MarshalIndent(r, "", " ")
	if err != nil {
		return
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		fmt.Println("open-latency json:", err)
	}
}
