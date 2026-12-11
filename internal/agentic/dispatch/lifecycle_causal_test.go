package agenticdispatch

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/model"
	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semengine/pkg/errs"
	"github.com/c360studio/semteams/internal/agentic/deliverylane"
	"github.com/nats-io/nats.go/jetstream"
)

type causalConsumeHandle struct {
	closed      chan struct{}
	closedCalls chan struct{}
	drains      atomic.Int32
}

func (*causalConsumeHandle) Stop()                     { panic("unexpected force Stop") }
func (h *causalConsumeHandle) Drain()                  { h.drains.Add(1) }
func (h *causalConsumeHandle) Closed() <-chan struct{} { h.closedCalls <- struct{}{}; return h.closed }

type causalObservedContext struct {
	context.Context
	once sync.Once
	seen chan struct{}
}

func (c *causalObservedContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.seen) })
	return c.Context.Done()
}

// carried from SemStreams 8b99efe9 (inherited coverage)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestLifecycleContextAndStopBeforeStartImmutability(t *testing.T) {
	c := &Component{}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if c.Start(nil) == nil || c.Start(ended) == nil || c.lifecycleUsed {
		t.Fatal("invalid Start")
	}
	if c.Stop(nil) == nil || c.lifecycleUsed {
		t.Fatal("nil Stop")
	}
	if e := c.Stop(t.Context()); e != nil {
		t.Fatal(e)
	}
	if e := c.Start(t.Context()); !errors.Is(e, errs.ErrAlreadyStarted) {
		t.Fatalf("restart %v", e)
	}
	if e := c.Stop(t.Context()); e != nil {
		t.Fatal(e)
	}
}

