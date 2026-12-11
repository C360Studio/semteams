package milestone

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semteams/internal/agentic/agentrun"
)

// latchedStarter is a milestoneStarter that also reports a latched delivery
// fatal, the shape the production *agentrun.MilestoneSubscriber presents.
// The subscriber's own latch is driven by a NATS delivery callback, so the
// service-side read is exercised here and the production type's conformance is
// pinned separately by TestMilestoneServiceHealthReadsTheProductionSubscriber.
type latchedStarter struct {
	fatal error
}

func (s *latchedStarter) Start(
	context.Context, *natsclient.Client, agentrun.StartConfig,
) (func(context.Context) error, error) {
	return func(context.Context) error { return nil }, nil
}

func (s *latchedStarter) DeliveryFatal() error { return s.fatal }

// awaitHealthy waits for the health monitor's first observation: a running
// BaseService reads unhealthy until its monitor goroutine's first check
// completes (SemEngine service/base.go:196-212, :291). An initial observation
// that never arrives is the defect this wait makes visible.
func awaitHealthy(t *testing.T, svc *Service) {
	t.Helper()
	require.Eventually(t, func() bool { return svc.Health().Healthy }, 5*time.Second, 10*time.Millisecond,
		"the milestone service published no initial health observation")
}

// TestMilestoneServiceHealthReportsDeliveryFatal is the § 2.7 health row: the
// latched cause reaches Health(), which SemEngine's /health aggregate and
// per-service health publish read (service/service_manager_http.go:416).
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Absorbed agent-runtime and gateway port blueprint
//
// Both halves matter. A running service whose lanes still own their deliveries
// must stay healthy, or the signal is noise; a running service whose lane
// latched must report unhealthy AND carry the cause, because the process is
// otherwise indistinguishable from an idle one — consumers still bound, no
// milestones arriving.
func TestMilestoneServiceHealthReportsDeliveryFatal(t *testing.T) {
	t.Run("owned lanes stay healthy", func(t *testing.T) {
		starter := &latchedStarter{}
		svc := NewService(starter, nil, agentrun.StartConfig{StreamName: agentrun.AgentStreamName}, nil)
		require.NoError(t, svc.Start(context.Background()))
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = svc.Stop(ctx)
		})
		awaitHealthy(t, svc)
	})

	t.Run("a latched lane reports unhealthy with its cause", func(t *testing.T) {
		cause := errors.New("delivery metadata unavailable")
		starter := &latchedStarter{}
		svc := NewService(starter, nil, agentrun.StartConfig{StreamName: agentrun.AgentStreamName}, nil)
		require.NoError(t, svc.Start(context.Background()))
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = svc.Stop(ctx)
		})
		awaitHealthy(t, svc)

		starter.fatal = cause

		status := svc.Health()
		assert.True(t, status.IsUnhealthy(), "a lane that lost delivery ownership must not read as healthy")
		assert.Contains(t, status.Message, cause.Error(),
			"the verdict must carry the cause an operator acts on")
	})
}

// TestMilestoneServiceHealthReadsTheProductionSubscriber pins the type
// assertion Health() makes. Health() falls back to the base status when the
// starter does not report, so a renamed or resigned DeliveryFatal on the
// production subscriber would silently turn the whole signal off; this fails
// loudly instead.
//
// carried from SemStreams 8b99efe9 (inherited coverage)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestMilestoneServiceHealthReadsTheProductionSubscriber(t *testing.T) {
	subscriber := agentrun.NewMilestoneSubscriber(nil, nil, "acme", "ops", nil)
	svc := NewService(subscriber, nil, agentrun.StartConfig{StreamName: agentrun.AgentStreamName}, nil)

	_, ok := svc.subscriber.(deliveryFatalReporter)
	require.True(t, ok, "*agentrun.MilestoneSubscriber no longer reports DeliveryFatal to Health()")
}
