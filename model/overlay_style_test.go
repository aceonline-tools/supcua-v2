package model

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func fp(v float64) *float64 { return &v }

func TestOverlayStyleDefaultsEqualToday(t *testing.T) {
	r := OverlayStyle{}.Resolve()
	if r.Width != 136 || r.Height != 32 || r.Radius != 0 || r.Background != "#404040" || r.TextColor != "" ||
		r.BackgroundOpacity != 1 || r.Opacity != 200.0/255.0 {
		t.Fatalf("defaults drifted from the original overlay: %+v", r)
	}
	if math.Round(r.Opacity*255) != 200 {
		t.Fatalf("overall alpha %v != 200", r.Opacity*255)
	}
	if DefaultConfig().OverlayStyle != (OverlayStyle{}) {
		t.Fatal("DefaultConfig must carry the zero style")
	}
}

func TestOverlayStyleOldConfigLoadsUnchanged(t *testing.T) {
	var c AppConfig
	if err := json.Unmarshal([]byte(`{"overlay_enabled":true,"overlay_position":{"x":5,"y":6}}`), &c); err != nil {
		t.Fatal(err)
	}
	if c.OverlayStyle.Resolve() != (OverlayStyle{}).Resolve() || c.OverlayPosition.X != 5 {
		t.Fatalf("old config changed: %+v", c)
	}
}

func TestOverlayStyleClamping(t *testing.T) {
	cases := []struct {
		name string
		in   OverlayStyle
		chk  func(ResolvedOverlayStyle) bool
	}{
		{"size floors", OverlayStyle{Width: 10, Height: 5}, func(r ResolvedOverlayStyle) bool { return r.Width == 80 && r.Height == 24 }},
		{"size caps", OverlayStyle{Width: 99999, Height: 99999}, func(r ResolvedOverlayStyle) bool { return r.Width == 1024 && r.Height == 256 }},
		{"radius capped to half the short side", OverlayStyle{Radius: 500, Width: 200, Height: 40}, func(r ResolvedOverlayStyle) bool { return r.Radius == 20 }},
		{"negative radius", OverlayStyle{Radius: -3}, func(r ResolvedOverlayStyle) bool { return r.Radius == 0 }},
		{"radius follows clamped size", OverlayStyle{Radius: 100, Width: 10, Height: 10}, func(r ResolvedOverlayStyle) bool { return r.Radius == 12 }},
		{"bad colours fall back", OverlayStyle{Background: "red", TextColor: "#12"}, func(r ResolvedOverlayStyle) bool { return r.Background == "#404040" && r.TextColor == "" }},
		{"colours upper-cased", OverlayStyle{Background: "#abcdef", TextColor: "#00ff7f"}, func(r ResolvedOverlayStyle) bool { return r.Background == "#ABCDEF" && r.TextColor == "#00FF7F" }},
		{"bg opacity may reach 0", OverlayStyle{BackgroundOpacity: fp(0)}, func(r ResolvedOverlayStyle) bool { return r.BackgroundOpacity == 0 }},
		{"bg opacity clamps", OverlayStyle{BackgroundOpacity: fp(7)}, func(r ResolvedOverlayStyle) bool { return r.BackgroundOpacity == 1 }},
		{"overall opacity floor", OverlayStyle{Opacity: 0.01}, func(r ResolvedOverlayStyle) bool { return r.Opacity == 0.2 }},
		{"overall opacity cap", OverlayStyle{Opacity: 3}, func(r ResolvedOverlayStyle) bool { return r.Opacity == 1 }},
		{"NaN opacity never invisible", OverlayStyle{Opacity: math.NaN()}, func(r ResolvedOverlayStyle) bool { return r.Opacity >= 0.2 }},
	}
	for _, c := range cases {
		if r := c.in.Resolve(); !c.chk(r) {
			t.Errorf("%s: got %+v", c.name, r)
		}
	}
}

