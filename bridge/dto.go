package bridge

import "github.com/yanmad27/supcua-v2/model"

// DTOs mirror frontend/src/api/types.ts (canonical). Every field carries an explicit json tag.

type OverlayDTO struct {
	Enabled   bool `json:"enabled"`
	Visible   bool `json:"visible"`
	Draggable bool `json:"draggable"`
	X         int  `json:"x"`
	Y         int  `json:"y"`
}

// OverlayStyleDTO is the resolved overlay look plus its top-left position in virtual-screen pixels.
// text_color "" means the status colours.
type OverlayStyleDTO struct {
	Radius            int     `json:"radius"`
	Background        string  `json:"background"`
	TextColor         string  `json:"text_color"`
	BackgroundOpacity float64 `json:"background_opacity"`
	Opacity           float64 `json:"opacity"`
	Width             int     `json:"width"`
	Height            int     `json:"height"`
	X                 int     `json:"x"`
	Y                 int     `json:"y"`
	// Per-state look: texts are always resolved ("IDLE"/"RUN" by default); colours "" = default.
	IdleText           string `json:"idle_text"`
	IdleTextColor      string `json:"idle_text_color"`
	IdleBackground     string `json:"idle_background"`
	RunText            string `json:"run_text"`
	RunTextColor       string `json:"run_text_color"`
	RunBackground      string `json:"run_background"`
	DisabledText       string `json:"disabled_text"`
	DisabledTextColor  string `json:"disabled_text_color"`
	DisabledBackground string `json:"disabled_background"`
	RunShowName        bool   `json:"run_show_name"`
	// RunProgress is "", "ring" or "percent".
	RunProgress string `json:"run_progress"`
}

type AutoActiveDTO struct {
	Enabled     bool   `json:"enabled"`
	ProcessName string `json:"process_name"`
}

type StateDTO struct {
	GlobalActive   bool          `json:"global_active"`
	RunningID      string        `json:"running_id"`
	RunningName    string        `json:"running_name"`
	EditorOpen     bool          `json:"editor_open"`
	Overlay        OverlayDTO    `json:"overlay"`
	Theme          string        `json:"theme"`
	AutoActive     AutoActiveDTO `json:"auto_active"`
	MouseLocked    bool          `json:"mouse_locked"`
	KeyboardLocked bool          `json:"keyboard_locked"`
	LastError      *RunErrorDTO  `json:"last_error,omitempty"`
	// HotkeyFailures lists hotkeys that could not be registered with the OS at startup or on
	// reactivation (held by another app or reserved by Windows). Absent when all are registered.
	HotkeyFailures []HotkeyFailure `json:"hotkey_failures,omitempty"`
}

// HotkeyFailure is one hotkey the OS refused. Kind is "script" (ScriptID/Name set) or "app"
// (a fixed hotkey; Field is global_hotkey, overlay_hotkey or capture_hotkey).
type HotkeyFailure struct {
	Kind     string       `json:"kind"`
	ScriptID string       `json:"scriptId,omitempty"`
	Name     string       `json:"name,omitempty"`
	Field    string       `json:"field"`
	Hotkey   model.Hotkey `json:"hotkey"`
	Display  string       `json:"display"`
	Code     string       `json:"code"` // HOTKEY_REGISTER_FAILED, or HOTKEY_CONFLICT with Reason "overlap"
	// Reason is empty for an OS refusal, or FailureReasonOverlap: the binding is registered but one
	// physical gesture also fires Also (a modifier-only chord and an overlapping chord or bare modifier).
	Reason string     `json:"reason,omitempty"`
	Also   *HotkeyRef `json:"also,omitempty"`
}

// FailureReasonOverlap marks an advisory HotkeyFailure for bindings that were already on disk.
const FailureReasonOverlap = "overlap"

// HotkeyRef names the other binding of an overlap: Kind "script" (ScriptID/Name) or "app".
type HotkeyRef struct {
	Kind     string `json:"kind"`
	ScriptID string `json:"scriptId,omitempty"`
	Name     string `json:"name,omitempty"`
	Field    string `json:"field"`
	Display  string `json:"display"`
}

// RunErrorDTO is why the latest run ended when it failed; Code selects the localised message, Detail fills it.
type RunErrorDTO struct {
	Script string `json:"script"`
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

type ScriptSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Group       string `json:"group"`
	RunMode     string `json:"run_mode"`
	HotkeyMode  string `json:"hotkey_mode"`
	HotkeyLabel string `json:"hotkey_label"`
	Enabled     bool   `json:"enabled"`
	Running     bool   `json:"running"`
}

// ScriptRef is what the editor's Script action needs to know about a saved script.
type ScriptRef struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Refs []string `json:"refs"`
}

type GroupDTO struct {
	Name       string `json:"name"`
	Count      int    `json:"count"`
	AllEnabled bool   `json:"all_enabled"`
	Collapsed  bool   `json:"collapsed"`
}

type ScriptList struct {
	Rev     uint64          `json:"rev"`
	Scripts []ScriptSummary `json:"scripts"`
	Groups  []GroupDTO      `json:"groups"`
}

type BootState struct {
	Mode           string   `json:"mode"`
	Version        string   `json:"version"`
	Macs           []string `json:"macs"`
	RuntimeVersion string   `json:"runtimeVersion"`
	Elevated       bool     `json:"elevated"`
}

