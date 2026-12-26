package executor

import (
	"context"
	"errors"

	"github.com/yanmad27/supcua-v2/diag"
)

// diagEndReason names how a run ended, for the diagnostic log only.
func diagEndReason(ctx context.Context, err error) int {
	switch {
	case err == nil:
		return diag.EndDone
	case ctx.Err() != nil || errors.Is(err, context.Canceled):
		return diag.EndStopped
	}
	return diag.EndError
}
