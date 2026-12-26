package main

import (
	"github.com/yanmad27/supcua-v2/bridge"
	"github.com/yanmad27/supcua-v2/hotkey"
	"github.com/yanmad27/supcua-v2/model"
)

type scriptRunner interface {
	GetRunningScriptID() string
	StartScriptFromHotkey(model.Script, uint64)
	ToggleScriptFromHotkey(model.Script, uint64)
	StopRunningScriptFromHotkey(uint64)
}

type hotkeyRegistrar interface {
	Register(model.Hotkey, hotkey.HotkeyCallback) (int, error)
}

// scriptHotkeySet is the script side of the hotkey router: it owns the startup/shutdown phases
// and "is the app active" and hands the router the wanted script list. Callers may be the UI
// thread, hotkey callbacks or executor goroutines; every transition runs under the router's mutex,
// and isActive is read inside it so the final registrations always reflect the latest state.
type scriptHotkeySet struct {
	r        *hotkeyRouter
	isActive func() bool
	pending  bool // startup deferred: record state, register nothing until Start
	touched  bool // SetScripts was called (the list is newer than any startup snapshot)
}

func newScriptHotkeySet(isActive func() bool, r *hotkeyRouter) *scriptHotkeySet {
	return &scriptHotkeySet{r: r, isActive: isActive}
}

func (s *scriptHotkeySet) liveLocked() bool { return !s.pending && s.isActive() }

// Reconcile aligns registrations with the current global active state.
func (s *scriptHotkeySet) Reconcile() {
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	live := s.liveLocked()
	s.r.mutateLocked(func(st *state) { st.scriptsLive = live }, false)
}

// Count is the number of currently registered script hotkeys.
func (s *scriptHotkeySet) Count() int { return s.r.countOwners("script") }

// SetScripts replaces the script list (bridge.HotkeySet).
func (s *scriptHotkeySet) SetScripts(scripts []model.Script) {
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	list := append([]model.Script(nil), scripts...)
	s.touched = true
	live := s.liveLocked()
	s.r.mutateLocked(func(st *state) { st.scripts, st.scriptsLive = list, live }, true)
}

// Reserve starts a save's hotkey transaction for the script list about to be persisted
// (bridge.HotkeyReserver).
func (s *scriptHotkeySet) Reserve(next []model.Script) (bridge.HotkeyTx, error) {
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	list := append([]model.Script(nil), next...)
	live := s.liveLocked()
	return s.r.reserveLocked(func(st *state) { st.scripts, st.scriptsLive = list, live })
}

// Defer postpones every registration until Start, so construction on the UI thread never waits
// on the hotkey listener.
func (s *scriptHotkeySet) Defer() {
	s.r.mu.Lock()
	s.pending = true
	s.r.mu.Unlock()
}

// Start ends the deferred phase and registers for the latest state. load supplies the startup
// script list and is only used when no SetScripts has already provided a newer one; it runs
// outside the lock and may touch the filesystem.
func (s *scriptHotkeySet) Start(load func() []model.Script) {
	var loaded []model.Script
	s.r.mu.Lock()
	need := !s.touched
	s.r.mu.Unlock()
	if need && load != nil {
		loaded = load()
	}
	s.r.mu.Lock()
	defer s.r.mu.Unlock()
	s.pending = false
	live := s.liveLocked()
	useLoaded := !s.touched
	s.r.mutateLocked(func(st *state) {
		if useLoaded {
			st.scripts = append([]model.Script(nil), loaded...)
		}
		st.scriptsLive = live
	}, useLoaded)
}

// Stop forbids further registration and release (shutdown).
func (s *scriptHotkeySet) Stop() {
	s.r.mu.Lock()
	s.r.frozen = true
	s.r.mu.Unlock()
}

type previewBinder interface {
	SetPreview(int, hotkey.Preview) bool
}

type stopPreviewer interface {
	BeginStopPreview(scriptID string, epoch uint64) uint64
	CancelPreview(token uint64)
}
