package agenticloop

import (
	"context"
	"errors"
	"time"

	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semengine/pkg/errs"
)

// detachContextWithTrace returns a context that keeps parent's trace but not
// its deadline or cancellation, bounded by timeout. It is frozen SemStreams
// natsclient.DetachContextWithTrace (trace.go:54), which SemEngine does not
// ship; the loop uses it to record a failure after the delivery context ends.
func detachContextWithTrace(parent context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	ctx := context.Background()
	if tc, ok := natsclient.TraceContextFromContext(parent); ok {
		ctx = natsclient.ContextWithTrace(ctx, tc)
	}
	return context.WithTimeout(ctx, timeout)
}

// classifyStateContractError applies the cross-component failure shape for
// incompatible authoritative graph state (fatal, graph_state_reset_required);
// other errors pass through unchanged. It is frozen SemStreams
// graph.ClassifyStateContractError (state_contract.go:34), which SemEngine
// does not ship; graph.IsStateContractError and the code are SemEngine's.
func classifyStateContractError(err error) error {
	if !graph.IsStateContractError(err) {
		return err
	}
	var classified *errs.ClassifiedError
	if errors.As(err, &classified) &&
		classified.Class == errs.ErrorFatal &&
		classified.Code == graph.ErrorCodeGraphStateResetRequired {
		return err
	}
	return errs.ClassifiedCode(errs.ErrorFatal, graph.ErrorCodeGraphStateResetRequired, err)
}
