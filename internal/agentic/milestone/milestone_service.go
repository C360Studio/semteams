// Package milestone runs the agent-run milestone subscriber as a managed
// service, carried from SemStreams 8b99efe9 service/milestone_*.go.
package milestone

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/c360studio/semengine/health"
	"github.com/c360studio/semengine/natsclient"
	semerrs "github.com/c360studio/semengine/pkg/errs"
	"github.com/c360studio/semengine/pkg/lifecyclecleanup"
	"github.com/c360studio/semengine/service"
	"github.com/c360studio/semteams/internal/agentic/agentrun"
)

// milestoneStarter is the subscriber seam Service drives. The production
// implementation is *agentrun.MilestoneSubscriber; tests inject a fake so the
// wrapper's Start/Stop lifecycle — including the error-forward + status rollback —
// is unit-testable without a live NATS connection (every Start path otherwise
// requires the subscriber's real durable-consumer setup).
type milestoneStarter interface {
	Start(ctx context.Context, client *natsclient.Client, cfg agentrun.StartConfig) (func(context.Context) error, error)
}

// Service is the Phase-B service wrapper for the agent-run milestone
// subscriber (ADR-058 rollout step 3). It drives the subscriber's durable
// JetStream consumers (agent.complete.* / agent.failed.*) under the
// ServiceManager's ordered shutdown, replacing the hand-rolled
// NewMilestoneSubscriber + Start + defer-stop block that was duplicated in both
// mains.
//
// Start returns subscriber setup errors so a configured milestone observer never
// reports running without its durable consumers. A genuine consumer-start
// failure is forwarded so StartAll aborts boot. The stream-absent case is already a graceful no-op inside
// the subscriber (gh#246) — it returns a no-op stop with no error — so resourceless
// deploys (no agentic components) still boot.
//
// Shutdown semantics: Start receives the ServiceManager's lifecycle ctx (the
// SIGTERM-derived signal context), which the subscriber binds its consumers to.
// The old inline wiring passed an uncancellable context, so in-flight HandleEvent
// calls ran to completion at shutdown; now reads and handlers observe cancellation.
// Stop() additionally cancels consumption via the
// captured stop func, so delivery halts regardless of ctx.
type Service struct {
	*service.BaseService
	logger         *slog.Logger
	subscriber     milestoneStarter
	client         *natsclient.Client   // live NATS conn (Phase A), passed to subscriber.Start.
	cfg            agentrun.StartConfig // StreamName: agentrun.AgentStreamName.
	mu             sync.Mutex
	used           bool
	running        bool
	stopping       bool
	terminal       bool
	cleanupPending bool
	startDone      chan struct{}
	stop           func(context.Context) error
}

// NewService builds the Service over a pre-built subscriber.
// The composition root constructs the subscriber (R2 — this wrapper never does)
// and passes it plus the live NATS client and StartConfig.
func NewService(subscriber milestoneStarter, client *natsclient.Client, cfg agentrun.StartConfig, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		BaseService: service.NewBaseServiceWithOptions("milestone", service.WithLogger(logger)),
		logger:      logger,
		subscriber:  subscriber,
		client:      client,
		cfg:         cfg,
	}
}

// Start starts the subscriber's durable consumers. A double-Start returns an
// error as a bug-class guard. A genuine consumer-start
// failure is FORWARDED — StartAll aborts boot — because the subscriber is a hard
// dependency (see the type doc for why this is deliberately not R1-degraded). The
// subscriber's stream-absent graceful-skip returns a non-nil no-op stop with no
// error, so that path stores the no-op and reports running (boot preserved).
func (s *Service) Start(ctx context.Context) error {
	if err := validateLifecycleContext(ctx, "MilestoneService", "Start"); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return semerrs.WrapInvalid(err, "MilestoneService", "Start", "context already ended")
	}
	s.mu.Lock()
	if s.used {
		s.mu.Unlock()
		return semerrs.WrapFatal(semerrs.ErrAlreadyStarted,
			"MilestoneService", "Start", "service instance already used")
	}
	s.used = true
	s.startDone = make(chan struct{})
	startDone := s.startDone
	s.mu.Unlock()
	defer close(startDone)

	if err := s.BaseService.Start(ctx); err != nil {
		s.mu.Lock()
		s.terminal = true
		s.mu.Unlock()
		return err
	}
	stop, err := s.subscriber.Start(ctx, s.client, s.cfg)
	s.mu.Lock()
	if stop != nil {
		s.stop = stop
	}
	if err == nil {
		s.running = true
		s.mu.Unlock()
		return nil
	}
	s.cleanupPending = stop != nil
	s.mu.Unlock()

	rollbackErr := lifecyclecleanup.RollbackFailedStart(ctx, func(cleanupCtx context.Context) error {
		var subscriberErr error
		if stop != nil {
			subscriberErr = stop(cleanupCtx)
		}
		return errors.Join(subscriberErr, s.BaseService.Stop(cleanupCtx))
	})
	s.mu.Lock()
	if rollbackErr == nil {
		s.stop = nil
		s.cleanupPending = false
		s.terminal = true
	} else {
		s.cleanupPending = true
	}
	s.mu.Unlock()
	return errors.Join(fmt.Errorf("milestone subscriber start: %w", err), rollbackErr)
}