func TestOverlayStyleNormalizeStoresDefaultsAsZero(t *testing.T) {
	in := OverlayStyle{Width: 136, Height: 32, Background: "#404040", BackgroundOpacity: fp(1), Opacity: 200.0 / 255.0}
	if got := in.Normalize(); got != (OverlayStyle{}) {
		t.Fatalf("defaults not collapsed: %+v", got)
	}
	b, _ := json.Marshal(AppConfig{OverlayStyle: in.Normalize()})
	if !strings.Contains(string(b), `"overlay_style":{}`) {
		t.Fatalf("default style must serialise empty: %s", b)
	}
}

func TestOverlayStyleJSONRoundTrip(t *testing.T) {
	in := OverlayStyle{Radius: 16, Width: 220, Height: 48, Background: "#112233", TextColor: "#FFEEDD", BackgroundOpacity: fp(0), Opacity: 0.8}
	b, err := json.Marshal(AppConfig{OverlayStyle: in})
	if err != nil {
		t.Fatal(err)
	}
	var out AppConfig
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out.OverlayStyle.BackgroundOpacity == nil || *out.OverlayStyle.BackgroundOpacity != 0 {
		t.Fatalf("background opacity 0 lost in round-trip: %s", b)
	}
	got, want := out.OverlayStyle, in
	got.BackgroundOpacity, want.BackgroundOpacity = nil, nil
	if got != want {
		t.Fatalf("round-trip: %+v != %+v", got, want)
	}
}

func TestClampOverlayToMonitors(t *testing.T) {
	single := []Rect{{0, 0, 1920, 1080}}
	if x, y := ClampOverlayToMonitors(5000, 5000, 136, 32, single); x != 1880 || y != 1064 {
		t.Fatalf("far bottom-right: %d,%d", x, y)
	}
	if x, y := ClampOverlayToMonitors(-9999, -9999, 136, 32, single); x != -96 || y != -16 {
		t.Fatalf("far top-left: %d,%d", x, y)
	}
	if x, y := ClampOverlayToMonitors(100, 50, 136, 32, single); x != 100 || y != 50 {
		t.Fatalf("a visible position must not move: %d,%d", x, y)
	}
	if x, y := ClampOverlayToMonitors(7, 8, 136, 32, nil); x != 7 || y != 8 {
		t.Fatal("unknown monitors must not move the overlay")
	}
	// staggered monitors: inside the bounding box (0,0)-(3840,1680) but over the empty gap above the lower-right monitor
	staggered := []Rect{{0, 0, 1920, 1080}, {1920, 600, 3840, 1680}}
	x, y := ClampOverlayToMonitors(2500, 100, 136, 32, staggered)
	if !visibleOn(x, y, 136, 32, staggered) || x != 2500 || y != 584 {
		t.Fatalf("staggered monitors: overlay left in the gap / moved to the wrong monitor: %d,%d", x, y)
	}
	if x, y = ClampOverlayToMonitors(2500, 700, 136, 32, staggered); x != 2500 || y != 700 {
		t.Fatalf("a position on the second monitor must not move: %d,%d", x, y)
	}
}

func visibleOn(x, y, w, h int, ms []Rect) bool {
	for _, m := range ms {
		if overlapLen(x, x+w, m.Left, m.Right) >= min(w, 40) && overlapLen(y, y+h, m.Top, m.Bottom) >= min(h, 16) {
			return true
		}
	}
	return false
}

func TestOverlayStateDefaultsAreTodaysOverlay(t *testing.T) {
	r := OverlayStyle{}.Resolve()
	if r.IdleText != "IDLE" || r.RunText != "RUN" || !r.RunShowName || r.RunProgress != "" {
		t.Fatalf("defaults changed: %+v", r)
	}
	if r.IdleTextColor != "" || r.IdleBackground != "" || r.RunTextColor != "" || r.RunBackground != "" {
		t.Fatalf("per-state colours must default empty: %+v", r)
	}
	if b, _ := json.Marshal(OverlayStyle{}.Normalize()); string(b) != "{}" {
		t.Fatalf("a default style must serialise to nothing, got %s", b)
	}
}