// carried from SemStreams 8b99efe9 (inherited coverage)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
//
//revive:disable-next-line:function-length // carried from SemStreams 8b99efe9: one scenario's ordered steps and assertions; splitting it would scatter the causal sequence it proves
func TestLifecycleCausalStartStopRollbackRetention(t *testing.T) {
	discoverable, err := NewComponent([]byte(`{}`), componentDependenciesForCausalTest())
	if err != nil {
		t.Fatal(err)
	}
	c := discoverable.(*Component)
	c.waitForStreamInput = func(context.Context, string) error { return nil }
	handle := &causalConsumeHandle{closed: make(chan struct{}), closedCalls: make(chan struct{}, 3)}
	secondEntered, releaseSecond := make(chan struct{}), make(chan struct{})
	acquireErr, cleanupErr := errors.New("later acquisition"), errors.New("bounded cleanup")
	var calls atomic.Int32
	var callbackCtx context.Context
	c.consumeStream = func(ctx context.Context, _ natsclient.PortConsumerContext, _ natsclient.StreamConsumerConfig, _ func(context.Context, jetstream.Msg)) (jetstream.ConsumeContext, error) {
		if calls.Add(1) == 1 {
			callbackCtx = ctx
			return handle, nil
		}
		close(secondEntered)
		<-releaseSecond
		return nil, acquireErr
	}
	var waits atomic.Int32
	var canceledBeforeClosedWait atomic.Bool
	c.waitConsumerClosed = func(ctx context.Context, closed <-chan struct{}) error {
		if waits.Add(1) == 1 {
			canceledBeforeClosedWait.Store(callbackCtx.Err() != nil)
			return cleanupErr
		}
		select {
		case <-closed:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	startResult := make(chan error, 1)
	go func() { startResult <- c.Start(t.Context()) }()
	<-secondEntered
	c.lifecycleMu.Lock()
	if len(c.consumers) != 1 || c.startDone == nil || !c.cleanupPending {
		t.Fatal("first handle/start authority not incrementally published")
	}
	c.lifecycleMu.Unlock()
	observed := &causalObservedContext{Context: t.Context(), seen: make(chan struct{})}
	stopResult := make(chan error, 1)
	go func() { stopResult <- c.Stop(observed) }()
	<-observed.seen
	c.lifecycleMu.Lock()
	c.lifecycleMu.Unlock()
	select {
	case err := <-stopResult:
		t.Fatalf("Stop returned before startDone: %v", err)
	default:
	}
	close(releaseSecond)
	if err := <-startResult; !errors.Is(err, acquireErr) || !errors.Is(err, cleanupErr) {
		t.Fatalf("Start error = %v", err)
	}
	<-handle.closedCalls
	if handle.drains.Load() != 1 || canceledBeforeClosedWait.Load() || callbackCtx.Err() == nil {
		t.Fatalf("failed rollback authority: drains=%d early_cancel=%v ctx=%v", handle.drains.Load(), canceledBeforeClosedWait.Load(), callbackCtx.Err())
	}
	c.lifecycleMu.Lock()
	activityRetained := c.activityDone != nil || c.activityCommands != nil
	c.lifecycleMu.Unlock()
	if activityRetained {
		t.Fatal("GraphView controller was not joined during rollback")
	}
	if err := c.Start(t.Context()); !errors.Is(err, errs.ErrAlreadyStarted) {
		t.Fatalf("Start while cleanup pending = %v", err)
	}
	<-handle.closedCalls
	select {
	case err := <-stopResult:
		t.Fatalf("Stop returned before Closed: %v", err)
	default:
	}
	close(handle.closed)
	if err := <-stopResult; err != nil {
		t.Fatalf("retry Stop: %v", err)
	}
	if handle.drains.Load() != 1 {
		t.Fatalf("Drain replayed: %d", handle.drains.Load())
	}
	if err := c.Stop(t.Context()); err != nil {
		t.Fatalf("repeat Stop: %v", err)
	}
}

// carried from SemStreams 8b99efe9 (inherited coverage)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestLifecycleRunningDeadlineIsTerminalNoReplay(t *testing.T) {
	runCtx, cancelRun := context.WithCancel(t.Context())
	h := &causalConsumeHandle{closed: make(chan struct{}), closedCalls: make(chan struct{}, 2)}
	c := &Component{lifecycleUsed: true, started: true, cancel: cancelRun, consumers: []*deliverylane.Binding{deliverylane.NewBinding(h)}}
	stopCtx, expire := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() { result <- c.Stop(stopCtx) }()
	<-h.closedCalls
	if runCtx.Err() != nil {
		t.Fatal("callback canceled before Closed")
	}
	expire()
	if e := <-result; !errors.Is(e, context.Canceled) {
		t.Fatalf("Stop %v", e)
	}
	if runCtx.Err() == nil || !c.terminal {
		t.Fatal("deadline did not terminalize")
	}
	if e := c.Stop(t.Context()); e != nil || h.drains.Load() != 1 {
		t.Fatalf("repeat %v drains=%d", e, h.drains.Load())
	}
}

func componentDependenciesForCausalTest() component.Dependencies {
	return component.Dependencies{NATSClient: &natsclient.Client{}, ModelRegistry: &model.Registry{}}
}

// blockedActivitySource is a WatchAll that blocks until the test releases it,
// as a slow consumer-create request does. SemEngine's View opens its watch
// under a context that does not end while WatchAll runs (internal/kvwatch
// Open, kvwatch.go:23-56, so a watch never subscribes without the handler
// that closes it), so Stop cannot cut it short; it must wait for it.
type blockedActivitySource struct {
	entered chan struct{}
	release chan struct{}
	exited  chan struct{}
}

func (s *blockedActivitySource) WatchAll(context.Context, ...jetstream.WatchOpt) (jetstream.KeyWatcher, error) {
	close(s.entered)
	<-s.release
	defer close(s.exited)
	return nil, errors.New("watch refused after release")
}

// upstream spec: semstreams graph-view-subscription / View lifecycle and ownership (8b99efe9)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestComponentStopJoinsBlockedActivityAcquisition(t *testing.T) {
	discoverable, err := NewComponent([]byte(`{}`), componentDependenciesForCausalTest())
	if err != nil {
		t.Fatal(err)
	}
	c := discoverable.(*Component)
	c.waitForStreamInput = func(context.Context, string) error { return nil }
	c.consumeStream = func(context.Context, natsclient.PortConsumerContext, natsclient.StreamConsumerConfig, func(context.Context, jetstream.Msg)) (jetstream.ConsumeContext, error) {
		h := &causalConsumeHandle{closed: make(chan struct{}), closedCalls: make(chan struct{}, 3)}
		close(h.closed)
		return h, nil
	}
	source := &blockedActivitySource{make(chan struct{}), make(chan struct{}), make(chan struct{})}
	c.activityViewSource = source
	if err := c.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	ownerDone := c.activityDone
	released := false
	release := func() {
		if !released {
			released = true
			close(source.release)
		}
	}
	t.Cleanup(release)
	await := func(signal <-chan struct{}, failure string) {
		t.Helper()
		select {
		case <-signal:
		case <-time.After(activityTestWait): // Failure bound, never a readiness delay.
			t.Fatal(failure)
		}
	}
	if _, err := c.ensureActivityView(t.Context()); err != nil {
		t.Fatal(err)
	}
	await(source.entered, "WatchAll acquisition did not start")

	stopDone := make(chan struct{})
	var stopErr error
	go func() {
		stopErr = c.Stop(t.Context())
		close(stopDone)
	}()
	select {
	case <-stopDone:
		t.Fatal("Component.Stop returned while WatchAll was still running")
	case <-time.After(50 * time.Millisecond): // Negative window: Stop must still be waiting.
	}
	release()
	await(stopDone, "Component.Stop did not join the activity owner after WatchAll returned")
	if stopErr != nil {
		t.Fatal(stopErr)
	}
	for name, joined := range map[string]<-chan struct{}{"WatchAll acquisition": source.exited, "activity owner": ownerDone} {
		select {
		case <-joined:
		default:
			t.Errorf("Component.Stop returned before joining %s", name)
		}
	}
}
