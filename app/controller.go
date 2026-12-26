package app

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/yanmad27/supcua-v2/app/status"
	"github.com/yanmad27/supcua-v2/executor"
	"github.com/yanmad27/supcua-v2/hotkey"
	"github.com/yanmad27/supcua-v2/latency"
	"github.com/yanmad27/supcua-v2/model"
	"github.com/yanmad27/supcua-v2/storage"
)

// StatusChangeCallback is called when global or script status changes.
type StatusChangeCallback func()

// Controller coordinates the app's global state, executor, and hotkey manager.
type Controller struct {
	stateMutex          sync.RWMutex
	globalActive        bool
	manualOffSaveMu     sync.Mutex
	persistManualOff    func(bool) error
	manualOff           bool // the user turned global active off; auto-active may not turn it back on until the user does
	editDialogOpen      bool
	hotkeyRecording     int    // active Settings hotkey recordings; > 0 blocks every hotkey action
	hotkeyEpoch         uint64 // bumped by every SetHotkeyRecording(true)
	hotkeyActionMu      sync.Mutex
	runningScriptID     string
	runningScriptName   string
	cancelRunningScript context.CancelFunc
	lastErr             status.Snapshot // only the LastError* fields are used
	// stopping is set once the running script was cancelled: the slot stays held until dequeueNext
	// (dequeueDelay), but Snapshot already reports no running script so the overlay does not lag.
	stopping bool
	// holding is set while the finished run holds the slot for the inter-script pause. A script in
	// that pause is not running: a toggle press queues it instead of stopping it.
	holding bool

	preview         *overlayPreview
	previewSeq      uint64
	previewNotifier func()
	scriptQueue     []model.Script

	scriptExecutor *executor.Executor
	hotkeyManager  *hotkey.Manager
	scriptStore    *storage.ScriptStore
	configStore    *storage.ConfigStore

	hub status.Hub

	// interScriptDelay reports the pause held after a script finishes; read when it finishes.
	interScriptDelay func() time.Duration
	// scriptSource supplies the current scripts; run_script targets are resolved from a snapshot taken when a run starts.
	scriptSource func() []model.Script
	// holdWake wakes the hold of the current run early when the user stops it (buffered, one token).
	holdWake chan struct{}

	// queuedGuards holds the modifier wait of hotkey-triggered scripts that sit in the queue (by ID).
	queuedGuards map[string]launchGuard
	// modifierWait tunes the pre-run wait for the trigger's modifiers (zero = production defaults).
	modifierWait executor.ModifierWait

	// OnStatusChange is kept as an adapter for existing callers; new code subscribes via Subscribe.
	OnStatusChange StatusChangeCallback
}

// launchGuard is the pre-run check of a hotkey-triggered run: the hotkey epoch the trigger was
// stamped with, the modifiers to wait out (modifier-only hotkeys, which fire on release) and the
// modifiers to neutralise at injection (modifier+key combos, which start on the key-down with
// their modifiers still held). Zero masks mean no wait / no neutralising.
type launchGuard struct {
	mask    executor.ModMask
	neutral executor.ModMask
	epoch   uint64
}

func (g launchGuard) hotkey() bool { return g.mask != 0 || g.neutral != 0 }

// NewController creates a Controller with all dependencies.
func NewController(
	scriptExecutor *executor.Executor,
	hotkeyManager *hotkey.Manager,
	scriptStore *storage.ScriptStore,
	configStore *storage.ConfigStore,
) *Controller {
	return &Controller{
		scriptExecutor: scriptExecutor,
		hotkeyManager:  hotkeyManager,
		scriptStore:    scriptStore,
		configStore:    configStore,
		globalActive:   true,
	}
}

// IsGlobalActive returns the current global active status.
func (appController *Controller) IsGlobalActive() bool {
	appController.stateMutex.RLock()
	defer appController.stateMutex.RUnlock()
	return appController.globalActive
}

// ToggleGlobalStatus flips the global active state.
// When going inactive, cancels any running script.
func (appController *Controller) ToggleGlobalStatus() {
	appController.stateMutex.Lock()
	appController.globalActive = !appController.globalActive
	manualChanged := appController.setManualOffLocked(!appController.globalActive)
	nowActive := appController.globalActive
	appController.stateMutex.Unlock()
	latency.Mark(latency.State)

	if !nowActive {
		appController.StopRunningScript()
	}

	appController.notify()
	if manualChanged {
		appController.saveManualOff()
	}
}

