package webview

import (
	"context"
	"encoding/json"
	"errors"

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

// MethodMainSyncEnabled resynchronizes only modality, never renderer health.
const MethodMainSyncEnabled = "main.syncEnabled"

func mainEnabledSync(publish func()) rpc.HandlerCtx {
	return func(ctx context.Context, _ json.RawMessage) (any, error) {
		c, ok := rpc.CallerFrom(ctx)
		if !ok || c.Role != rpc.RoleMain {
			return nil, errors.New("main modality sync requires main caller")
		}
		publish()
		return struct{}{}, nil
	}
}
