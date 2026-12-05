package ui

import (
	"image"
	"math"
	"testing"

	"github.com/yanmad27/supcua-v2/app/status"
	"github.com/yanmad27/supcua-v2/model"
)

func TestLayoutOverlayMatchesFrontendVectors(t *testing.T) {
	if l := layoutOverlay(136, 32, "", 0); l.R != 0 || l.Text != image.Rect(0, 0, 136, 32) {
		t.Fatalf("no indicator must keep the whole window as the text box: %+v", l)
	}
	l := layoutOverlay(136, 32, model.OverlayProgressRing, 0)
	if l.R != 12 || l.Ind != image.Pt(18, 16) || l.Text.Min.X != 34 || l.Text.Max.X != 130 {
		t.Fatalf("ring layout: %+v", l)
	}
	l = layoutOverlay(136, 32, model.OverlayProgressPercent, 34)
	if l.Text.Min.X != 34 || l.Text.Max.X != 92 || l.Pct != image.Rect(96, 0, 130, 32) {
		t.Fatalf("percent layout: %+v", l)
	}
	if layoutOverlay(136, 24, model.OverlayProgressRing, 0).R != 8 || layoutOverlay(136, 10, model.OverlayProgressRing, 0).R != 0 {
		t.Fatal("short overlay layout")
	}
	if l := layoutOverlay(40, 32, model.OverlayProgressPercent, 60); l.Text.Max.X < l.Text.Min.X {
		t.Fatalf("text box inverted: %+v", l)
	}
}

func lit(mask []uint8, level uint8) (n int) {
	for _, v := range mask {
		if v >= level {
			n++
		}
	}
	return n
}

func TestDrawIndicatorRingFillsWithProgress(t *testing.T) {
	const w, h = 136, 32
	l := layoutOverlay(w, h, model.OverlayProgressRing, 0)
	solid := func(f float64) int {
		m := make([]uint8, w*h)
		drawIndicator(m, w, h, l, Indicator{Mode: model.OverlayProgressRing, Fraction: f})
		return lit(m, 200)
	}
	a, b, c, d := solid(0), solid(0.25), solid(0.5), solid(1)
	if !(a < b && b < c && c < d) {
		t.Fatalf("solid pixels must grow with progress: %d %d %d %d", a, b, c, d)
	}
	if ratio := float64(c-a) / float64(d-a); ratio < 0.42 || ratio > 0.58 {
		t.Fatalf("half progress fills %.2f of the ring, want about 0.5", ratio)
	}
	m := make([]uint8, w*h)
	drawIndicator(m, w, h, l, Indicator{Mode: model.OverlayProgressRing})
	for y := 0; y < h; y++ {
		for x := 40; x < w; x++ {
			if m[y*w+x] != 0 {
				t.Fatalf("indicator drew outside its zone at %d,%d", x, y)
			}
		}
	}
}

func TestDrawIndicatorSpinnerRotatesAndIndeterminateHasNoFill(t *testing.T) {
	const w, h = 136, 32
	l := layoutOverlay(w, h, model.OverlayProgressPercent, 34)
	frame := func(phase float64) []uint8 {
		m := make([]uint8, w*h)
		drawIndicator(m, w, h, l, Indicator{Mode: model.OverlayProgressPercent, Phase: phase})
		return m
	}
	a, b := frame(0), frame(0.5)
	same := true
	for i := range a {
		if a[i] != b[i] {
			same = false
			break
		}
	}
	if same || lit(a, 200) == 0 {
		t.Fatal("spinner frames must differ and be visible")
	}
	if d := lit(a, 200) - lit(b, 200); d > 6 || d < -6 {
		t.Fatalf("a rotated arc must keep its size: %d vs %d", lit(a, 200), lit(b, 200))
	}
	r1 := make([]uint8, w*h)
	drawIndicator(r1, w, h, layoutOverlay(w, h, model.OverlayProgressRing, 0), Indicator{Mode: model.OverlayProgressRing, Fraction: 1, Indeterminate: true})
	r2 := make([]uint8, w*h)
	drawIndicator(r2, w, h, layoutOverlay(w, h, model.OverlayProgressRing, 0), Indicator{Mode: model.OverlayProgressRing, Fraction: 0, Indeterminate: true})
	if lit(r1, 1) != lit(r2, 1) {
		t.Fatal("an indeterminate ring must ignore the fraction")
	}
}

func TestPercentTextAndPhase(t *testing.T) {
	for f, want := range map[float64]string{-1: "0%", 0: "0%", 0.376: "37%", 0.999: "99%", 1: "100%", 7: "100%"} {
		if got := percentText(f); got != want {
			t.Errorf("percentText(%v) = %q, want %q", f, got, want)
		}
	}
	if indicatorPhase(0) != 0 || indicatorPhase(450) != 0.5 || indicatorPhase(900) != 0 {
		t.Fatal("phase period")
	}
}