// RestoreManualOff applies the persisted override at startup, before any hotkey, UI or watcher can
// act: an override set starts global active off. persist stores later changes of the override.
func (appController *Controller) RestoreManualOff(manualOff bool, persist func(bool) error) {
	appController.stateMutex.Lock()
	appController.persistManualOff = persist
	appController.manualOff = manualOff
	if manualOff {
		appController.globalActive = false
	}
	appController.stateMutex.Unlock()
}

// setManualOffLocked records the override and reports whether it changed. stateMutex held.
func (appController *Controller) setManualOffLocked(v bool) bool {
	if appController.manualOff == v {
		return false
	}
	appController.manualOff = v
	return true
}

// saveManualOff persists the latest override; a failure is logged and never changes behaviour.
func (appController *Controller) saveManualOff() {
	appController.manualOffSaveMu.Lock()
	defer appController.manualOffSaveMu.Unlock()
	appController.stateMutex.RLock()
	v, persist := appController.manualOff, appController.persistManualOff
	appController.stateMutex.RUnlock()
	if persist == nil {
		return
	}
	if err := persist(v); err != nil {
		log.Printf("persist manual-off override: %v", err)
	}
}

// SetGlobalActive is the user's explicit set (UI); going inactive cancels any running script.
// Off records the manual override that SetGlobalActiveAuto respects, on clears it.
func (appController *Controller) SetGlobalActive(active bool) {
	appController.setGlobalActive(active, true)
}

// SetGlobalActiveAuto is auto-active's set. It never records or clears the manual override, and
// turning on is ignored while the user's manual off stands. Reports whether the state changed.
func (appController *Controller) SetGlobalActiveAuto(active bool) bool {
	return appController.setGlobalActive(active, false)
}

func (appController *Controller) setGlobalActive(active, manual bool) bool {
	appController.stateMutex.Lock()
	manualChanged := false
	if manual {
		manualChanged = appController.setManualOffLocked(!active)
	} else if active && appController.manualOff {
		appController.stateMutex.Unlock()
		return false
	}
	changed := appController.globalActive != active
	appController.globalActive = active
	appController.stateMutex.Unlock()
	if !changed {
		if manualChanged {
			appController.saveManualOff()
		}
		return false
	}
	if !manual {
		latency.Mark(latency.State)
	}
	if !active {
		appController.StopRunningScript()
	}
	appController.notify()
	if manualChanged {
		appController.saveManualOff()
	}
	return true
}

// Snapshot returns the current status.
func (appController *Controller) Snapshot() status.Snapshot {
	appController.stateMutex.RLock()
	defer appController.stateMutex.RUnlock()
	return appController.snapshotLocked()
}

func (appController *Controller) snapshotLocked() status.Snapshot {
	snap := status.Snapshot{
		GlobalActive:      appController.globalActive,
		RunningScriptID:   appController.runningScriptID,
		RunningScriptName: appController.runningScriptName,
		EditDialogOpen:    appController.editDialogOpen,
		QueueLength:       len(appController.scriptQueue),
		LastErrorScript:   appController.lastErr.LastErrorScript,
		LastErrorCode:     appController.lastErr.LastErrorCode,
		LastErrorDetail:   appController.lastErr.LastErrorDetail,
	}
	if appController.stopping {
		snap.RunningScriptID, snap.RunningScriptName = "", ""
	}
	return snap
}

// OverlayProgress returns the executor's progress counters (nil-safe to read).
func (appController *Controller) OverlayProgress() *executor.Progress {
	if appController.scriptExecutor == nil {
		return nil
	}
	return appController.scriptExecutor.Progress()
}

// SetProgress swaps the executor's progress counters (nil = no instrumentation). Call only while no
// script runs (self-test measurement).
func (appController *Controller) SetProgress(p *executor.Progress) {
	appController.scriptExecutor.SetProgress(p)
}

// Subscribe registers a status subscriber; the latest snapshot is replayed. fn must not block.
func (appController *Controller) Subscribe(fn func(status.Snapshot)) {
	appController.hub.Subscribe(fn)
}

// publish sends the current snapshot to the hub. Must be called without stateMutex held.
func (appController *Controller) publish() {
	appController.hub.PublishFunc(appController.Snapshot)
}

// notify publishes to the hub and invokes the legacy OnStatusChange callback.
func (appController *Controller) notify() {
	appController.publish()
	if appController.OnStatusChange != nil {
		appController.OnStatusChange()
	}
}

