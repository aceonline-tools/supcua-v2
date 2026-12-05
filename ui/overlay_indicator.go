package ui

import (
	"image"
	"math"

	"github.com/yanmad27/supcua-v2/model"
)

// IndicatorFPS bounds the repaint rate while a script runs with progress on.
const IndicatorFPS = 12

const (
	indicatorPad    = 6
	indicatorGap    = 4
	spinnerPeriodMs = 900
)

// overlayLayout is where the indicator, the text and the percentage go inside the overlay.
type overlayLayout struct {
	Ind  image.Point // indicator centre
	R    float64     // indicator outer radius; 0 = no indicator
	Text image.Rectangle
	Pct  image.Rectangle // empty unless percent mode
}

// layoutOverlay keeps the exact legacy text box (the whole window) when there is no indicator, and
// otherwise reserves a left zone for it and, in percent mode, a right zone pctW wide.
func layoutOverlay(w, h int, mode string, pctW int) overlayLayout {
	l := overlayLayout{Text: image.Rect(0, 0, w, h)}
	if mode == model.OverlayProgressOff {
		return l
	}
	glyph := mode == IndicatorIdle || mode == IndicatorDisabled
	d := min(h-8, 24)
	if d < 8 {
		return l
	}
	l.R = float64(d) / 2
	l.Ind = image.Pt(indicatorPad+d/2, h/2)
	l.Text.Min.X = indicatorPad + d + indicatorGap
	l.Text.Max.X = w - indicatorPad
	if !glyph && mode == model.OverlayProgressPercent && pctW > 0 {
		l.Pct = image.Rect(w-indicatorPad-pctW, 0, w-indicatorPad, h)
		l.Text.Max.X = l.Pct.Min.X - indicatorGap
	}
	if l.Text.Max.X < l.Text.Min.X {
		l.Text.Max.X = l.Text.Min.X
	}
	return l
}

// arcCoverage is the anti-aliased coverage of a ring segment at pixel centre (px, py): radius band
// [r-th, r], angles from `from` sweeping `sweep` radians clockwise from 12 o'clock.
func arcCoverage(px, py, cx, cy, r, th, from, sweep float64) float64 {
	dx, dy := px-cx, py-cy
	d := math.Hypot(dx, dy)
	radial := math.Min(math.Min(d-(r-th)+0.5, r-d+0.5), 1)
	if radial <= 0 {
		return 0
	}
	if sweep >= 2*math.Pi {
		return radial
	}
	a := math.Mod(math.Atan2(dx, -dy)-from+4*math.Pi, 2*math.Pi)
	if a > sweep {
		return 0
	}
	// soften the two ends by half a pixel of arc length
	edge := math.Min(a*d+0.5, (sweep-a)*d+0.5)
	return radial * math.Min(math.Max(edge, 0), 1)
}

func maxMask(mask []uint8, w, x, y int, cov float64, level uint8) {
	if cov <= 0 {
		return
	}
	v := uint8(cov*float64(level) + 0.5)
	if i := y*w + x; v > mask[i] {
		mask[i] = v
	}
}

// drawIndicator paints the spinner / ring into the coverage mask (text colour, level 255 solid,
// ~30% for the ring track). ring: track + arc filled to Fraction;
// percent: a rotating 270 degree arc. Indeterminate drops the fill and shows the rotating arc only.
func drawIndicator(mask []uint8, w, h int, l overlayLayout, ind Indicator) {
	if l.R == 0 {
		return
	}
	cx, cy := float64(l.Ind.X), float64(l.Ind.Y)
	th := math.Max(2, l.R/4)
	rot := 2 * math.Pi * math.Mod(ind.Phase, 1)
	if ind.Mode == IndicatorIdle || ind.Mode == IndicatorDisabled {
		drawGlyph(mask, w, h, l, ind.Mode)
		return
	}
	for y := max(l.Ind.Y-int(l.R)-1, 0); y <= min(l.Ind.Y+int(l.R)+1, h-1); y++ {
		for x := max(l.Ind.X-int(l.R)-1, 0); x <= min(l.Ind.X+int(l.R)+1, w-1); x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			switch {
			case ind.Mode == model.OverlayProgressRing && !ind.Indeterminate:
				maxMask(mask, w, x, y, arcCoverage(px, py, cx, cy, l.R, th, 0, 2*math.Pi), 80)
				maxMask(mask, w, x, y, arcCoverage(px, py, cx, cy, l.R, th, 0, 2*math.Pi*math.Min(math.Max(ind.Fraction, 0), 1)), 255)
			default:
				maxMask(mask, w, x, y, arcCoverage(px, py, cx, cy, l.R, th, 0, 2*math.Pi), 60)
				maxMask(mask, w, x, y, arcCoverage(px, py, cx, cy, l.R, th, rot, 1.5*math.Pi), 255)
			}
		}
	}
}

// segmentCoverage is the anti-aliased coverage of a round-capped line of thickness th from (ax, ay)
// to (bx, by) at pixel centre (px, py).
func segmentCoverage(px, py, ax, ay, bx, by, th float64) float64 {
	vx, vy := bx-ax, by-ay
	t := math.Min(math.Max(((px-ax)*vx+(py-ay)*vy)/(vx*vx+vy*vy), 0), 1)
	d := math.Hypot(px-(ax+t*vx), py-(ay+t*vy))
	return math.Min(math.Max(th/2-d+0.5, 0), 1)
}

// drawGlyph paints the state icon in the spinner's footprint and weight. Idle: the spinner's faint
// track with a solid centre dot (ready, nothing moving). Disabled: a dimmed ring crossed by a solid
// slash (off). Both read at the minimum 8 px diameter and take the state's text colour.
func drawGlyph(mask []uint8, w, h int, l overlayLayout, mode string) {
	cx, cy := float64(l.Ind.X), float64(l.Ind.Y)
	th := math.Max(2, l.R/4)
	k := l.R * 0.7
	for y := max(l.Ind.Y-int(l.R)-1, 0); y <= min(l.Ind.Y+int(l.R)+1, h-1); y++ {
		for x := max(l.Ind.X-int(l.R)-1, 0); x <= min(l.Ind.X+int(l.R)+1, w-1); x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			if mode == IndicatorIdle {
				maxMask(mask, w, x, y, arcCoverage(px, py, cx, cy, l.R, th, 0, 2*math.Pi), 60)
				maxMask(mask, w, x, y, math.Min(math.Max(l.R*0.5-math.Hypot(px-cx, py-cy)+0.5, 0), 1), 255)
				continue
			}
			maxMask(mask, w, x, y, arcCoverage(px, py, cx, cy, l.R, th, 0, 2*math.Pi), 140)
			maxMask(mask, w, x, y, segmentCoverage(px, py, cx-k, cy+k, cx+k, cy-k, th), 255)
		}
	}
}

// indicatorPhase is the spinner angle fraction (0..1) at a millisecond clock.
func indicatorPhase(nowMs int64) float64 {
	return float64(nowMs%spinnerPeriodMs) / spinnerPeriodMs
}

// percentText is the percentage label for a fraction (0..1).
func percentText(f float64) string {
	p := int(math.Min(math.Max(f, 0), 1)*100 + 1e-9)
	return itoa(p) + "%"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [4]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
