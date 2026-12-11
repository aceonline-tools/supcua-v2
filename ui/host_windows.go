//go:build windows

package ui

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/yanmad27/supcua-v2/bridge"
	"github.com/yanmad27/supcua-v2/model"
	"github.com/yanmad27/supcua-v2/ui/webview"
	"github.com/yanmad27/supcua-v2/updater"
)

// Host implements bridge.Host. Hide/Show/Exit run on the UI thread (the bridge posts them);
// WriteClipboard/RebindHotkey run on the RPC worker; ApplyUpdate on the bridge's update goroutine.
type Host struct {
	UI             *webview.UI
	Mode           string // "main" or "notLicensed"
	Macs           []string
	Version        string
	RuntimeVersion string
	// Elevated is read once at startup (process token); the main window shows it, nothing acts on it.
	Elevated bool
	ExePath        string
	// OnExit runs the ordered application shutdown on the UI thread.
	OnExit func()
	// OnUpdateReady runs on the UI thread with the verified download: shut down in order, then
	// updater.Replace and exit.
	OnUpdateReady func(d updater.Downloaded)
	// Rebind re-registers a fixed hotkey (global/overlay) and restores the previous one on failure.
	Rebind func(kind string, hk model.Hotkey) error
	// Reserve stages fixed-hotkey changes as a transaction (bridge.FixedReserver).
	Reserve func(changes map[string]model.Hotkey) (bridge.HotkeyTx, error)

	// Offers is the update offer shared with the bridge and the startup check.
	Offers *updater.OfferStore
}

func (h *Host) Hide() { h.UI.Hide() }
func (h *Host) Show() { h.UI.Show() }
func (h *Host) Exit() { h.OnExit() }

// WriteClipboard runs on the UI thread with the host window as clipboard owner. It is called
// from the RPC worker, which is never the UI thread, so waiting here cannot deadlock.
func (h *Host) WriteClipboard(text string) error {
	done := make(chan error, 1)
	h.UI.Post(func() { done <- WriteClipboard(h.UI.HWND(), text) })
	select {
	case err := <-done:
		return err
	case <-time.After(3 * time.Second):
		return errors.New("clipboard: UI thread did not respond")
	}
}

func (h *Host) BootInfo() bridge.BootState {
	macs := h.Macs
	if macs == nil {
		macs = []string{}
	}
	return bridge.BootState{Mode: h.Mode, Version: h.Version, Macs: macs, RuntimeVersion: h.RuntimeVersion, Elevated: h.Elevated}
}

// ReserveFixed implements bridge.FixedReserver.
func (h *Host) ReserveFixed(changes map[string]model.Hotkey) (bridge.HotkeyTx, error) {
	if h.Reserve == nil {
		return nil, errors.New("hotkey rebinding unavailable")
	}
	return h.Reserve(changes)
}

func (h *Host) RebindHotkey(kind string, hk model.Hotkey) error {
	if h.Rebind == nil {
		return errors.New("hotkey rebinding unavailable")
	}
	return h.Rebind(kind, hk)
}

// ApplyUpdate downloads and verifies the new executable (allowlist, size, sha256, MZ), then
// hands over to OnUpdateReady on the UI thread: the ordered shutdown (saves flushed) runs
// BEFORE the replacement is launched. It never assumes a URL exists and returns the updater's
// error for the bridge to report as UPDATE_FAILED.
func (h *Host) ApplyUpdate(version string, progress func(pct int)) error {
	if h.Offers == nil {
		return errors.New("update unavailable")
	}
	offer, err := h.Offers.Take(version)
	if err != nil {
		return err
	}
	url := offer.URL
	if h.OnUpdateReady == nil {
		return errors.New("update unavailable")
	}
	progress(0)
	tmp, err := updater.Download(url, h.ExePath)
	if err != nil {
		return err
	}
	progress(100)
	h.UI.Post(func() { h.OnUpdateReady(tmp) })
	return nil
}

func (h *Host) SkipUpdate(version string) {
	if h.Offers != nil {
		h.Offers.Clear(version)
	}
}

// NotLicensedMethods is the whole API of the not-licensed screen: boot info (MAC list),
// copy to clipboard and exit. Nothing else of the application is reachable in this mode.
func NotLicensedMethods(h *Host) map[string]func(json.RawMessage) (any, error) {
	return map[string]func(json.RawMessage) (any, error){
		"app.getBootState": func(json.RawMessage) (any, error) { return h.BootInfo(), nil },
		"app.ready":        func(json.RawMessage) (any, error) { return struct{}{}, nil },
		"app.exit": func(json.RawMessage) (any, error) {
			h.UI.Post(h.Exit)
			return struct{}{}, nil
		},
		"clipboard.write": func(p json.RawMessage) (any, error) {
			var in struct {
				Text string `json:"text"`
			}
			if err := json.Unmarshal(p, &in); err != nil || len(in.Text) > 64*1024 {
				return nil, &bridge.Error{Code: "BAD_REQUEST", Message: "invalid request"}
			}
			if err := h.WriteClipboard(in.Text); err != nil {
				return nil, &bridge.Error{Code: "INTERNAL", Message: "internal error"}
			}
			return struct{}{}, nil
		},
	}
}