func TestOverlayOldConfigLoadsUnchanged(t *testing.T) {
	var c AppConfig
	old := `{"overlay_style":{"radius":8,"width":200,"background":"#102030","text_color":"#ff0000","opacity":0.9}}`
	if err := json.Unmarshal([]byte(old), &c); err != nil {
		t.Fatal(err)
	}
	r := c.OverlayStyle.Resolve()
	if r.Radius != 8 || r.Width != 200 || r.Background != "#102030" || r.TextColor != "#FF0000" || r.Opacity != 0.9 {
		t.Fatalf("existing options changed: %+v", r)
	}
	if r.IdleText != "IDLE" || r.RunText != "RUN" || !r.RunShowName || r.RunProgress != "" {
		t.Fatalf("new options not defaulted: %+v", r)
	}
	if got := c.OverlayStyle.Normalize(); got != c.OverlayStyle.Normalize().Normalize() {
		t.Fatal("normalize is not idempotent")
	}
}

func TestOverlayStateValidationFallsBack(t *testing.T) {
	r := OverlayStyle{IdleTextColor: "red", IdleBackground: "#12", RunTextColor: "#GGGGGG", RunBackground: "", RunProgress: "bar", IdleText: StrPtr("  \x00\n "), RunText: StrPtr(strings.Repeat("é", 40))}.Resolve()
	if r.IdleTextColor != "" || r.IdleBackground != "" || r.RunTextColor != "" || r.RunProgress != "" {
		t.Fatalf("invalid values must fall back: %+v", r)
	}
	if r.IdleText != "" {
		t.Fatalf("a present blank text is no text, got %q", r.IdleText)
	}
	if n := len([]rune(r.RunText)); n != OverlayMaxTextRunes {
		t.Fatalf("text cut to %d runes, got %d", OverlayMaxTextRunes, n)
	}
}

func TestOverlayStateRoundTripAndPrecedence(t *testing.T) {
	in := OverlayStyle{TextColor: "#111111", Background: "#222222", IdleText: StrPtr("WAIT"), IdleTextColor: "#aabbcc", RunText: StrPtr("GO"), RunBackground: "#00ff00", RunHideName: true, RunProgress: OverlayProgressPercent}
	raw, _ := json.Marshal(in.Normalize())
	var back OverlayStyle
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	r := back.Resolve()
	if r.IdleText != "WAIT" || r.RunText != "GO" || r.RunShowName || r.RunProgress != OverlayProgressPercent {
		t.Fatalf("round trip lost values: %+v", r)
	}
	if l := r.Idle(); l.TextColor != "#AABBCC" || l.Background != "#222222" {
		t.Fatalf("idle look: %+v (state colour wins over global, background falls back to global)", l)
	}
	if l := r.Running(); l.TextColor != "#111111" || l.Background != "#00FF00" {
		t.Fatalf("running look: %+v", l)
	}
}