func TestPresentDisabledLookAndGlyphs(t *testing.T) {
	st := model.OverlayStyle{TextColor: "#111111", DisabledText: model.StrPtr("OFF"), DisabledTextColor: "#CC0000", DisabledBackground: "#101010"}.Resolve()
	p := presentWith(status.Snapshot{}, st, 0, 0, Indicator{})
	if p.Text != "OFF" || p.RGB != [3]uint8{0xCC, 0, 0} || p.Background != "#101010" || p.Indicator.Mode != IndicatorDisabled {
		t.Fatalf("disabled look: %+v", p)
	}
	empty := model.OverlayStyle{DisabledText: model.StrPtr("")}.Resolve()
	if p := presentWith(status.Snapshot{}, empty, 0, 0, Indicator{}); p.Text != "" {
		t.Fatalf("empty disabled text = no text: %q", p.Text)
	}
	for _, mode := range []string{IndicatorIdle, IndicatorDisabled} {
		l := layoutOverlay(136, 32, mode, 99)
		if l.R == 0 || l.Pct != (image.Rectangle{}) || l.Text.Min.X <= int(l.R)*2 {
			t.Fatalf("%s layout: %+v", mode, l)
		}
		mask := make([]uint8, 136*32)
		drawIndicator(mask, 136, 32, l, Indicator{Mode: mode})
		var solid, ink int
		for _, v := range mask {
			if v == 255 {
				solid++
			}
			if v > 0 {
				ink++
			}
		}
		if solid < 8 || ink < 30 {
			t.Fatalf("%s glyph too faint: solid=%d ink=%d", mode, solid, ink)
		}
	}
}

func TestPresentPerStateLook(t *testing.T) {
	st := model.OverlayStyle{Background: "#222222", TextColor: "#111111", IdleText: model.StrPtr("WAIT"), IdleTextColor: "#AABBCC", RunText: model.StrPtr("GO"), RunBackground: "#00FF00", RunProgress: model.OverlayProgressRing}.Resolve()
	run := status.Snapshot{GlobalActive: true, RunningScriptName: "my_script"}
	ind := Indicator{Fraction: 0.5, Phase: 0.25}

	p := presentWith(run, st, 1, 2, ind)
	if p.Text != "GO: my_script" || p.Background != "#00FF00" || p.RGB != [3]uint8{0x11, 0x11, 0x11} || p.Indicator.Mode != model.OverlayProgressRing || p.Indicator.Fraction != 0.5 {
		t.Fatalf("running: %+v", p)
	}
	idle := presentWith(status.Snapshot{GlobalActive: true}, st, 1, 2, ind)
	if idle.Text != "WAIT" || idle.RGB != [3]uint8{0xAA, 0xBB, 0xCC} || idle.Background != "#222222" || idle.Indicator.Mode != IndicatorIdle {
		t.Fatalf("idle carries the idle glyph: %+v", idle)
	}
	off := presentWith(status.Snapshot{}, st, 1, 2, ind)
	if off.Text != "DISABLE" || off.RGB != [3]uint8{0x11, 0x11, 0x11} || off.Background != "#222222" || off.Indicator.Mode != IndicatorDisabled {
		t.Fatalf("disabled is unchanged by per-state options: %+v", off)
	}
	hide := st
	hide.RunShowName = false
	if p := presentWith(run, hide, 0, 0, ind); p.Text != "GO" {
		t.Fatalf("name hidden: %q", p.Text)
	}
	noProg := st
	noProg.RunProgress = ""
	if p := presentWith(run, noProg, 0, 0, ind); p.Indicator.Mode != "" {
		t.Fatal("progress off must not draw an indicator")
	}
}

func TestPresentDefaultsEqualTodaysOverlay(t *testing.T) {
	st := model.OverlayStyle{}.Resolve()
	run := presentFor(status.Snapshot{GlobalActive: true, RunningScriptName: "fixture_probe"}, st, 10, 10)
	if run.Text != "RUN: fixture_probe" || run.RGB != colorGreenActive || run.Background != model.OverlayDefaultBackground || run.Indicator.Mode != "" {
		t.Fatalf("%+v", run)
	}
	if p := presentFor(status.Snapshot{GlobalActive: true}, st, 10, 10); p.Text != "IDLE" || p.RGB != colorGrayIdle {
		t.Fatalf("%+v", p)
	}
}

func TestRingIndicatorHasNoCentreDot(t *testing.T) {
	const w, h = 136, 32
	l := layoutOverlay(w, h, model.OverlayProgressRing, 0)
	inner := l.R - math.Max(2, l.R/4) - 2
	in := int(inner)
	for _, phase := range []float64{0, 0.25, 0.5, 0.75} {
		m := make([]uint8, w*h)
		drawIndicator(m, w, h, l, Indicator{Mode: model.OverlayProgressRing, Fraction: 0.5, Phase: phase})
		for y := l.Ind.Y - in; y <= l.Ind.Y+in; y++ {
			for x := l.Ind.X - in; x <= l.Ind.X+in; x++ {
				if math.Hypot(float64(x-l.Ind.X), float64(y-l.Ind.Y)) <= inner && m[y*w+x] != 0 {
					t.Fatalf("phase %.2f: ring interior pixel %d,%d is drawn, want empty", phase, x, y)
				}
			}
		}
	}
}
