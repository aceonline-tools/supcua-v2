package webview

import (
	"context"
	"encoding/json"

	"github.com/yanmad27/supcua-v2/ui/webview/rpc"
)

// EvMainEnabled is the main-only native modality event.
const EvMainEnabled = "main.enabled"

// Native enablement is the source of truth. Nothing waits for this visual update.
func publishMainEnabled(post func(func()), enabled func() bool, emit func(string, any)) {
	post(func() {
		emit(EvMainEnabled, struct {
			Enabled bool `json:"enabled"`
		}{enabled()})
	})
}

// Every main-page ready (including recovery/reload) resynchronizes after subscribing.
func mainEnabledReady(ready rpc.Handler, publish func()) rpc.HandlerCtx {
	return func(ctx context.Context, p json.RawMessage) (any, error) {
		out, err := ready(p)
		if c, ok := rpc.CallerFrom(ctx); ok && c.Role == rpc.RoleMain && err == nil {
			publish()
		}
		return out, err
	}
}
