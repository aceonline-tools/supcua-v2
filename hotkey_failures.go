package main

import (
	"sync"

	"github.com/yanmad27/supcua-v2/bridge"
	"github.com/yanmad27/supcua-v2/model"
)

// hotkeyFailureLog keeps the hotkeys the OS refused, per source ("app", "script"), and pushes the
// merged list to notify on a separate goroutine (callers hold registration locks and may be inside
// the controller's subscriber callback, which notify's state read must not wait on).
type hotkeyFailureLog struct {
	mu     sync.Mutex
	by     map[string][]bridge.HotkeyFailure
	notify func([]bridge.HotkeyFailure)
	wake   chan struct{}
	once   sync.Once
}

func newHotkeyFailureLog(notify func([]bridge.HotkeyFailure)) *hotkeyFailureLog {
	return &hotkeyFailureLog{by: map[string][]bridge.HotkeyFailure{}, notify: notify, wake: make(chan struct{}, 1)}
}

func (l *hotkeyFailureLog) all() []bridge.HotkeyFailure {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.mergedLocked()
}

func (l *hotkeyFailureLog) mergedLocked() []bridge.HotkeyFailure {
	var out []bridge.HotkeyFailure
	for _, k := range []string{"app", "script"} {
		out = append(out, l.by[k]...)
	}
	return out
}

// set replaces one source's failures; a changed list is delivered to notify.
func (l *hotkeyFailureLog) set(source string, list []bridge.HotkeyFailure) {
	if l == nil {
		return
	}
	l.mu.Lock()
	prev := l.by[source]
	l.by[source] = list
	same := len(prev) == len(list)
	for i := 0; same && i < len(list); i++ {
		same = failuresEqual(prev[i], list[i])
	}
	l.mu.Unlock()
	if same || l.notify == nil {
		return
	}
	l.once.Do(func() {
		go func() {
			for range l.wake {
				l.notify(l.all())
			}
		}()
	})
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

func failuresEqual(a, b bridge.HotkeyFailure) bool {
	return a.Kind == b.Kind && a.ScriptID == b.ScriptID && a.Field == b.Field && a.Display == b.Display && a.Code == b.Code
}

func newFailure(kind, scriptID, name, field string, hk model.Hotkey) bridge.HotkeyFailure {
	return bridge.HotkeyFailure{Kind: kind, ScriptID: scriptID, Name: name, Field: field, Hotkey: hk, Display: bridge.DisplayHotkey(hk), Code: bridge.CodeHotkeyRegisterFail}
}

// probeHotkey asks the OS whether hk is free by registering and releasing it at once, on the
// listener thread through the normal Register/Unregister requests.
func probeHotkey(reg hotkeyRegistry) func(model.Hotkey) error {
	return func(hk model.Hotkey) error {
		id, err := reg.Register(hk, func(int, uint64) {})
		if err != nil {
			return err
		}
		return reg.Unregister(id)
	}
}
