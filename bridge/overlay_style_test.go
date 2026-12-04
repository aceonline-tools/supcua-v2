package bridge

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yanmad27/supcua-v2/model"
	"github.com/yanmad27/supcua-v2/storage"
)

const validStyle = `{"radius":16,"background":"#112233","text_color":"#ffeedd","background_opacity":0.5,"opacity":0.8,"width":220,"height":48,"x":300,"y":200}`

func TestOverlaySetStyleAppliesPersistsAndEmits(t *testing.T) {
	r := newRig(t)
	res := r.mustCall(t, "overlay.setStyle", validStyle)
	if res["radius"] != 16.0 || res["background"] != "#112233" || res["x"] != 300.0 || res["width"] != 220.0 {
		t.Fatalf("response: %v", res)
	}
	c := r.cfg.Get()
	if c.OverlayStyle.Radius != 16 || c.OverlayStyle.TextColor != "#FFEEDD" || c.OverlayStyle.Opacity != 0.8 ||
		c.OverlayStyle.BackgroundOpacity == nil || *c.OverlayStyle.BackgroundOpacity != 0.5 || c.OverlayPosition.X != 300 || c.OverlayPosition.Y != 200 {
		t.Fatalf("not persisted: %+v %+v", c.OverlayStyle, c.OverlayPosition)
	}
	if r.ov.applied != 1 || r.ov.style.Radius != 16 {
		t.Fatalf("host not applied live: %d %+v", r.ov.applied, r.ov.style)
	}
	if len(r.em.named(EvSettingsChanged)) == 0 {
		t.Fatal("settings.changed not emitted")
	}
	if got := settingsOf(c).OverlayStyle; got.Radius != 16 || got.Opacity != 0.8 || got.X != 300 {
		t.Fatalf("settings DTO: %+v", got)
	}
}

