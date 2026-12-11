package milestone

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semteams/internal/agentic/agentrun"
)

type rollbackCtxKey struct{}

// cancellingStarter fails Start after cancelling the boot context, as an
// aborted boot does, and hands back a partial stop that records the context
// its rollback ran under.
type cancellingStarter struct {
	cancelParent context.CancelFunc
	startErr     error
	stopCalls    int
	stopCtx      context.Context
	stopAt       time.Time
}

func (s *cancellingStarter) Start(context.Context, *natsclient.Client, agentrun.StartConfig) (func(context.Context) error, error) {
	s.cancelParent()
	return func(ctx context.Context) error {
		s.stopCalls++
		if s.stopCalls == 1 {
			s.stopCtx, s.stopAt = ctx, time.Now()
		}
		return nil
	}, s.startErr
}

// A failed Start rolls back the subscriber's partial stop under Start's own
// context with cancellation removed (SemEngine pkg/lifecyclecleanup
// lifecyclecleanup.go:52 at v0.1.0-alpha.16: values kept, five-second budget),
// and a nil rollback clears the obligation (lifecyclecleanup.go:14-15) so Stop
// does not run the partial stop again.
//
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestMilestoneServiceFailedStartRollbackRunsUnderStartContextAndClears(t *testing.T) {
	parent, cancelParent := context.WithCancel(context.WithValue(t.Context(), rollbackCtxKey{}, "start"))
	defer cancelParent()
	starter := &cancellingStarter{cancelParent: cancelParent, startErr: errors.New("second durable consumer failed")}
	svc := NewService(starter, nil, agentrun.StartConfig{StreamName: agentrun.AgentStreamName}, nil)

	err := svc.Start(parent)
	require.ErrorIs(t, err, starter.startErr)
	require.NotErrorIs(t, err, context.Canceled, "rollback ran under the cancelled parent")
	require.Equal(t, 1, starter.stopCalls)
	require.Equal(t, "start", starter.stopCtx.Value(rollbackCtxKey{}), "rollback context lost Start's values")
	deadline, ok := starter.stopCtx.Deadline()
	require.True(t, ok, "rollback context has no budget")
	require.Greater(t, deadline.Sub(starter.stopAt), time.Duration(0))
	require.LessOrEqual(t, deadline.Sub(starter.stopAt), 5*time.Second)

	svc.mu.Lock()
	stop, pending, terminal := svc.stop, svc.cleanupPending, svc.terminal
	svc.mu.Unlock()
	require.Nil(t, stop, "successful rollback must release the partial stop")
	require.False(t, pending, "successful rollback must clear the cleanup obligation")
	require.True(t, terminal)
	require.NoError(t, boundedStop(svc.Stop))
	require.Equal(t, 1, starter.stopCalls, "Stop replayed the rolled-back partial stop")
}
