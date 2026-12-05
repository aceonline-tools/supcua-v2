package ui

import (
	"strings"
	"unicode/utf16"

	"github.com/yanmad27/supcua-v2/app/status"
	"github.com/yanmad27/supcua-v2/model"
)

var (
	colorGreenActive = [3]uint8{0x00, 0xFF, 0x00}
	colorRedInactive = [3]uint8{0xFF, 0x00, 0x00}
	colorGrayIdle    = [3]uint8{0x80, 0x80, 0x80}
)

// overlayStatus is the overlay text and status colour for a published snapshot. The texts, the
// script-name suffix and per-state colours come from the style.
func overlayStatus(snap status.Snapshot, st model.ResolvedOverlayStyle) (string, [3]uint8) {
	if !snap.GlobalActive {
		return st.DisabledText, colorRedInactive
	}
	if snap.RunningScriptName != "" {
		text := st.RunText
		if st.RunShowName {
			name := sanitizeStatusText(snap.RunningScriptName)
			if text == "" {
				text = name
			} else {
				text += ": " + name
			}
		}
		return text, colorGreenActive
	}
	return st.IdleText, colorGrayIdle
}

// overlayTextUTF16 converts the label to a NUL-terminated UTF-16 buffer. A valid empty text yields just
// the terminator (nothing is drawn); only text that cannot be converted falls back to "?".
func overlayTextUTF16(text string) (u []uint16, fallback bool) {
	if strings.IndexByte(text, 0) >= 0 {
		return []uint16{'?', 0}, true
	}
	return append(utf16.Encode([]rune(text)), 0), false
}

// Glyph modes of Indicator for the states without a spinner: a calm filled dot (idle) and a muted
// slashed ring (disabled).
const (
	IndicatorIdle     = "idle"
	IndicatorDisabled = "disabled"
)

// Indicator is the state icon of one frame: the running spinner / progress ring, or a state glyph.
type Indicator struct {
	Mode          string
	Fraction      float64
	Phase         float64
	Indeterminate bool
}

// layeredPresent is what one repaint hands to UpdateLayeredWindow.
type layeredPresent struct {
	Text       string
	RGB        [3]uint8
	Background string
	Indicator  Indicator
	Dst        [2]int32
	Size       [2]int32
}

// presentFor builds the repaint request for snap without an indicator.
func presentFor(snap status.Snapshot, st model.ResolvedOverlayStyle, x, y int) layeredPresent {
	return presentWith(snap, st, x, y, Indicator{})
}

// presentWith builds the repaint request for snap. Every repaint carries the position and size:
// in the tested environment (Windows runner, CI before/after evidence) a status repaint that passed
// NULL pptDst/psize to UpdateLayeredWindow returned success while the screen kept the previous frame.
// ind is only honoured while a script runs and the style asks for progress.
func presentWith(snap status.Snapshot, st model.ResolvedOverlayStyle, x, y int, ind Indicator) layeredPresent {
	text, rgb := overlayStatus(snap, st)
	bg := st.Background
	running := snap.GlobalActive && snap.RunningScriptName != ""
	switch {
	case !snap.GlobalActive:
		look := st.Disabled()
		if look.TextColor != "" {
			rgb[0], rgb[1], rgb[2] = parseHex(look.TextColor)
		}
		bg = look.Background
	case running:
		look := st.Running()
		if look.TextColor != "" {
			rgb[0], rgb[1], rgb[2] = parseHex(look.TextColor)
		}
		bg = look.Background
	default:
		look := st.Idle()
		if look.TextColor != "" {
			rgb[0], rgb[1], rgb[2] = parseHex(look.TextColor)
		}
		bg = look.Background
	}
	switch {
	case running && st.RunProgress != "":
		ind.Mode = st.RunProgress
	case running:
		ind = Indicator{}
	case !snap.GlobalActive:
		ind = Indicator{Mode: IndicatorDisabled}
	default:
		ind = Indicator{Mode: IndicatorIdle}
	}
	return layeredPresent{Text: text, RGB: rgb, Background: bg, Indicator: ind, Dst: [2]int32{int32(x), int32(y)}, Size: [2]int32{int32(st.Width), int32(st.Height)}}
}
