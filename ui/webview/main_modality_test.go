package webview

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/yanmad27/supcua-v2/ui/webview/rpc"
)

func TestMainEnabledPublishesAsynchronouslyAndReadsCurrentState(t *testing.T) {
	var queue []func()
	enabled := false
	var values []bool
	emit := func(name string, payload any) {
		b, _ := json.Marshal(payload)
		var p struct{ Enabled bool }
		_ = json.Unmarshal(b, &p)
		if name != "main.enabled" {
			t.Fatal(name)
		}
		values = append(values, p.Enabled)
	}
	post := func(f func()) { queue = append(queue, f) }
	publishMainEnabled(post, func() bool { return enabled }, emit)
	if len(values) != 0 {
		t.Fatal("open path must not deliver synchronously")
	}
	enabled = true // recovery completes before the UI callback runs
	queue[0]()
	if len(values) != 1 || !values[0] {
		t.Fatal("stale disabled state", values)
	}
}

func TestMainReadyResynchronizesAfterReloadWhileDisabled(t *testing.T) {
	for _, role := range []rpc.Role{rpc.RoleMain, rpc.RoleEditor} {
		t.Run(role.String(), func(t *testing.T) {
			published := make(chan bool, 2)
			enabled := false
			publish := func() {
				publishMainEnabled(func(f func()) { f() }, func() bool { return enabled }, func(_ string, payload any) {
					b, _ := json.Marshal(payload)
					var state struct{ Enabled bool }
					_ = json.Unmarshal(b, &state)
					published <- state.Enabled
				})
			}
			d := rpc.New(nil, 4)
			d.HandleCtx("app.ready", mainEnabledReady(func(json.RawMessage) (any, error) { return struct{}{}, nil }, publish))
			d.Start()
			defer d.Close()
			for i := 0; i < 3; i++ { // attach disabled, reload disabled, then attach enabled
				enabled = i == 2
				reply := make(chan struct{}, 1)
				d.Submit(`{"id":1,"method":"app.ready"}`, rpc.Caller{Role: role}, func([]byte) { reply <- struct{}{} })
				select {
				case <-reply:
				case <-time.After(time.Second):
					t.Fatal("no reply")
				}
				if role == rpc.RoleMain {
					select {
					case got := <-published:
						if got != enabled {
							t.Fatalf("ready state=%v native enabled=%v", got, enabled)
						}
					default:
						t.Fatal("missing bootstrap enabled state")
					}
				} else if len(published) != 0 {
					t.Fatal("editor ready must not update main")
				}
			}
		})
	}
}