// CanStartScript returns true if the script is allowed to run right now.
func (appController *Controller) CanStartScript(script model.Script) bool {
	appController.stateMutex.RLock()
	defer appController.stateMutex.RUnlock()
	return appController.globalActive && !appController.editDialogOpen && appController.hotkeyRecording == 0 && script.Enabled && appController.runningScriptID == ""
}

// SetEditDialogOpen blocks or unblocks script execution while an edit dialog is open.
// It also stops any running script when the dialog opens.
func (appController *Controller) SetEditDialogOpen(open bool) {
	appController.stateMutex.Lock()
	appController.editDialogOpen = open
	resumed := !open && appController.drainQueueLocked()
	appController.stateMutex.Unlock()
	if open {
		appController.StopRunningScript()
	}
	if resumed {
		appController.notify()
	}
	appController.publish()
}

// SetHotkeyRecording marks a Settings hotkey recording as started or ended; calls nest, so the
// end of an older recording never clears the gate of a newer one. While any recording is active
// no hotkey action runs: script start and queue launch are refused under stateMutex, the global
// toggle via ToggleGlobalFromHotkey, and other actions via RunHotkeyAction. Starting returns only
// after an action already inside RunHotkeyAction has finished. A running script is not stopped.
func (appController *Controller) SetHotkeyRecording(on bool) {
	if on {
		appController.hotkeyActionMu.Lock()
		defer appController.hotkeyActionMu.Unlock()
	}
	appController.stateMutex.Lock()
	if on {
		appController.hotkeyRecording++
		appController.hotkeyEpoch++
	} else if appController.hotkeyRecording > 0 {
		appController.hotkeyRecording--
	}
	cleared := appController.clearPreviewLocked()
	resumed := !on && appController.drainQueueLocked()
	appController.stateMutex.Unlock()
	appController.previewCleared(cleared)
	if resumed {
		appController.notify()
	}
}

// HotkeyEpoch is stamped on each hotkey event when it is detected (listener thread). An action
// carrying a stamp runs only if no recording is active and none started since the stamp, so input
// detected before or during a recording can never run after it ended.
func (appController *Controller) HotkeyEpoch() uint64 {
	appController.stateMutex.RLock()
	defer appController.stateMutex.RUnlock()
	return appController.hotkeyEpoch
}

// hotkeyAllowedLocked must be called with stateMutex held.
func (appController *Controller) hotkeyAllowedLocked(epoch uint64) bool {
	return appController.hotkeyRecording == 0 && epoch == appController.hotkeyEpoch
}

func (appController *Controller) hotkeyAllowed(epoch uint64) bool {
	appController.stateMutex.RLock()
	defer appController.stateMutex.RUnlock()
	return appController.hotkeyAllowedLocked(epoch)
}

// ToggleGlobalFromHotkey is the global hotkey's action: ToggleGlobalStatus unless a Settings
// recording is active (checked in the same critical section as the flip).
func (appController *Controller) ToggleGlobalFromHotkey(epoch uint64) {
	appController.stateMutex.Lock()
	if !appController.hotkeyAllowedLocked(epoch) {
		appController.stateMutex.Unlock()
		return
	}
	appController.globalActive = !appController.globalActive
	manualChanged := appController.setManualOffLocked(!appController.globalActive)
	nowActive := appController.globalActive
	appController.stateMutex.Unlock()
	latency.Mark(latency.State)
	if !nowActive {
		appController.StopRunningScript()
	}
	appController.notify()
	if manualChanged {
		appController.saveManualOff()
	}
}

// RunHotkeyAction runs action unless a Settings recording is active, and reports whether it ran.
// action must be short and must not start a recording (SetHotkeyRecording(true) waits for it).
func (appController *Controller) RunHotkeyAction(epoch uint64, action func()) bool {
	appController.hotkeyActionMu.Lock()
	defer appController.hotkeyActionMu.Unlock()
	if !appController.hotkeyAllowed(epoch) {
		return false
	}
	action()
	return true
}

// GetRunningScriptID returns the ID of the currently running script, or empty.
func (appController *Controller) GetRunningScriptID() string {
	appController.stateMutex.RLock()
	defer appController.stateMutex.RUnlock()
	return appController.runningScriptID
}

// GetRunningScriptName returns the camelCase name of the currently running script, or empty.
func (appController *Controller) GetRunningScriptName() string {
	appController.stateMutex.RLock()
	defer appController.stateMutex.RUnlock()
	return appController.runningScriptName
}