func loadOverlayJSON(t *testing.T, raw string) OverlayStyle {
	t.Helper()
	var s OverlayStyle
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestOverlayTextAbsentKeyIsDefaultAndStaysAbsent(t *testing.T) {
	s := loadOverlayJSON(t, `{"radius":4,"idle_text_color":"#AABBCC"}`)
	if r := s.Resolve(); r.IdleText != "IDLE" || r.RunText != "RUN" {
		t.Fatalf("absent keys must resolve to the defaults, got %q/%q", r.IdleText, r.RunText)
	}
	b, _ := json.Marshal(s.Normalize())
	if strings.Contains(string(b), "idle_text\"") || strings.Contains(string(b), "run_text\"") {
		t.Fatalf("absent keys must stay absent: %s", b)
	}
}

func TestOverlayTextEmptyStringIsKeptAndPersisted(t *testing.T) {
	s := loadOverlayJSON(t, `{"idle_text":"","run_text":""}`)
	if r := s.Resolve(); r.IdleText != "" || r.RunText != "" {
		t.Fatalf("explicit empty must resolve to no text, got %q/%q", r.IdleText, r.RunText)
	}
	b, _ := json.Marshal(s.Normalize())
	if !strings.Contains(string(b), `"idle_text":""`) || !strings.Contains(string(b), `"run_text":""`) {
		t.Fatalf("explicit empty must be written: %s", b)
	}
	back := loadOverlayJSON(t, string(b)).Resolve()
	if back.IdleText != "" || back.RunText != "" {
		t.Fatalf("empty must survive a save/load round trip, got %q/%q", back.IdleText, back.RunText)
	}
}

func TestOverlayTextCustomAndDefaultValuesRoundTrip(t *testing.T) {
	s := loadOverlayJSON(t, `{"idle_text":"WAIT","run_text":"RUN"}`)
	b, _ := json.Marshal(s.Normalize())
	if !strings.Contains(string(b), `"idle_text":"WAIT"`) || strings.Contains(string(b), "run_text\"") {
		t.Fatalf("custom kept, explicit default folded to absent: %s", b)
	}
	if r := loadOverlayJSON(t, string(b)).Resolve(); r.IdleText != "WAIT" || r.RunText != "RUN" {
		t.Fatalf("got %q/%q", r.IdleText, r.RunText)
	}
}

func TestOverlayTextWhitespaceOnlyCountsAsEmpty(t *testing.T) {
	if r := loadOverlayJSON(t, `{"idle_text":"  \u0000 "}`).Resolve(); r.IdleText != "" {
		t.Fatalf("blank explicit text is empty, got %q", r.IdleText)
	}
}

func TestOverlayDisabledStyleBackCompat(t *testing.T) {
	var old OverlayStyle
	if err := json.Unmarshal([]byte(`{"background":"#101010","idle_text":"WAIT","idle_text_color":"#AABBCC","run_text":"","run_progress":"ring"}`), &old); err != nil {
		t.Fatal(err)
	}
	r := old.Resolve()
	if r.DisabledText != "DISABLE" || r.DisabledTextColor != "" || r.DisabledBackground != "" {
		t.Fatalf("absent disabled fields must default: %+v", r)
	}
	if r.IdleText != "WAIT" || r.IdleTextColor != "#AABBCC" || r.RunText != "" || r.RunProgress != "ring" || r.Background != "#101010" {
		t.Fatalf("idle/running values changed: %+v", r)
	}
	if n := old.Normalize(); n.DisabledText != nil || n.DisabledTextColor != "" || n.DisabledBackground != "" {
		t.Fatalf("defaults must not be persisted: %+v", n)
	}
	d := r.Disabled()
	if d.Text != "DISABLE" || d.TextColor != "" || d.Background != "#101010" {
		t.Fatalf("disabled look falls back to the global style: %+v", d)
	}
}

func TestOverlayDisabledTextEmptyMeansNoText(t *testing.T) {
	var s OverlayStyle
	if err := json.Unmarshal([]byte(`{"disabled_text":"","disabled_text_color":"#cc0000"}`), &s); err != nil {
		t.Fatal(err)
	}
	r := s.Resolve()
	if r.DisabledText != "" || r.DisabledTextColor != "#CC0000" {
		t.Fatalf("%+v", r)
	}
	n := s.Normalize()
	if n.DisabledText == nil || *n.DisabledText != "" {
		t.Fatal("present empty text must persist")
	}
	b, _ := json.Marshal(n)
	if !strings.Contains(string(b), `"disabled_text":""`) {
		t.Fatalf("lost on save: %s", b)
	}
	if c := (OverlayStyle{DisabledText: StrPtr("x" + strings.Repeat("y", 40))}).Resolve(); len([]rune(c.DisabledText)) != OverlayMaxTextRunes {
		t.Fatal("disabled text must be cut to the max length")
	}
}
