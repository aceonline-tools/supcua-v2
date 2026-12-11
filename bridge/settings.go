package bridge

import (
	"errors"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/yanmad27/supcua-v2/locale"
	"github.com/yanmad27/supcua-v2/model"
)

func (b *Bridge) settingsGet() (any, error) {
	return settingsOf(b.d.Config.Get()), nil
}

func settingsOf(c model.AppConfig) SettingsDTO {
	groups := append([]string{}, c.CollapsedGroups...)
	return SettingsDTO{
		Theme: themeOf(c), GlobalHotkey: DisplayHotkey(c.GlobalHotkey), CaptureHotkey: DisplayHotkey(c.CaptureHotkey),
		OverlayHotkey: DisplayHotkey(c.OverlayHotkey), OverlayEnabled: c.OverlayEnabled,
		KeyPressDurationMs: c.KeyPressDurationMs, InterScriptDelayMs: int(c.InterScriptDelay() / time.Millisecond), ScriptsDir: c.ScriptsDir,
		AutoActiveEnabled: c.AutoActiveEnabled, AutoActiveProcessName: c.AutoActiveProcessName,
		CollapsedGroups: groups, SidebarCollapsed: c.SidebarCollapsed,
		OverlayStyle:   overlayStyleOf(c.OverlayStyle, c.OverlayPosition.X, c.OverlayPosition.Y),
		Language:       string(locale.Effective(c.Language)),
		EditorDefaults: EditorDefaultsDTO{WaitMs: c.EditorDefaults.Wait(), KeyDelayMs: c.EditorDefaults.KeyDelay(), OtherMs: c.EditorDefaults.Other()},
		OSLayoutSwitch: osLayoutSwitch(),
	}
}

func (b *Bridge) settingsSetSidebarCollapsed(p struct {
	Collapsed bool `json:"collapsed"`
}) (any, error) {
	if b.d.Config.Get().SidebarCollapsed == p.Collapsed {
		return empty{}, nil
	}
	if err := b.d.Config.Update(func(c *model.AppConfig) { c.SidebarCollapsed = p.Collapsed }); err != nil {
		log.Printf("bridge: persist sidebar state failed: %v", err)
		return nil, newErr(CodeSaveFailed)
	}
	b.emit(EvSettingsChanged, settingsChangedEvent{Fields: []string{"sidebar_collapsed"}})
	return empty{}, nil
}

func (b *Bridge) settingsSetEditorDefaults(p struct {
	WaitMs     *int `json:"wait_ms"`
	KeyDelayMs *int `json:"key_delay_ms"`
	OtherMs    *int `json:"other_ms"`
}) (any, error) {
	if (p.WaitMs != nil && !model.ValidWaitMs(*p.WaitMs)) || (p.KeyDelayMs != nil && !model.ValidKeyDelayMs(*p.KeyDelayMs)) ||
		(p.OtherMs != nil && !model.ValidOtherMs(*p.OtherMs)) || (p.WaitMs == nil && p.KeyDelayMs == nil && p.OtherMs == nil) {
		return nil, badRequest()
	}
	if err := b.d.Config.Update(func(c *model.AppConfig) {
		if p.WaitMs != nil {
			c.EditorDefaults.WaitMs = p.WaitMs
		}
		if p.KeyDelayMs != nil {
			c.EditorDefaults.KeyDelayMs = p.KeyDelayMs
		}
		if p.OtherMs != nil {
			c.EditorDefaults.OtherMs = p.OtherMs
		}
	}); err != nil {
		log.Printf("bridge: persist editor defaults failed: %v", err)
		return nil, newErr(CodeSaveFailed)
	}
	return empty{}, nil
}

// validateScriptsDir accepts only a directory that exists or can be created and is writable.
// It touches nothing outside that directory (a probe file is created inside it and removed).
func validateScriptsDir(dir string) (string, bool) {
	if dir == "" || len(dir) > 1024 || strings.ContainsRune(dir, 0) {
		return "", false
	}
	clean := filepath.Clean(dir)
	if fi, err := os.Stat(clean); err == nil {
		if !fi.IsDir() {
			return "", false
		}
	} else if !os.IsNotExist(err) || os.MkdirAll(clean, 0o755) != nil {
		return "", false
	}
	probe, err := os.CreateTemp(clean, ".write-probe-*")
	if err != nil {
		return "", false
	}
	name := probe.Name()
	probe.Close()
	os.Remove(name)
	return clean, true
}