// toSnakeCase converts a string to snake_case.
func toSnakeCase(s string) string {
	words := strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for i, w := range words {
		words[i] = strings.ToLower(w)
	}
	return strings.Join(words, "_")
}

// SetRunningScriptID marks a script as currently running.
func (appController *Controller) SetRunningScriptID(scriptID string) {
	appController.stateMutex.Lock()
	defer appController.stateMutex.Unlock()
	appController.runningScriptID = scriptID
}

// ClearRunningScript marks no script as running.
func (appController *Controller) ClearRunningScript() {
	appController.stateMutex.Lock()
	defer appController.stateMutex.Unlock()
	appController.runningScriptID = ""
	appController.runningScriptName = ""
	appController.cancelRunningScript = nil
	appController.stopping = false
	appController.holding = false
}

// GetQueueLength returns the number of scripts waiting in the queue.
func (appController *Controller) GetQueueLength() int {
	appController.stateMutex.RLock()
	defer appController.stateMutex.RUnlock()
	return len(appController.scriptQueue)
}

// launchLocked starts a script immediately. Must be called with stateMutex held.
func (appController *Controller) launchLocked(script model.Script, guard launchGuard) {
	ctx, cancel := context.WithCancel(context.Background())
	appController.runningScriptID = script.ID
	appController.runningScriptName = toSnakeCase(script.Name)
	appController.cancelRunningScript = cancel
	appController.stopping = false
	appController.lastErr = status.Snapshot{}
	wake := make(chan struct{}, 1)
	appController.holdWake = wake
	source := appController.scriptSource
	go func() {
		defer appController.dequeueNext(wake)
		resolve := snapshotResolver(source)
		if err := appController.waitTriggerModifiers(ctx, script, guard, source); err != nil {
			if ctx.Err() == nil && !errors.Is(err, context.Canceled) {
				appController.reportRunError(script.Name, err)
			}
			return
		}
		if err := appController.scriptExecutor.ExecuteNeutralized(ctx, script, resolve, guard.neutral); err != nil && ctx.Err() == nil && !errors.Is(err, context.Canceled) {
			log.Printf("script run failed: id=%s name=%s: %v", script.ID, script.Name, err)
			appController.reportRunError(script.Name, err)
		}
	}()
}

// waitTriggerModifiers gates a hotkey-triggered run before the executor starts. A modifier-only
// hotkey's run waits until its modifiers are physically up (so no lock_keyboard hook or injected
// input starts under them); a combo's run does not wait, it is neutralised at injection instead.
// Both end on stop, a Settings recording, global off and the script being disabled or deleted,
// checked at least once here (a queued run is stale by the time it launches). It runs on the run
// goroutine, never on the listener or UI thread.
func (appController *Controller) waitTriggerModifiers(ctx context.Context, script model.Script, guard launchGuard, source func() []model.Script) error {
	if !guard.hotkey() {
		return nil
	}
	wait := appController.modifierWait
	wait.Cancelled = func() bool {
		if !appController.hotkeyAllowed(guard.epoch) {
			return true
		}
		if source == nil {
			return false
		}
		for _, s := range source() {
			if s.ID == script.ID {
				return !s.Enabled
			}
		}
		return true
	}
	if guard.mask == 0 {
		if wait.Cancelled() {
			return context.Canceled
		}
		return nil
	}
	log.Printf("waiting for trigger modifiers to be released: id=%s name=%s mask=%04b", script.ID, script.Name, guard.mask)
	start := time.Now()
	err := executor.WaitModifiersReleased(ctx, guard.mask, wait)
	log.Printf("modifier wait finished: id=%s waited=%s err=%v", script.ID, time.Since(start).Round(time.Millisecond), err)
	return err
}

// reportRunError publishes a failed (not stopped) run so the UI can tell the user why it ended.
func (appController *Controller) reportRunError(scriptName string, err error) {
	failure := status.Snapshot{LastErrorScript: scriptName, LastErrorCode: "failed", LastErrorDetail: err.Error()}
	var runErr *executor.RunError
	if errors.As(err, &runErr) {
		failure.LastErrorCode, failure.LastErrorDetail = runErr.Code, runErr.Detail
	}
	appController.stateMutex.Lock()
	appController.lastErr = failure
	appController.stateMutex.Unlock()
	appController.publish()
}

// snapshotResolver freezes source's scripts so nested run_script lookups see one consistent set.
func snapshotResolver(source func() []model.Script) executor.ScriptResolver {
	if source == nil {
		return nil
	}
	byID := map[string]model.Script{}
	for _, s := range source() {
		byID[s.ID] = s
	}
	return func(id string) (model.Script, bool) {
		s, ok := byID[id]
		return s, ok
	}
}