func TestOverlaySetStyleRejectsInvalidAndMissing(t *testing.T) {
	r := newRig(t)
	bad := map[string]string{
		"bad colour":        strings.Replace(validStyle, `"#112233"`, `"blue"`, 1),
		"bad text colour":   strings.Replace(validStyle, `"#ffeedd"`, `"#fff"`, 1),
		"bg opacity > 1":    strings.Replace(validStyle, `"background_opacity":0.5`, `"background_opacity":1.5`, 1),
		"negative opacity":  strings.Replace(validStyle, `"opacity":0.8`, `"opacity":-1`, 1),
		"negative radius":   strings.Replace(validStyle, `"radius":16`, `"radius":-1`, 1),
		"zero width":        strings.Replace(validStyle, `"width":220`, `"width":0`, 1),
		"absurd x":          strings.Replace(validStyle, `"x":300`, `"x":99999999`, 1),
		"unknown field":     strings.Replace(validStyle, `{`, `{"extra":1,`, 1),
		"null field":        strings.Replace(validStyle, `"radius":16`, `"radius":null`, 1),
		"missing field":     strings.Replace(validStyle, `"y":200`, `"z":1`, 1),
		"string for number": strings.Replace(validStyle, `"radius":16`, `"radius":"16"`, 1),
	}
	for name, p := range bad {
		if _, err := r.call(t, "overlay.setStyle", p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if r.ov.applied != 0 || r.cfg.Get().OverlayStyle != (model.OverlayStyle{}) {
		t.Fatal("a rejected request must change nothing")
	}
	_, err := r.call(t, "overlay.setStyle", strings.Replace(validStyle, `"#112233"`, `"blue"`, 1))
	wantCode(t, err, CodeInvalidSetting)
}

func TestOverlaySetStyleClampsToFloorsAndScreen(t *testing.T) {
	r := newRig(t)
	res := r.mustCall(t, "overlay.setStyle", `{"radius":500,"background":"#000000","text_color":"","background_opacity":0,"opacity":0.05,"width":10,"height":10,"x":30000,"y":-30000}`)
	if res["width"] != 80.0 || res["height"] != 24.0 || res["opacity"] != 0.2 || res["radius"] != 12.0 || res["background_opacity"] != 0.0 {
		t.Fatalf("floors not applied: %v", res)
	}
	if res["x"] != 1880.0 || res["y"] != -8.0 {
		t.Fatalf("position not clamped to the screen: %v", res)
	}
	if got := r.cfg.Get().OverlayPosition; got.X != 1880 || got.Y != -8 {
		t.Fatalf("clamped position must be what is persisted: %+v", got)
	}
}

func TestOverlayResetStyle(t *testing.T) {
	r := newRig(t)
	r.mustCall(t, "overlay.setStyle", validStyle)
	res := r.mustCall(t, "overlay.resetStyle", "")
	if res["radius"] != 0.0 || res["background"] != "#404040" || res["width"] != 136.0 || res["height"] != 32.0 || res["x"] != 10.0 || res["y"] != 10.0 || res["background_opacity"] != 1.0 {
		t.Fatalf("reset response: %v", res)
	}
	if c := r.cfg.Get(); c.OverlayStyle != (model.OverlayStyle{}) {
		t.Fatalf("reset must store the zero style: %+v", c.OverlayStyle)
	}
}

func TestOverlaySetStyleRollsBackWhenSaveFails(t *testing.T) {
	r := newRig(t)
	r.per.fail = true
	_, err := r.call(t, "overlay.setStyle", validStyle)
	wantCode(t, err, CodeSaveFailed)
	if r.ov.applied != 2 || r.ov.style != (model.OverlayStyle{}) {
		t.Fatalf("host must be rolled back to the old style: applied=%d %+v", r.ov.applied, r.ov.style)
	}
}

func TestOverlayDragPersistsPositionAndNotifies(t *testing.T) {
	r := newRig(t)
	r.ov.mu.Lock()
	r.ov.state.X, r.ov.state.Y = 640, 360
	r.ov.mu.Unlock()
	before := len(r.em.named(EvSettingsChanged))
	r.b.RefreshOverlay() // what the host calls when a drag ends
	if p := r.cfg.Get().OverlayPosition; p.X != 640 || p.Y != 360 {
		t.Fatalf("drag end must persist X/Y: %+v", p)
	}
	if len(r.em.named(EvSettingsChanged)) != before+1 {
		t.Fatal("frontend not notified of the new X/Y")
	}
	r.b.RefreshOverlay()
	if len(r.em.named(EvSettingsChanged)) != before+1 {
		t.Fatal("an unchanged position must not re-persist or re-emit")
	}
}

func TestOverlayStyleMethodsAreFenced(t *testing.T) {
	for _, n := range []string{"overlay.setStyle", "overlay.resetStyle"} {
		found := false
		for _, m := range mutating {
			found = found || m == n
		}
		if !found {
			t.Errorf("%s missing from the mutating list", n)
		}
	}
}

func TestOverlaySetStyleRenderErrorRollsBackAndDoesNotPersist(t *testing.T) {
	r := newRig(t)
	r.ov.styleErr = errors.New("UpdateLayeredWindow failed")
	_, err := r.call(t, "overlay.setStyle", validStyle)
	wantCode(t, err, CodeInternal)
	if r.cfg.Get().OverlayStyle != (model.OverlayStyle{}) || r.cfg.Get().OverlayPosition.X != 10 {
		t.Fatalf("a render failure must not be persisted: %+v", r.cfg.Get().OverlayStyle)
	}
	if len(r.em.named(EvSettingsChanged)) != 0 {
		t.Fatal("no settings.changed after a failed apply")
	}
}

const stateStyle = `{"radius":0,"background":"#404040","text_color":"","background_opacity":1,"opacity":0.8,"width":136,"height":32,"x":10,"y":10,` +
	`"idle_text":"WAIT","idle_text_color":"#aabbcc","idle_background":"#102030","run_text":"GO","run_text_color":"#00ffff","run_background":"#220044","run_show_name":false,"run_progress":"percent"}`

func TestOverlaySetStylePersistsPerStateOptions(t *testing.T) {
	r := newRig(t)
	res := r.mustCall(t, "overlay.setStyle", stateStyle)
	if res["idle_text"] != "WAIT" || res["run_show_name"] != false || res["run_progress"] != "percent" || res["run_background"] != "#220044" {
		t.Fatalf("response: %v", res)
	}
	s := r.cfg.Get().OverlayStyle
	if s.IdleText == nil || *s.IdleText != "WAIT" || s.IdleTextColor != "#AABBCC" || s.RunText == nil || *s.RunText != "GO" || !s.RunHideName || s.RunProgress != "percent" {
		t.Fatalf("not persisted: %+v", s)
	}
	if got := r.ov.style; got.RunProgress != "percent" || got.IdleBackground != "#102030" {
		t.Fatalf("host not applied: %+v", got)
	}
}

func TestOverlaySetStyleOmittedStateFieldsMeanDefaults(t *testing.T) {
	r := newRig(t)
	res := r.mustCall(t, "overlay.setStyle", validStyle)
	if res["idle_text"] != "IDLE" || res["run_text"] != "RUN" || res["run_show_name"] != true || res["run_progress"] != "" {
		t.Fatalf("defaults: %v", res)
	}
}

func TestOverlaySetStyleRejectsInvalidStateOptions(t *testing.T) {
	r := newRig(t)
	for name, p := range map[string]string{
		"idle colour":     strings.Replace(stateStyle, `"#aabbcc"`, `"red"`, 1),
		"idle background": strings.Replace(stateStyle, `"#102030"`, `"#12"`, 1),
		"run colour":      strings.Replace(stateStyle, `"#00ffff"`, `"cyan"`, 1),
		"run background":  strings.Replace(stateStyle, `"#220044"`, `"#GGGGGG"`, 1),
		"progress mode":   strings.Replace(stateStyle, `"percent"`, `"bar"`, 1),
		"long text":       strings.Replace(stateStyle, `"WAIT"`, `"`+strings.Repeat("x", 25)+`"`, 1),
	} {
		before := r.ov.applied
		var e *Error
		if _, err := r.call(t, "overlay.setStyle", p); !errors.As(err, &e) || e.Code != CodeInvalidSetting {
			t.Errorf("%s: want invalid setting, got %v", name, err)
		}
		if r.ov.applied != before {
			t.Errorf("%s: invalid style reached the host", name)
		}
	}
}

func TestOverlaySetStyleEmptyTextIsPersistedAndReturnedAsEmpty(t *testing.T) {
	r := newRig(t)
	p := strings.Replace(strings.Replace(stateStyle, `"WAIT"`, `""`, 1), `"GO"`, `""`, 1)
	res := r.mustCall(t, "overlay.setStyle", p)
	if res["idle_text"] != "" || res["run_text"] != "" {
		t.Fatalf("empty text must come back empty, got %v/%v", res["idle_text"], res["run_text"])
	}
	b, _ := json.Marshal(r.cfg.Get().OverlayStyle)
	if !strings.Contains(string(b), `"idle_text":""`) || !strings.Contains(string(b), `"run_text":""`) {
		t.Fatalf("empty text must be written to disk: %s", b)
	}
	if r.ov.style.IdleText == nil || *r.ov.style.IdleText != "" || r.ov.style.RunText == nil || *r.ov.style.RunText != "" {
		t.Fatalf("host got %v/%v", r.ov.style.IdleText, r.ov.style.RunText)
	}
}

func TestOverlayResetStyleRestoresDefaultText(t *testing.T) {
	r := newRig(t)
	r.mustCall(t, "overlay.setStyle", strings.Replace(stateStyle, `"WAIT"`, `""`, 1))
	res := r.mustCall(t, "overlay.resetStyle", `{}`)
	if res["idle_text"] != "IDLE" {
		t.Fatalf("reset must restore the default text, got %v", res["idle_text"])
	}
}

func TestConfigServiceCopiesDoNotAliasOverlayText(t *testing.T) {
	cfg, err := NewConfigService(storage.NewConfigStore(filepath.Join(t.TempDir(), "c.json")))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Update(func(c *model.AppConfig) {
		c.OverlayStyle.IdleText, c.OverlayStyle.RunText = model.StrPtr("WAIT"), model.StrPtr("")
	}); err != nil {
		t.Fatal(err)
	}
	got := cfg.Get()
	*got.OverlayStyle.IdleText, *got.OverlayStyle.RunText = "MUTATED", "MUTATED"
	again := cfg.Get().OverlayStyle
	if *again.IdleText != "WAIT" || *again.RunText != "" {
		t.Fatalf("a Get() copy aliases the stored config: %q/%q", *again.IdleText, *again.RunText)
	}
	_ = cfg.Update(func(c *model.AppConfig) { *c.OverlayStyle.IdleText = "X"; c.OverlayStyle.RunText = nil })
	if cfg.Get().OverlayStyle.IdleText == nil || *cfg.Get().OverlayStyle.IdleText != "X" || cfg.Get().OverlayStyle.RunText != nil {
		t.Fatal("update did not persist")
	}
}