type SettingsDTO struct {
	Theme                 string            `json:"theme"`
	GlobalHotkey          string            `json:"global_hotkey"`
	CaptureHotkey         string            `json:"capture_hotkey"`
	OverlayHotkey         string            `json:"overlay_hotkey"`
	OverlayEnabled        bool              `json:"overlay_enabled"`
	KeyPressDurationMs    int               `json:"key_press_duration_ms"`
	InterScriptDelayMs    int               `json:"inter_script_delay_ms"`
	ScriptsDir            string            `json:"scripts_dir"`
	AutoActiveEnabled     bool              `json:"auto_active_enabled"`
	AutoActiveProcessName string            `json:"auto_active_process_name"`
	CollapsedGroups       []string          `json:"collapsed_groups"`
	SidebarCollapsed      bool              `json:"sidebar_collapsed"`
	OverlayStyle          OverlayStyleDTO   `json:"overlay_style"`
	Language              string            `json:"language"`
	EditorDefaults        EditorDefaultsDTO `json:"editor_defaults"`
	OSLayoutSwitch        string            `json:"os_layout_switch,omitempty"`
}

type EditorDefaultsDTO struct {
	WaitMs     int `json:"wait_ms"`
	KeyDelayMs int `json:"key_delay_ms"`
	OtherMs    int `json:"other_ms"`
}

type SettingsPatch struct {
	Theme                 *string `json:"theme"`
	GlobalHotkey          *string `json:"global_hotkey"`
	CaptureHotkey         *string `json:"capture_hotkey"`
	OverlayHotkey         *string `json:"overlay_hotkey"`
	OverlayEnabled        *bool   `json:"overlay_enabled"`
	KeyPressDurationMs    *int    `json:"key_press_duration_ms"`
	InterScriptDelayMs    *int    `json:"inter_script_delay_ms"`
	ScriptsDir            *string `json:"scripts_dir"`
	AutoActiveEnabled     *bool   `json:"auto_active_enabled"`
	AutoActiveProcessName *string `json:"auto_active_process_name"`
	Language              *string `json:"language"`
}

type SettingsUpdateResult struct {
	Applied         []string `json:"applied"`
	RestartRequired []string `json:"restartRequired"`
	State           StateDTO `json:"state"`
}

// HotkeyConflict names what a hotkey collides with. Kind is empty for another script, "self" for
// another field of the same script (ScriptID is that script), "app" for a fixed app hotkey
// (ScriptID and Name empty; Field is global_hotkey, overlay_hotkey or capture_hotkey).
type HotkeyConflict struct {
	Kind     string       `json:"kind,omitempty"`
	ScriptID string       `json:"scriptId"`
	Name     string       `json:"name"`
	Field    string       `json:"field"`
	Hotkey   model.Hotkey `json:"hotkey"`
}

type ParamSpec struct {
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Min     *int   `json:"min,omitempty"`
	Max     *int   `json:"max,omitempty"`
	Default any    `json:"default,omitempty"`
}

type ActionSpec struct {
	Type   string      `json:"type"`
	Group  string      `json:"group"`
	Params []ParamSpec `json:"params"`
}

type EditorSession struct {
	SessionID string       `json:"sessionId"`
	Script    model.Script `json:"script"`
	Catalog   []ActionSpec `json:"catalog"`
	Revision  uint64       `json:"revision,omitempty"` // the session's revision at open (editor-window contract §6.1)
	IsNew     bool         `json:"isNew,omitempty"`    // the host created this script for the session (New, not Edit)
	Scripts   []ScriptRef  `json:"scripts"`            // every saved script, for the Script action picker (cycle candidates are excluded client-side from Refs)
	Groups    []string     `json:"groups"`             // existing group names, ordered like the Scripts list
}

// Events are emitted through Emitter with these names (contract §9.2).
const (
	EvState           = "state"
	EvScriptsChanged  = "scripts.changed"
	EvSettingsChanged = "settings.changed"
	EvSaveFailed      = "save.failed"
	EvCaptureHotkey   = "capture.hotkey"
	EvCaptureKey      = "capture.key"
	EvCaptureMouse    = "capture.mouse"
	EvCaptureEnded    = "capture.ended"
	EvUpdateAvailable = "update.available"
	EvUpdateProgress  = "update.progress"
	EvUpdateFailed    = "update.failed"
	EvNavGoto         = "nav.goto"
	EvAppClosing      = "app.closing"
	EvEditorReset     = "editor.reset"
)

type empty struct{}

// Typed event payloads: every event the bridge emits has an explicit, json-tagged type.
type scriptsChangedEvent struct {
	Rev uint64 `json:"rev"`
}

type settingsChangedEvent struct {
	Fields   []string `json:"fields"`
	Language string   `json:"language,omitempty"`
}

type saveFailedEvent struct {
	ScriptID string `json:"scriptId"`
	Name     string `json:"name"`
	Message  string `json:"message"`
}

type navGotoEvent struct {
	Route string `json:"route"`
}

type appClosingEvent struct {
	DeadlineMs int64    `json:"deadline_ms"`
	Roles      []string `json:"roles,omitempty"` // who must acknowledge: "main", plus "editor" while an editor window exists
}

type updateAvailableEvent struct {
	Tag string `json:"tag"`
}

type updateProgressEvent struct {
	Pct int `json:"pct"`
}

type updateFailedEvent struct {
	Message string `json:"message"`
}

type editorResetEvent struct {
	Reason    string `json:"reason"`
	SessionID string `json:"session_id"`
}