// SetScriptSource sets where run_script actions find their target scripts. Call before any script runs.
func (appController *Controller) SetScriptSource(source func() []model.Script) {
	appController.stateMutex.Lock()
	appController.scriptSource = source
	appController.stateMutex.Unlock()
}

// dequeueDelay is the fallback hold after a script finishes when no delay source is set.
var dequeueDelay = 100 * time.Millisecond

// SetInterScriptDelay sets the source of the pause between consecutive scripts.
func (appController *Controller) SetInterScriptDelay(source func() time.Duration) {
	appController.stateMutex.Lock()
	appController.interScriptDelay = source
	appController.stateMutex.Unlock()
}

func (appController *Controller) holdDuration() time.Duration {
	appController.stateMutex.RLock()
	source := appController.interScriptDelay
	appController.stateMutex.RUnlock()
	if source == nil {
		return dequeueDelay
	}
	return source()
}

// waitHold waits d, returning true if wake fired first. A package variable so tests can make the
// inter-script wait deterministic.
var waitHold = func(d time.Duration, wake <-chan struct{}) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return false
	case <-wake:
		return true
	}
}

// dequeueNext is called when a script finishes. It holds the slot for the configured inter-script
// delay (read now, so a change applies to the next gap), then clears running state and starts the
// next queued script if any. A user stop skips the configured delay and holds only dequeueDelay.
func (appController *Controller) dequeueNext(wake <-chan struct{}) {
	// The pause is published BEFORE the delay lookup (which may block): from here a toggle press
	// queues the finished script instead of stopping it.
	appController.stateMutex.Lock()
	stopped := appController.stopping
	if !stopped {
		appController.holding = true
	}
	appController.stateMutex.Unlock()
	if !stopped {
		if hold := appController.holdDuration(); hold > 0 {
			stopped = waitHold(hold, wake)
		}
	}
	if stopped && dequeueDelay > 0 {
		time.Sleep(dequeueDelay)
	}
	appController.stateMutex.Lock()
	appController.runningScriptID = ""
	appController.runningScriptName = ""
	appController.cancelRunningScript = nil
	appController.stopping = false
	appController.holding = false
	latency.Mark(latency.State)
	appController.drainQueueLocked()
	appController.stateMutex.Unlock()
	appController.notify()
}

// drainQueueLocked launches the queue head when nothing runs and no gate blocks it, so queued
// scripts always start in order and a fresh trigger can never jump them. Disabled heads are
// dropped. Reports whether a script was launched. Must be called with stateMutex held.
func (appController *Controller) drainQueueLocked() bool {
	if appController.runningScriptID != "" || !appController.globalActive || appController.editDialogOpen || appController.hotkeyRecording > 0 {
		return false
	}
	for {
		next, ok := appController.popQueueLocked()
		if !ok {
			return false
		}
		guard := appController.queuedGuards[next.ID]
		delete(appController.queuedGuards, next.ID)
		if next.Enabled {
			appController.launchLocked(next, guard)
			return true
		}
	}
}

// enqueueLocked appends script unless one with the same ID is already queued.
// Must be called with stateMutex held.
func (appController *Controller) enqueueLocked(script model.Script) {
	for _, queued := range appController.scriptQueue {
		if queued.ID == script.ID {
			return
		}
	}
	appController.scriptQueue = append(appController.scriptQueue, script)
}

// popQueueLocked removes and returns the head of the queue, zeroing the
// vacated slot and dropping the backing array once empty.
// Must be called with stateMutex held.
func (appController *Controller) popQueueLocked() (model.Script, bool) {
	if len(appController.scriptQueue) == 0 {
		return model.Script{}, false
	}
	next := appController.scriptQueue[0]
	appController.scriptQueue[0] = model.Script{}
	appController.scriptQueue = appController.scriptQueue[1:]
	if len(appController.scriptQueue) == 0 {
		appController.scriptQueue = nil
	}
	return next, true
}

// hotkeyGuard is the launch guard of a hotkey-triggered run of script.
func (appController *Controller) hotkeyGuard(script model.Script, epoch uint64) launchGuard {
	guard := launchGuard{epoch: epoch}
	if mask := executor.ScriptTriggerMask(script); executor.IsCombo(executor.ScriptTriggerHotkey(script)) {
		guard.neutral = mask
	} else {
		guard.mask = mask
	}
	return guard
}