// deliveryFatalReporter is the half of the subscriber Health reads. It is
// asserted rather than added to milestoneStarter so a lifecycle-only test
// double stays a valid starter; the production *agentrun.MilestoneSubscriber
// satisfies it, and TestMilestoneServiceHealthAssertsTheProductionSubscriber
// pins that so the assertion cannot go stale silently.
type deliveryFatalReporter interface {
	DeliveryFatal() error
}

// Health reports a lost milestone delivery lane as unhealthy, not merely as a
// message on a healthy status.
//
// A lane that loses delivery ownership drains its exact handle and admits no
// further local work: the service is still running, its consumers are still
// bound in NATS, and BaseService.Health() would keep saying "operating
// normally" while every later milestone went unacknowledged. The latched cause
// is the only thing that distinguishes that from an idle deployment, so it
// becomes the verdict at every read site — /health, the per-service health
// publish, and the aggregate — rather than prose beside a healthy one.
func (s *Service) Health() health.Status {
	reporter, ok := s.subscriber.(deliveryFatalReporter)
	if !ok {
		return s.BaseService.Health()
	}
	if err := reporter.DeliveryFatal(); err != nil {
		return health.NewUnhealthy(s.Name(),
			fmt.Sprintf("milestone delivery ownership lost; milestones are unacknowledged: %v", err))
	}
	return s.BaseService.Health()
}

// Stop cancels the subscriber's local consumption (durable offsets persist in
// NATS for restart recovery). Running Stop is terminal and completed repeats
// are nil no-ops. Only failed-Start cleanupPending may retry its retained opaque
// cleanup closure under a later manager Stop context. Stop before Start is a no-op.
func (s *Service) Stop(ctx context.Context) error {
	if err := validateLifecycleContext(ctx, "MilestoneService", "Stop"); err != nil {
		return err
	}
	for {
		s.mu.Lock()
		startDone := s.startDone
		if startDone != nil {
			select {
			case <-startDone:
			default:
				s.mu.Unlock()
				select {
				case <-startDone:
					continue
				case <-ctx.Done():
					return fmt.Errorf("wait for Service Start: %w", ctx.Err())
				}
			}
		}
		if s.stopping {
			s.mu.Unlock()
			return semerrs.WrapTransient(errors.New("milestone service stop already in progress"),
				"MilestoneService", "Stop", "concurrent Stop is unsupported")
		}
		if s.terminal {
			s.mu.Unlock()
			return nil
		}
		if !s.used {
			s.used = true
			s.terminal = true
			s.mu.Unlock()
			return s.BaseService.Stop(ctx)
		}
		failedStart := s.cleanupPending
		stop := s.stop
		s.stopping = true
		s.mu.Unlock()

		var subscriberErr error
		if stop != nil {
			subscriberErr = stop(ctx)
		}
		stopErr := errors.Join(subscriberErr, s.BaseService.Stop(ctx))
		s.mu.Lock()
		if failedStart && stopErr != nil {
			s.stopping = false
			s.mu.Unlock()
			return fmt.Errorf("stop milestone subscriber cleanup: %w", stopErr)
		}
		s.stop = nil
		s.running = false
		s.cleanupPending = false
		s.stopping = false
		s.terminal = true
		s.mu.Unlock()
		if stopErr != nil {
			return fmt.Errorf("stop milestone subscriber: %w", stopErr)
		}
		return nil
	}
}

// validateLifecycleContext refuses a nil lifecycle context (frozen SemStreams
// service/base.go:30, unexported there).
func validateLifecycleContext(ctx context.Context, owner, operation string) error {
	if ctx == nil {
		return semerrs.WrapInvalid(semerrs.ErrInvalidData, owner, operation, "nil context")
	}
	return nil
}
