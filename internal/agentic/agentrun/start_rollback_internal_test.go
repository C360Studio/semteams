package agentrun

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"

	"github.com/c360studio/semengine/natsclient"
)

// heldHandle is a lane handle whose Closed is released only by the test (or
// by Drain when closeOnDrain), so a rollback can be made to outlive its budget.
type heldHandle struct {
	drains       atomic.Int32
	closeOnDrain bool
	once         sync.Once
	closed       chan struct{}
}

func newHeldHandle(t *testing.T, closeOnDrain bool) *heldHandle {
	h := &heldHandle{closeOnDrain: closeOnDrain, closed: make(chan struct{})}
	t.Cleanup(h.release) // every exit path frees the owner's Closed wait
	return h
}

func (*heldHandle) Stop() { panic("the milestone owner must never force Stop a lane") }
func (h *heldHandle) Drain() {
	h.drains.Add(1)
	if h.closeOnDrain {
		h.release()
	}
}
func (h *heldHandle) Closed() <-chan struct{} { return h.closed }
func (h *heldHandle) release()                { h.once.Do(func() { close(h.closed) }) }

// startResult is Start's outcome, received under a bound so a Start that
// hangs fails the test instead of the package timeout.
type startResult struct {
	stop    func(context.Context) error
	err     error
	elapsed time.Duration
}

func startBounded(ctx context.Context, t *testing.T, s *MilestoneSubscriber) startResult {
	t.Helper()
	done := make(chan startResult, 1)
	go func() {
		begin := time.Now()
		stop, err := s.Start(ctx, nil, StartConfig{StreamName: AgentStreamName, ConsumerNameSuffix: "rollback"})
		done <- startResult{stop: stop, err: err, elapsed: time.Since(begin)}
	}()
	select {
	case r := <-done:
		return r
	case <-time.After(20 * time.Second):
		t.Fatal("Start did not return within 20s")
		return startResult{}
	}
}

// requireRetainedThenReleased checks a retained stop: it completes once the
// held handle closes, completes again as a no-op, and never drains twice.
func requireRetainedThenReleased(t *testing.T, r startResult, held *heldHandle) {
	t.Helper()
	if r.stop == nil {
		t.Fatalf("failed rollback returned no stop; err=%v", r.err)
	}
	if !errors.Is(r.err, context.DeadlineExceeded) {
		t.Fatalf("Start error %v does not carry the rollback's budget error", r.err)
	}
	if r.elapsed < 5*time.Second {
		t.Fatalf("rollback gave up after %s, before its 5s budget", r.elapsed)
	}
	held.release()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := r.stop(ctx); err != nil {
		t.Fatalf("retained stop after release = %v", err)
	}
	if err := r.stop(ctx); err != nil {
		t.Fatalf("second retained stop = %v", err)
	}
	if n := held.drains.Load(); n != 1 {
		t.Fatalf("Drain calls = %d, want 1", n)
	}
}

// Internal caller test (controlled handles, no NATS). When the failed lane's
// acquisition fails and the rollback cannot close the complete lane within
// SemEngine's five-second budget (pkg/lifecyclecleanup/lifecyclecleanup.go:30
// at v0.1.0-alpha.16), Start returns the acquisition error joined with the
// budget's error and the retained stop (caller obligations 3 and 4,
// lifecyclecleanup.go:12-15), which later releases that exact handle without a
// second Drain (obligation 5). Real consumer lifecycle stays covered by the
// carried integration tests.
//
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestMilestoneStartFailedAcquisitionRetainsStopWhenRollbackFails(t *testing.T) {
	s := quietSubscriber(&stubRunReader{}, stubTripleReader{}, "acme")
	held := newHeldHandle(t, false)
	acquireErr := errors.New("failed lane acquisition refused")
	var calls atomic.Int32
	s.consumeInternal = func(context.Context, natsclient.StreamConsumerConfig, func(context.Context, jetstream.Msg)) (jetstream.ConsumeContext, error) {
		if calls.Add(1) == 1 {
			return held, nil
		}
		return nil, acquireErr
	}

	r := startBounded(t.Context(), t, s)
	if !errors.Is(r.err, acquireErr) {
		t.Fatalf("Start error = %v, want the failed-lane acquisition error", r.err)
	}
	requireRetainedThenReleased(t, r, held)
}

// Internal caller test (controlled handles, no NATS). The start context ends
// while the complete lane binds, so the failed lane's delivery-policy check
// fails (natsclient delivery_settlement.go:165 at v0.1.0-alpha.16) and Start
// rolls back the complete lane under its own context with cancellation removed
// (lifecyclecleanup.go:52). A rollback that closes the lane leaves nothing
// retained; one that outlives the budget retains the stop.
//
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestMilestoneStartPolicyFailureRollsBackCompleteLane(t *testing.T) {
	for _, tc := range []struct {
		name     string
		closes   bool
		retained bool
	}{
		{name: "rollback closes the lane", closes: true},
		{name: "rollback outlives its budget", closes: false, retained: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := quietSubscriber(&stubRunReader{}, stubTripleReader{}, "acme")
			held := newHeldHandle(t, tc.closes)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var calls atomic.Int32
			s.consumeInternal = func(context.Context, natsclient.StreamConsumerConfig, func(context.Context, jetstream.Msg)) (jetstream.ConsumeContext, error) {
				calls.Add(1)
				cancel()
				return held, nil
			}

			r := startBounded(ctx, t, s)
			if !errors.Is(r.err, context.Canceled) {
				t.Fatalf("Start error = %v, want the policy check's ended context", r.err)
			}
			if n := calls.Load(); n != 1 {
				t.Fatalf("acquisitions = %d, want only the complete lane", n)
			}
			if !tc.retained {
				if r.stop != nil || errors.Is(r.err, context.DeadlineExceeded) {
					t.Fatalf("closed lane left stop=%v err=%v", r.stop != nil, r.err)
				}
				if n := held.drains.Load(); n != 1 {
					t.Fatalf("Drain calls = %d, want 1", n)
				}
				return
			}
			requireRetainedThenReleased(t, r, held)
		})
	}
}