// StartScriptFromHotkey is StartScript for a hotkey event stamped with epoch (see HotkeyEpoch).
func (appController *Controller) StartScriptFromHotkey(script model.Script, epoch uint64) {
	guard := appController.hotkeyGuard(script, epoch)
	appController.startScript(script, func() bool { return appController.hotkeyAllowedLocked(epoch) }, guard, false)
}

// ToggleScriptFromHotkey is the toggle-mode hotkey: it stops script when it is the RUNNING one, and
// otherwise starts or queues it, decided in one critical section. A script that only occupies the
// slot for its post-run pause is not running, so the press queues it (the duplicate rule applies)
// and keeps the rest of the queue.
func (appController *Controller) ToggleScriptFromHotkey(script model.Script, epoch uint64) {
	appController.startScript(script, func() bool { return appController.hotkeyAllowedLocked(epoch) }, appController.hotkeyGuard(script, epoch), true)
}

// wakeHoldLocked cuts the current run's inter-script hold short. Must be called with stateMutex held.
func (appController *Controller) wakeHoldLocked() {
	if appController.holdWake == nil {
		return
	}
	select {
	case appController.holdWake <- struct{}{}:
	default:
	}
}

// StopRunningScriptFromHotkey is StopRunningScript for a hotkey event stamped with epoch; the
// emergency stop and the tray keep using the ungated StopRunningScript.
func (appController *Controller) StopRunningScriptFromHotkey(epoch uint64) {
	appController.stateMutex.Lock()
	if !appController.hotkeyAllowedLocked(epoch) {
		appController.stateMutex.Unlock()
		return
	}
	appController.stopLocked()
	appController.stateMutex.Unlock()
	latency.Mark(latency.State)
	appController.publish()
}

// stopLocked cancels the running script and clears the queue. Must be called with stateMutex held.
func (appController *Controller) stopLocked() {
	appController.scriptQueue, appController.queuedGuards = nil, nil
	if appController.cancelRunningScript != nil {
		appController.cancelRunningScript()
		appController.stopping = true
		appController.wakeHoldLocked()
	}
}

// StartScript launches a script or queues it if one is already running.
func (appController *Controller) StartScript(script model.Script) {
	appController.startScript(script, func() bool { return true }, launchGuard{}, false)
}

// startScript launches or queues script; allowed is evaluated with stateMutex held. With toggle, a
// script that is running (not just in its post-run pause) is stopped instead.
func (appController *Controller) startScript(script model.Script, allowed func() bool, guard launchGuard, toggle bool) {
	appController.stateMutex.RLock()
	active, runningID := appController.globalActive, appController.runningScriptID
	appController.stateMutex.RUnlock()
	log.Printf("StartScript called: id=%s name=%s globalActive=%v enabled=%v runningID=%q",
		script.ID, script.Name, active, script.Enabled, runningID)

	appController.stateMutex.Lock()
	if toggle && appController.runningScriptID == script.ID && !(appController.holding && !appController.stopping) {
		stopped := allowed()
		if stopped {
			appController.stopLocked()
		}
		appController.stateMutex.Unlock()
		if stopped {
			latency.Mark(latency.State)
			appController.publish()
		}
		return
	}
	if !appController.globalActive || appController.editDialogOpen || appController.hotkeyRecording > 0 || !script.Enabled || !allowed() {
		appController.stateMutex.Unlock()
		return
	}
	if appController.runningScriptID != "" || len(appController.scriptQueue) > 0 {
		log.Printf("StartScript queued: id=%s name=%s queueLen=%d", script.ID, script.Name, len(appController.scriptQueue)+1)
		before := len(appController.scriptQueue)
		appController.enqueueLocked(script)
		if guard.hotkey() && len(appController.scriptQueue) > before {
			if appController.queuedGuards == nil {
				appController.queuedGuards = map[string]launchGuard{}
			}
			appController.queuedGuards[script.ID] = guard
		}
		resumed := appController.drainQueueLocked()
		appController.stateMutex.Unlock()
		if resumed {
			appController.notify()
		}
		return
	}
	appController.launchLocked(script, guard)
	appController.stateMutex.Unlock()

	appController.notify()
}

// StopRunningScript cancels the currently running script and clears the queue.
func (appController *Controller) StopRunningScript() {
	appController.stateMutex.Lock()
	appController.stopLocked()
	appController.stateMutex.Unlock()
	appController.publish()
}