func validProcessName(name string) bool {
	if len(name) > 260 || strings.ContainsAny(name, "/\\") {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func (b *Bridge) settingsUpdate(p struct {
	Patch SettingsPatch `json:"patch"`
}) (any, error) {
	patch := p.Patch
	cfg := b.d.Config.Get()
	next := cfg

	var immediate, restart []string
	hotkeys := []struct {
		field, kind string
		val         *string
		dst         *model.Hotkey
		old         model.Hotkey
	}{
		{"global_hotkey", HotkeyGlobal, patch.GlobalHotkey, &next.GlobalHotkey, cfg.GlobalHotkey},
		{"overlay_hotkey", HotkeyOverlay, patch.OverlayHotkey, &next.OverlayHotkey, cfg.OverlayHotkey},
		{"capture_hotkey", HotkeyCapture, patch.CaptureHotkey, &next.CaptureHotkey, cfg.CaptureHotkey},
	}

	if patch.Theme != nil {
		switch *patch.Theme {
		case "light", "dark", "system":
		default:
			return nil, invalidSetting("theme")
		}
		if *patch.Theme != themeOf(cfg) {
			next.Theme = *patch.Theme
			immediate = append(immediate, "theme")
		}
	}
	var newLang locale.Locale
	if patch.Language != nil {
		l, ok := locale.Parse(*patch.Language)
		if !ok {
			return nil, invalidSetting("language")
		}
		if string(l) != cfg.Language {
			next.Language = string(l)
			newLang = l
			immediate = append(immediate, "language")
		}
	}
	var rebinds []int
	for i, h := range hotkeys {
		if h.val == nil {
			continue
		}
		hk, perr := parseHotkeyErr(*h.val)
		if perr != nil || (hk.Key != "" && !settingsKeys[hk.Key]) {
			e := invalidSetting(h.field)
			e.Reason = chordReason(perr)
			return nil, e
		}
		*h.dst = hk
		if !b.checker.HotkeysEqual(hk, h.old) {
			rebinds = append(rebinds, i)
		}
	}
	for i := range hotkeys {
		for j := i + 1; j < len(hotkeys); j++ {
			if b.checker.Conflicts(*hotkeys[i].dst, *hotkeys[j].dst) {
				return nil, invalidSetting(hotkeys[j].field)
			}
		}
	}
	for _, i := range rebinds {
		if e := b.scriptHotkeyClash(hotkeys[i].field, *hotkeys[i].dst); e != nil {
			return nil, e
		}
	}
	if patch.KeyPressDurationMs != nil {
		if *patch.KeyPressDurationMs < 1 || *patch.KeyPressDurationMs > 1000 {
			return nil, invalidSetting("key_press_duration_ms")
		}
		if *patch.KeyPressDurationMs != cfg.KeyPressDurationMs {
			next.KeyPressDurationMs = *patch.KeyPressDurationMs
			restart = append(restart, "key_press_duration_ms")
		}
	}
	if patch.InterScriptDelayMs != nil {
		if *patch.InterScriptDelayMs < 0 || *patch.InterScriptDelayMs > model.MaxInterScriptDelayMs {
			return nil, invalidSetting("inter_script_delay_ms")
		}
		if cfg.InterScriptDelay() != time.Duration(*patch.InterScriptDelayMs)*time.Millisecond {
			v := *patch.InterScriptDelayMs
			next.InterScriptDelayMs = &v
			immediate = append(immediate, "inter_script_delay_ms")
		}
	}
	if patch.AutoActiveProcessName != nil {
		name := strings.TrimSpace(*patch.AutoActiveProcessName)
		if !validProcessName(name) {
			return nil, invalidSetting("auto_active_process_name")
		}
		next.AutoActiveProcessName = name
	}
	if patch.ScriptsDir != nil {
		clean, ok := validateScriptsDir(*patch.ScriptsDir)
		if !ok {
			return nil, invalidSetting("scripts_dir")
		}
		if clean != filepath.Clean(cfg.ScriptsDir) {
			next.ScriptsDir = clean
			restart = append(restart, "scripts_dir")
		}
	}
	if patch.OverlayEnabled != nil {
		next.OverlayEnabled = *patch.OverlayEnabled
	}
	if patch.AutoActiveEnabled != nil {
		next.AutoActiveEnabled = *patch.AutoActiveEnabled
	}

	var undo []func()
	restoreFailed := false
	failCode := func(code string) *Error {
		if restoreFailed {
			return newErr(CodeHotkeyRestoreFail)
		}
		return newErr(code)
	}
	rollback := func() {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
	}
	var fixedTx HotkeyTx
	if len(rebinds) > 0 {
		if b.d.Host == nil {
			return nil, newErr(CodeHotkeyRegisterFail)
		}
		if fr, ok := b.d.Host.(FixedReserver); ok {
			news := map[string]model.Hotkey{}
			for _, i := range rebinds {
				news[hotkeys[i].kind] = *hotkeys[i].dst
				immediate = append(immediate, hotkeys[i].field)
			}
			tx, err := fr.ReserveFixed(news)
			if err != nil {
				log.Printf("bridge: rebind failed: %v", err)
				if errors.Is(err, ErrHotkeyBusy) {
					return nil, newErr(CodeBusy)
				}
				return nil, newErr(CodeHotkeyRegisterFail)
			}
			fixedTx = tx
			undo = append(undo, tx.Abort)
		} else {
			for _, i := range rebinds {
				h := hotkeys[i]
				if err := b.d.Host.RebindHotkey(h.kind, *h.dst); err != nil {
					log.Printf("bridge: rebind %s failed: %v", h.kind, err)
					rollback()
					return nil, failCode(CodeHotkeyRegisterFail)
				}
				host, kind, old := b.d.Host, h.kind, h.old
				undo = append(undo, func() {
					if err := host.RebindHotkey(kind, old); err != nil {
						log.Printf("bridge: restoring the %s hotkey failed: %v", kind, err)
						restoreFailed = true
					}
				})
				immediate = append(immediate, h.field)
			}
		}
	}
	if next.OverlayEnabled != cfg.OverlayEnabled {
		if err := b.setOverlayEnabled(next.OverlayEnabled); err != nil {
			rollback()
			return nil, err
		}
		old := cfg.OverlayEnabled
		undo = append(undo, func() { _ = b.setOverlayEnabled(old) })
		immediate = append(immediate, "overlay_enabled")
	}
	immediate = append(immediate, b.applyAutoActive(cfg, next, &undo)...)

	if err := b.d.Config.Update(func(c *model.AppConfig) { *c = withPersisted(*c, next) }); err != nil {
		log.Printf("bridge: persist settings failed: %v", err)
		rollback()
		return nil, failCode(CodeSaveFailed)
	}
	if fixedTx != nil {
		fixedTx.Commit() // persisted: publish the new fixed hotkeys and release the old combos
	}
	b.refreshOverlay(true)
	ev := settingsChangedEvent{Fields: append(append([]string{}, immediate...), restart...)}
	if newLang != "" {
		locale.Set(newLang)
		if b.d.OnLanguageChanged != nil {
			b.d.OnLanguageChanged()
		}
		ev.Language = string(newLang)
	}
	if len(immediate)+len(restart) > 0 {
		b.emit(EvSettingsChanged, ev)
		b.NotifyStateChanged()
	}
	return SettingsUpdateResult{
		Applied: nonNil(immediate), RestartRequired: nonNil(restart), State: b.currentState(),
	}, nil
}

// withPersisted copies the settings fields next owns onto current, keeping fields other
// goroutines changed meanwhile (window bounds, collapsed groups).
func withPersisted(current, next model.AppConfig) model.AppConfig {
	current.Theme = next.Theme
	current.Language = next.Language
	current.GlobalHotkey, current.CaptureHotkey, current.OverlayHotkey = next.GlobalHotkey, next.CaptureHotkey, next.OverlayHotkey
	current.OverlayEnabled = next.OverlayEnabled
	current.KeyPressDurationMs = next.KeyPressDurationMs
	current.InterScriptDelayMs = next.InterScriptDelayMs
	current.ScriptsDir = next.ScriptsDir
	current.AutoActiveEnabled, current.AutoActiveProcessName = next.AutoActiveEnabled, next.AutoActiveProcessName
	return current
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (b *Bridge) setOverlayEnabled(enabled bool) error {
	if b.d.Overlay == nil {
		return nil
	}
	err := b.callUI(func() error { return b.d.Overlay.SetEnabled(enabled) })
	if err != nil {
		if _, ok := err.(*Error); ok {
			return err
		}
		log.Printf("bridge: overlay enable failed: %v", err)
		return newErr(CodeInternal)
	}
	return nil
}

// applyAutoActive pushes auto-active changes (old -> next) to the watcher and returns the changed fields.
func (b *Bridge) applyAutoActive(old, next model.AppConfig, undo *[]func()) []string {
	w := b.d.AutoActive
	if w == nil {
		return nil
	}
	var fields []string
	if next.AutoActiveProcessName != old.AutoActiveProcessName {
		w.SetProcessName(next.AutoActiveProcessName)
		prev := old.AutoActiveProcessName
		*undo = append(*undo, func() { w.SetProcessName(prev) })
		fields = append(fields, "auto_active_process_name")
	}
	if next.AutoActiveEnabled != old.AutoActiveEnabled {
		if next.AutoActiveEnabled {
			w.Start()
			*undo = append(*undo, w.Stop)
		} else {
			w.Stop()
			*undo = append(*undo, w.Start)
		}
		fields = append(fields, "auto_active_enabled")
	}
	return fields
}

func (b *Bridge) overlaySet(p struct {
	Enabled   *bool `json:"enabled"`
	Visible   *bool `json:"visible"`
	Draggable *bool `json:"draggable"`
}) (any, error) {
	if b.d.Overlay == nil {
		return nil, newErr(CodeInternal)
	}
	if p.Enabled != nil {
		b.refreshOverlay(true)
		was := b.overlayState().Enabled
		if err := b.setOverlayEnabled(*p.Enabled); err != nil {
			return nil, err
		}
		if err := b.d.Config.Update(func(c *model.AppConfig) { c.OverlayEnabled = *p.Enabled }); err != nil {
			log.Printf("bridge: persist overlay_enabled failed: %v", err)
			if rerr := b.setOverlayEnabled(was); rerr != nil {
				log.Printf("bridge: overlay rollback failed: %v", rerr)
			}
			b.refreshOverlay(true)
			return nil, newErr(CodeSaveFailed)
		}
	}
	if p.Visible != nil || p.Draggable != nil {
		err := b.callUI(func() error {
			if p.Visible != nil {
				b.d.Overlay.SetVisible(*p.Visible)
			}
			if p.Draggable != nil {
				b.d.Overlay.SetDraggable(*p.Draggable)
			}
			return nil
		})
		if err != nil {
			b.refreshOverlay(true)
			return nil, err
		}
	}
	b.refreshOverlay(true)
	b.NotifyStateChanged()
	return b.overlayState(), nil
}

func (b *Bridge) autoActiveSet(p struct {
	Enabled     *bool   `json:"enabled"`
	ProcessName *string `json:"processName"`
}) (any, error) {
	cfg := b.d.Config.Get()
	next := cfg
	if p.ProcessName != nil {
		name := strings.TrimSpace(*p.ProcessName)
		if !validProcessName(name) {
			return nil, invalidSetting("auto_active_process_name")
		}
		next.AutoActiveProcessName = name
	}
	if p.Enabled != nil {
		next.AutoActiveEnabled = *p.Enabled
	}
	var undo []func()
	fields := b.applyAutoActive(cfg, next, &undo)
	if err := b.d.Config.Update(func(c *model.AppConfig) {
		c.AutoActiveEnabled, c.AutoActiveProcessName = next.AutoActiveEnabled, next.AutoActiveProcessName
	}); err != nil {
		log.Printf("bridge: persist auto-active failed: %v", err)
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
		return nil, newErr(CodeSaveFailed)
	}
	if len(fields) > 0 {
		b.emit(EvSettingsChanged, settingsChangedEvent{Fields: fields})
		b.NotifyStateChanged()
	}
	return struct {
		Enabled     bool   `json:"enabled"`
		ProcessName string `json:"processName"`
	}{next.AutoActiveEnabled, next.AutoActiveProcessName}, nil
}

func overlayStyleOf(s model.OverlayStyle, x, y int) OverlayStyleDTO {
	r := s.Resolve()
	return OverlayStyleDTO{
		Radius: r.Radius, Background: r.Background, TextColor: r.TextColor, BackgroundOpacity: r.BackgroundOpacity,
		Opacity: r.Opacity, Width: r.Width, Height: r.Height, X: x, Y: y,
		IdleText: r.IdleText, IdleTextColor: r.IdleTextColor, IdleBackground: r.IdleBackground,
		RunText: r.RunText, RunTextColor: r.RunTextColor, RunBackground: r.RunBackground,
		DisabledText: r.DisabledText, DisabledTextColor: r.DisabledTextColor, DisabledBackground: r.DisabledBackground,
		RunShowName: r.RunShowName, RunProgress: r.RunProgress,
	}
}

type overlayStyleParams struct {
	Radius             int     `json:"radius"`
	Background         string  `json:"background"`
	TextColor          string  `json:"text_color"`
	BackgroundOpacity  float64 `json:"background_opacity"`
	Opacity            float64 `json:"opacity"`
	Width              int     `json:"width"`
	Height             int     `json:"height"`
	X                  int     `json:"x"`
	Y                  int     `json:"y"`
	IdleText           *string `json:"idle_text"`
	IdleTextColor      string  `json:"idle_text_color"`
	IdleBackground     string  `json:"idle_background"`
	RunText            *string `json:"run_text"`
	RunTextColor       string  `json:"run_text_color"`
	RunBackground      string  `json:"run_background"`
	DisabledText       *string `json:"disabled_text"`
	DisabledTextColor  string  `json:"disabled_text_color"`
	DisabledBackground string  `json:"disabled_background"`
	RunShowName        *bool   `json:"run_show_name"`
	RunProgress        string  `json:"run_progress"`
}

// overlaySetStyle validates (malformed or absurd values are rejected; in-range values are clamped to
// the floors in model.OverlayStyle.Resolve), applies live, persists, and returns the effective style.
func (b *Bridge) overlaySetStyle(p overlayStyleParams) (any, error) {
	switch {
	case !model.ValidHexColor(p.Background):
		return nil, invalidSetting("overlay_background")
	case p.TextColor != "" && !model.ValidHexColor(p.TextColor):
		return nil, invalidSetting("overlay_text_color")
	case math.IsNaN(p.BackgroundOpacity) || p.BackgroundOpacity < 0 || p.BackgroundOpacity > 1:
		return nil, invalidSetting("overlay_background_opacity")
	case math.IsNaN(p.Opacity) || p.Opacity < 0 || p.Opacity > 1:
		return nil, invalidSetting("overlay_opacity")
	case p.Radius < 0 || p.Radius > 4096:
		return nil, invalidSetting("overlay_radius")
	case p.Width < 1 || p.Width > 4096:
		return nil, invalidSetting("overlay_width")
	case p.Height < 1 || p.Height > 4096:
		return nil, invalidSetting("overlay_height")
	case p.X < -32768 || p.X > 32767:
		return nil, invalidSetting("overlay_x")
	case p.Y < -32768 || p.Y > 32767:
		return nil, invalidSetting("overlay_y")
	case p.IdleTextColor != "" && !model.ValidHexColor(p.IdleTextColor):
		return nil, invalidSetting("overlay_idle_text_color")
	case p.IdleBackground != "" && !model.ValidHexColor(p.IdleBackground):
		return nil, invalidSetting("overlay_idle_background")
	case p.RunTextColor != "" && !model.ValidHexColor(p.RunTextColor):
		return nil, invalidSetting("overlay_run_text_color")
	case p.RunBackground != "" && !model.ValidHexColor(p.RunBackground):
		return nil, invalidSetting("overlay_run_background")
	case p.DisabledTextColor != "" && !model.ValidHexColor(p.DisabledTextColor):
		return nil, invalidSetting("overlay_disabled_text_color")
	case p.DisabledBackground != "" && !model.ValidHexColor(p.DisabledBackground):
		return nil, invalidSetting("overlay_disabled_background")
	case runeCount(p.DisabledText) > model.OverlayMaxTextRunes:
		return nil, invalidSetting("overlay_disabled_text")
	case p.RunProgress != model.OverlayProgressOff && p.RunProgress != model.OverlayProgressRing && p.RunProgress != model.OverlayProgressPercent:
		return nil, invalidSetting("overlay_run_progress")
	case runeCount(p.IdleText) > model.OverlayMaxTextRunes:
		return nil, invalidSetting("overlay_idle_text")
	case runeCount(p.RunText) > model.OverlayMaxTextRunes:
		return nil, invalidSetting("overlay_run_text")
	}
	bgOpacity := p.BackgroundOpacity
	return b.applyOverlayStyle(model.OverlayStyle{
		Radius: p.Radius, Width: p.Width, Height: p.Height, Background: p.Background, TextColor: p.TextColor,
		BackgroundOpacity: &bgOpacity, Opacity: p.Opacity,
		IdleText: p.IdleText, IdleTextColor: p.IdleTextColor, IdleBackground: p.IdleBackground,
		RunText: p.RunText, RunTextColor: p.RunTextColor, RunBackground: p.RunBackground,
		DisabledText: p.DisabledText, DisabledTextColor: p.DisabledTextColor, DisabledBackground: p.DisabledBackground,
		RunHideName: p.RunShowName != nil && !*p.RunShowName, RunProgress: p.RunProgress,
	}, p.X, p.Y)
}

func runeCount(p *string) int {
	if p == nil {
		return 0
	}
	return utf8.RuneCountInString(*p)
}

func (b *Bridge) overlayResetStyle() (any, error) {
	pos := model.DefaultConfig().OverlayPosition
	return b.applyOverlayStyle(model.OverlayStyle{}, pos.X, pos.Y)
}

func (b *Bridge) applyOverlayStyle(style model.OverlayStyle, x, y int) (any, error) {
	if b.d.Overlay == nil {
		return nil, newErr(CodeInternal)
	}
	style = style.Normalize()
	old := b.d.Config.Get()
	var cx, cy int
	err := b.callUI(func() error {
		var e error
		cx, cy, e = b.d.Overlay.ApplyStyle(style, x, y)
		return e
	})
	if err != nil {
		if _, ok := err.(*Error); !ok {
			log.Printf("bridge: overlay apply style failed: %v", err)
			err = newErr(CodeInternal)
		}
		return nil, err
	}
	if err := b.d.Config.Update(func(c *model.AppConfig) {
		c.OverlayStyle = style
		c.OverlayPosition.X, c.OverlayPosition.Y = cx, cy
	}); err != nil {
		log.Printf("bridge: persist overlay style failed: %v", err)
		if rerr := b.callUI(func() error {
			_, _, e := b.d.Overlay.ApplyStyle(old.OverlayStyle, old.OverlayPosition.X, old.OverlayPosition.Y)
			return e
		}); rerr != nil {
			log.Printf("bridge: overlay style rollback failed: %v", rerr)
		}
		return nil, newErr(CodeSaveFailed)
	}
	b.refreshOverlay(true)
	b.emit(EvSettingsChanged, settingsChangedEvent{Fields: []string{"overlay_style"}})
	return overlayStyleOf(style, cx, cy), nil
}

// persistOverlayPosition stores the overlay's live position after a drag ends (UI thread) and tells
// the frontend. The overlay only reports a position while it exists.
func (b *Bridge) persistOverlayPosition() {
	if b.d.Overlay == nil || b.d.Config == nil {
		return
	}
	st := b.overlayState()
	if !st.Enabled {
		return
	}
	if p := b.d.Config.Get().OverlayPosition; p.X == st.X && p.Y == st.Y {
		return
	}
	if err := b.d.Config.Update(func(c *model.AppConfig) { c.OverlayPosition.X, c.OverlayPosition.Y = st.X, st.Y }); err != nil {
		log.Printf("bridge: persist overlay position failed: %v", err)
		return
	}
	b.emit(EvSettingsChanged, settingsChangedEvent{Fields: []string{"overlay_style"}})
}

// scriptHotkeyClash rejects a fixed hotkey equal to an active script hotkey, whether or not the
// script hotkeys are currently registered.
func (b *Bridge) scriptHotkeyClash(field string, hk model.Hotkey) *Error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, s := range b.scripts {
		for _, f := range activeHotkeyFields(s) {
			if f.hotkey != nil && b.checker.Conflicts(hk, *f.hotkey) {
				e := newErr(CodeHotkeyConflict)
				e.Field = field
				e.Conflicts = []HotkeyConflict{{ScriptID: s.ID, Name: s.Name, Field: f.name, Hotkey: *f.hotkey}}
				return e
			}
		}
	}
	return nil
}
