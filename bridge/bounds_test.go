package bridge

import (
	"testing"

	"github.com/yanmad27/supcua-v2/model"
)

var work1080 = Rect{0, 0, 1920, 1040}

func TestBoundsScalesByRealDPIAndAddsFrame(t *testing.T) {
	for _, c := range []struct{ dpi, wantW, wantH int }{
		{96, 1000 + 16, 700 + 39}, {144, 1500 + 16, 1040}, {192, 1920, 1040}, // 150%: height clamps; 200%: both clamp
	} {
		o := computeEditorBounds(BoundsIn{CssW: 1000, CssH: 700, DPI: c.dpi, FrameW: 16, FrameH: 39, Work: work1080, OwnerCX: 960, OwnerCY: 520})
		if o.Outer.W() != c.wantW || o.Outer.H() != c.wantH {
			t.Errorf("dpi %d: %dx%d want %dx%d", c.dpi, o.Outer.W(), o.Outer.H(), c.wantW, c.wantH)
		}
	}
}

func TestBoundsWidthClampAsksForRemeasureAtTheClampedCssWidth(t *testing.T) {
	o := computeEditorBounds(BoundsIn{CssW: 1400, CssH: 800, DPI: 192, FrameW: 16, FrameH: 39, Work: work1080, OwnerCX: 960, OwnerCY: 520})
	if !o.WidthClamped || o.Outer.W() != 1920 || o.RemeasureCssW != (1920-16)*96/192 {
		t.Fatalf("%+v", o)
	}
	o = computeEditorBounds(BoundsIn{CssW: 1000, CssH: 3000, DPI: 96, FrameW: 16, FrameH: 39, Work: work1080, OwnerCX: 960, OwnerCY: 520})
	if o.WidthClamped || !o.Clamped || o.Outer.H() != 1040 {
		t.Fatalf("height-only clamp must not remeasure: %+v", o)
	}
}

func TestBoundsWidthFloorNaturalHeightAndTinyWorkArea(t *testing.T) {
	o := computeEditorBounds(BoundsIn{CssW: 100, CssH: 100, DPI: 96, FrameW: 16, FrameH: 39, Work: work1080, OwnerCX: 100, OwnerCY: 100})
	if o.Outer.W() != MinCssW+16 || o.Outer.H() != MinCssH+39 {
		t.Fatalf("floor: %+v", o)
	}
	tiny := Rect{0, 0, 1024, 576} // 1024x576 work area at 150%: the minimum no longer fits
	o = computeEditorBounds(BoundsIn{CssW: 900, CssH: 700, DPI: 144, FrameW: 24, FrameH: 58, Work: tiny, OwnerCX: 500, OwnerCY: 300})
	if o.Outer.W() > 1024 || o.Outer.H() > 576 || o.Outer.W() <= 0 || o.Outer.L < 0 || o.Outer.T < 0 || o.Outer.R > 1024 || o.Outer.B > 576 {
		t.Fatalf("tiny: %+v", o)
	}
}

func TestBoundsPlacementCentresOnOwnerInsideWorkArea(t *testing.T) {
	o := computeEditorBounds(BoundsIn{CssW: 800, CssH: 600, DPI: 96, FrameW: 16, FrameH: 39, Work: work1080, OwnerCX: 10, OwnerCY: 5})
	if o.Outer.L != 0 || o.Outer.T != 0 {
		t.Fatalf("must stay inside: %+v", o)
	}
	o = computeEditorBounds(BoundsIn{CssW: 800, CssH: 600, DPI: 96, FrameW: 16, FrameH: 39, Work: work1080, OwnerCX: 960, OwnerCY: 520})
	if o.Outer.L != 960-o.Outer.W()/2 {
		t.Fatalf("centred: %+v", o)
	}
}

func TestRememberedSizeAndMaximizedAreAlwaysIgnored(t *testing.T) {
	for _, version := range []int{0, model.EditorLayoutVersion} {
		m := model.EditorWindow{X: 100, Y: 100, W: 1800, H: 1000, Maximized: true, Version: version}
		o := computeEditorBounds(BoundsIn{CssW: 900, CssH: 600, DPI: 96, FrameW: 16, FrameH: 39, Work: work1080, Remembered: m})
		if o.Outer != (Rect{100, 100, 1016, 739}) {
			t.Fatalf("version=%d: %+v", version, o)
		}
	}
}

func TestLayoutVersionMismatchInvalidatesTheSizeButKeepsThePosition(t *testing.T) {
	old := model.EditorWindow{X: 300, Y: 200, W: 900, H: 700, Version: model.EditorLayoutVersion - 1}
	o := computeEditorBounds(BoundsIn{CssW: 1000, CssH: 600, DPI: 96, FrameW: 16, FrameH: 39, Work: work1080, OwnerCX: 960, OwnerCY: 520, Remembered: old})
	if o.Outer.W() != 1016 || o.Outer.H() != 639 {
		t.Fatalf("size must come from measurement: %+v", o)
	}
	if o.Outer.L != 300 || o.Outer.T != 200 {
		t.Fatalf("position must be kept: %+v", o)
	}
	old.X = 5000 // an unreachable remembered position falls back to the owner placement
	o = computeEditorBounds(BoundsIn{CssW: 1000, CssH: 600, DPI: 96, FrameW: 16, FrameH: 39, Work: work1080, OwnerCX: 960, OwnerCY: 520, Remembered: old})
	if o.Outer.L == 5000 {
		t.Fatal("off-screen position must not be kept")
	}
}

func TestRememberedPositionKeepsOriginalOverlapAndMinimum(t *testing.T) {
	for name, m := range map[string]model.EditorWindow{
		"off screen": {X: 5000, Y: 5000, W: 900, H: 700}, "too small": {X: 100, Y: 100, W: 300, H: 200}, "unset": {},
	} {
		if rememberedPosition(m, 96, work1080) {
			t.Errorf("%s accepted", name)
		}
	}
	if !rememberedPosition(model.EditorWindow{X: -700, Y: -500, W: 900, H: 700}, 96, work1080) {
		t.Fatal("partially offscreen position with enough overlap must remain valid")
	}
}
