package agenticloop

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semengine/pkg/errs"
	"github.com/nats-io/nats.go/jetstream"
)

type rollbackCtxKey struct{}

// closingHandle closes on its first Drain, as a consumer with nothing in
// flight does, so a rollback that drains it succeeds.
type closingHandle struct {
	closed chan struct{}
	drains atomic.Int32
}

func (*closingHandle) Stop() { panic("unexpected force Stop") }
func (h *closingHandle) Drain() {
	if h.drains.Add(1) == 1 {
		close(h.closed)
	}
}
func (h *closingHandle) Closed() <-chan struct{} { return h.closed }

// A failed Start must roll back under its own context with the cancellation
// removed (SemEngine pkg/lifecyclecleanup.go:52 at v0.1.0-alpha.16: values kept,
// parent cancellation dropped, a five-second budget), and a rollback that
// returns nil must clear the cleanup obligation (caller obligation 4,
// lifecyclecleanup.go:14-15), so a later Stop has nothing left to drain.
// The parent is cancelled before the acquisition fails, which is what an
// aborted boot does; a controlled Stop under a cancelled context instead
// returns that error (TestLifecycleRunningDeadlineIsTerminalNoReplay).
//
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestLifecycleFailedStartRollbackRunsUnderStartContextAndClears(t *testing.T) {
	d, err := NewComponent([]byte(`{}`), component.Dependencies{NATSClient: &natsclient.Client{}})
	if err != nil {
		t.Fatal(err)
	}
	c := d.(*Component)
	c.initializeKVBucketsInput = func(context.Context) error { return nil }
	c.waitForStreamInput = func(context.Context, string) error { return nil }

	parent, cancelParent := context.WithCancel(context.WithValue(t.Context(), rollbackCtxKey{}, "start"))
	defer cancelParent()
	acquireErr := errors.New("later acquisition")
	// Every stream consumer binds; the second request subscription (after
	// the trajectory responder) fails, so rollback must release consumers
	// and the trajectory subscription together.
	var handles []*closingHandle
	c.consumeStream = func(_ context.Context, _ context.Context, _ natsclient.PortConsumerContext, _ natsclient.StreamConsumerConfig, _ func(context.Context, jetstream.Msg)) (jetstream.ConsumeContext, error) {
		h := &closingHandle{closed: make(chan struct{})}
		handles = append(handles, h)
		return h, nil
	}
	trajectory := &causalRequestSub{}
	var subscribes atomic.Int32
	c.subscribeRequests = func(context.Context, string, func(context.Context, []byte) ([]byte, error)) (requestSubscription, error) {
		if subscribes.Add(1) == 1 {
			return trajectory, nil
		}
		cancelParent()
		return nil, acquireErr
	}
	observed, wait := recordRollbackContext()
	c.waitConsumerClosed = wait

	startErr := c.Start(parent)
	if !errors.Is(startErr, acquireErr) {
		t.Fatalf("Start error = %v, want the acquisition failure", startErr)
	}
	if errors.Is(startErr, context.Canceled) {
		t.Fatalf("Start error = %v: rollback ran under the cancelled parent", startErr)
	}
	requireRollbackContext(t, observed)

	c.lifecycleMu.Lock()
	pending, terminal, consumers := c.cleanupPending, c.terminal, len(c.consumers)
	c.lifecycleMu.Unlock()
	if pending || !terminal || consumers != 0 {
		t.Fatalf("after successful rollback: cleanupPending=%v terminal=%v consumers=%d", pending, terminal, consumers)
	}
	if c.trajectorySub != nil || trajectory.drains.Load() != 1 {
		t.Fatalf("trajectory subscription: retained=%v drains=%d", c.trajectorySub != nil, trajectory.drains.Load())
	}
	if err := c.Stop(t.Context()); err != nil {
		t.Fatalf("Stop after rolled-back Start = %v", err)
	}
	if len(handles) == 0 {
		t.Fatal("no stream consumer was bound before the failure")
	}
	for i, h := range handles {
		if n := h.drains.Load(); n != 1 {
			t.Fatalf("consumer %d Drain calls = %d, want 1", i, n)
		}
	}
	if err := c.Start(t.Context()); !errors.Is(err, errs.ErrAlreadyStarted) {
		t.Fatalf("restart = %v, want ErrAlreadyStarted", err)
	}
}

type rollbackSeen struct {
	value    any
	err      error
	deadline time.Time
	ok       bool
	at       time.Time
}

// recordRollbackContext returns a cleanup-wait stand-in that reports the
// context of the first wait (the rollback's) and then waits for Closed.
func recordRollbackContext() (<-chan rollbackSeen, func(context.Context, <-chan struct{}) error) {
	observed := make(chan rollbackSeen, 1)
	return observed, func(ctx context.Context, closed <-chan struct{}) error {
		d, ok := ctx.Deadline()
		select { // first cleanup wait only
		case observed <- rollbackSeen{value: ctx.Value(rollbackCtxKey{}), err: ctx.Err(), deadline: d, ok: ok, at: time.Now()}:
		default:
		}
		select {
		case <-closed:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// requireRollbackContext asserts the rollback ran under Start's values with
// cancellation removed and a budget of at most five seconds
// (lifecyclecleanup.go:52 at v0.1.0-alpha.16).
func requireRollbackContext(t *testing.T, observed <-chan rollbackSeen) {
	var got rollbackSeen
	select { // a Start that skipped its rollback never reaches the cleanup wait
	case got = <-observed:
	case <-time.After(10 * time.Second):
		t.Fatal("failed Start returned without running its rollback")
	}
	if got.value != "start" || got.err != nil || !got.ok {
		t.Fatalf("rollback context: value=%v err=%v hasDeadline=%v", got.value, got.err, got.ok)
	}
	if budget := got.deadline.Sub(got.at); budget <= 0 || budget > 5*time.Second {
		t.Fatalf("rollback budget = %s, want within (0, 5s]", budget)
	}
}
