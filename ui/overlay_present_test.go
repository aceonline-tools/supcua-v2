package ui

import (
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/yanmad27/supcua-v2/app"
	"github.com/yanmad27/supcua-v2/app/status"
	"github.com/yanmad27/supcua-v2/executor"
	"github.com/yanmad27/supcua-v2/model"
)

type noInput struct {
	executor.InputSimulatorInterface
}

func (noInput) UnlockAll() {}

// overlaySink mimics the production subscriber in main.go: every published snapshot becomes a
// status-change repaint request (OverlayController.Refresh -> render). Publishes arrive from
// worker goroutines, so access is locked and waits use a condition with a deadline.
type overlaySink struct {
	mu   sync.Mutex
	got  []layeredPresent
	seen chan struct{}
}

func newSink() *overlaySink { return &overlaySink{seen: make(chan struct{}, 64)} }

func (o *overlaySink) subscribe(c *app.Controller, st model.ResolvedOverlayStyle) {
	c.Subscribe(func(snap status.Snapshot) {
		p := presentFor(snap, st, 260, 180)
		o.mu.Lock()
		o.got = append(o.got, p)
		o.mu.Unlock()
		select {
		case o.seen <- struct{}{}:
		default:
		}
	})
}

func (o *overlaySink) find(text string) (layeredPresent, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for i := len(o.got) - 1; i >= 0; i-- {
		if o.got[i].Text == text {
			return o.got[i], true
		}
	}
	return layeredPresent{}, false
}

func (o *overlaySink) waitFor(t *testing.T, text string) layeredPresent {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		if p, ok := o.find(text); ok {
			return p
		}
		select {
		case <-o.seen:
		case <-deadline:
			o.mu.Lock()
			defer o.mu.Unlock()
			t.Fatalf("no repaint with text %q within 5s; got %+v", text, o.got)
		}
	}
}

func TestOverlayFollowsControllerPublish(t *testing.T) {
	for _, tc := range []struct{ name, colour string }{{"status colours", ""}, {"custom colour", "#FF00FF"}} {
		t.Run(tc.name, func(t *testing.T) {
			st := model.OverlayStyle{TextColor: tc.colour}.Resolve()
			c := app.NewController(executor.NewExecutor(noInput{}, nil, 0), nil, nil, nil)
			sink := newSink()
			sink.subscribe(c, st)

			want := func(def [3]uint8) [3]uint8 {
				if tc.colour == "" {
					return def
				}
				r, g, b := parseHex(tc.colour)
				return [3]uint8{r, g, b}
			}
			c.StartScript(model.Script{ID: "s1", Name: "Fixture Probe", Enabled: true})
			sink.waitFor(t, "RUN: fixture_probe") // the empty script ends by itself
			sink.waitFor(t, "IDLE")
			c.ToggleGlobalFromHotkey(c.HotkeyEpoch())
			sink.waitFor(t, "DISABLE")

			for _, w := range []struct {
				text string
				rgb  [3]uint8
			}{{"RUN: fixture_probe", colorGreenActive}, {"IDLE", colorGrayIdle}, {"DISABLE", colorRedInactive}} {
				p, _ := sink.find(w.text)
				if p.RGB != want(w.rgb) {
					t.Errorf("%q colour = %v, want %v", w.text, p.RGB, want(w.rgb))
				}
				if p.Size != [2]int32{int32(st.Width), int32(st.Height)} || p.Dst != [2]int32{260, 180} {
					t.Errorf("repaint %q geometry = dst %v size %v, want the window's own", w.text, p.Dst, p.Size)
				}
			}
		})
	}
}

func TestPresentKeepsAmpersandsInUserText(t *testing.T) {
	st := model.OverlayStyle{IdleText: model.StrPtr("R&D"), RunText: model.StrPtr("A&&B")}.Resolve()
	if p := presentFor(status.Snapshot{GlobalActive: true}, st, 0, 0); p.Text != "R&D" {
		t.Fatalf("idle text %q", p.Text)
	}
	if p := presentFor(status.Snapshot{GlobalActive: true, RunningScriptName: "x_y"}, st, 0, 0); p.Text != "A&&B: x_y" {
		t.Fatalf("running text %q", p.Text)
	}
}

func TestPresentEmptyIdleTextShowsNoTextButAbsentShowsDefault(t *testing.T) {
	load := func(raw string) model.ResolvedOverlayStyle {
		var s model.OverlayStyle
		if err := json.Unmarshal([]byte(raw), &s); err != nil {
			t.Fatal(err)
		}
		return s.Resolve()
	}
	idle := status.Snapshot{GlobalActive: true}
	if p := presentFor(idle, load(`{"idle_text":""}`), 0, 0); p.Text != "" {
		t.Fatalf("empty idle text must render nothing, got %q", p.Text)
	}
	if p := presentFor(idle, load(`{}`), 0, 0); p.Text != "IDLE" {
		t.Fatalf("absent idle text must render the default, got %q", p.Text)
	}
	run := status.Snapshot{GlobalActive: true, RunningScriptName: "x_y"}
	if p := presentFor(run, load(`{"run_text":"","run_hide_name":true}`), 0, 0); p.Text != "" {
		t.Fatalf("empty run text must render nothing, got %q", p.Text)
	}
	if p := presentFor(run, load(`{"run_hide_name":true}`), 0, 0); p.Text != "RUN" {
		t.Fatalf("absent run text must render the default, got %q", p.Text)
	}
}

func TestOverlayTextUTF16EmptyIsValidAndNotAFallback(t *testing.T) {
	if u, fb := overlayTextUTF16(""); fb || len(u) != 1 || u[0] != 0 {
		t.Fatalf("empty text: %v fallback=%v", u, fb)
	}
	if u, fb := overlayTextUTF16("IDLE"); fb || len(u) != 5 {
		t.Fatalf("plain text: %v fallback=%v", u, fb)
	}
	if u, fb := overlayTextUTF16("a\x00b"); !fb || len(u) != 2 || u[0] != '?' {
		t.Fatalf("embedded NUL must fall back to ?: %v fallback=%v", u, fb)
	}
}

func TestPresentEmptyRunTextWithNameShowsOnlyTheName(t *testing.T) {
	st := model.OverlayStyle{RunText: model.StrPtr("")}.Resolve()
	run := status.Snapshot{GlobalActive: true, RunningScriptName: "my_script"}
	if p := presentFor(run, st, 0, 0); p.Text != "my_script" {
		t.Fatalf("empty run text + name must be the bare name, got %q", p.Text)
	}
	st = model.OverlayStyle{}.Resolve()
	if p := presentFor(run, st, 0, 0); p.Text != "RUN: my_script" {
		t.Fatalf("default keeps the separator, got %q", p.Text)
	}
}
