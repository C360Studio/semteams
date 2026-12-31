package agentictools

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/natsclient"
	"github.com/nats-io/nats.go/jetstream"
)

// startLane is one acquired consumer and the two contexts it was given. Its
// Drain records whether a handler could still work when the drain began.
type startLane struct {
	closingHandle
	setupCtx, handlerCtx context.Context
	errAtDrain           error
}

func (l *startLane) Drain() {
	l.errAtDrain = l.handlerCtx.Err()
	l.closingHandle.Drain()
}

// startFixture is a component whose acquisitions are all controlled, so Start
// runs whole without NATS. onLast runs inside the last acquisition.
type startFixture struct {
	c      *Component
	lanes  []*startLane
	onLast func()
}

// lanes is how many consumers the fixture binds: the one work input, twice.
const lanes = 2

func newStartFixture(t *testing.T) *startFixture {
	t.Helper()
	d, err := NewComponent([]byte(`{}`), component.Dependencies{NATSClient: &natsclient.Client{}})
	if err != nil {
		t.Fatal(err)
	}
	c := d.(*Component)
	f := &startFixture{c: c}
	c.waitForStreamInput = func(context.Context, string) error { return nil }
	c.inputs = append(c.inputs, c.inputs[0])
	c.acquireOutcomeStore = func(context.Context) (completedOutcomeStore, error) { return nil, nil }
	c.subscribeRequests = func(context.Context, string, func(context.Context, []byte) ([]byte, error)) (requestSubscription, error) {
		return &causalRequestSub{}, nil
	}
	c.consumeStream = func(setupCtx, handlerCtx context.Context, _ natsclient.PortConsumerContext, _ natsclient.StreamConsumerConfig, _ func(context.Context, jetstream.Msg)) (jetstream.ConsumeContext, error) {
		lane := &startLane{closingHandle: closingHandle{closed: make(chan struct{})}, setupCtx: setupCtx, handlerCtx: handlerCtx}
		f.lanes = append(f.lanes, lane)
		if len(f.lanes) == lanes && f.onLast != nil {
			f.onLast()
		}
		return lane, nil
	}
	return f
}

// Continuing work runs under the component's own context: ending Start's context
// after Start returned stops nothing, and Stop ends the work after the drain.
//
// spec: openspec/changes/bound-startall/specs/runtime-composition/spec.md#Requirement: A stop signal bounds startup only
func TestContinuingWorkOutlivesTheStartContext(t *testing.T) {
	f := newStartFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err := f.c.Start(ctx); err != nil {
		t.Fatalf("Start = %v", err)
	}
	if len(f.lanes) != lanes {
		t.Fatalf("acquired %d consumers, want %d", len(f.lanes), lanes)
	}
	background := map[string]<-chan struct{}{}
	for i, binding := range f.c.consumers {
		background[fmt.Sprintf("lane %d observer", i)] = binding.Done()
	}
	cancel()
	for i, lane := range f.lanes {
		if lane.setupCtx.Err() == nil {
			t.Errorf("lane %d: setup did not run under the start context", i)
		}
		if err := lane.handlerCtx.Err(); err != nil {
			t.Errorf("lane %d: the start context ended the handlers: %v", i, err)
		}
	}
	if !f.c.Health().Healthy {
		t.Errorf("not running after the start context ended: %+v", f.c.Health())
	}
	time.Sleep(50 * time.Millisecond) // long enough for work that watches the start context to notice
	for name, done := range background {
		select {
		case <-done:
			t.Errorf("the start context ended the %s", name)
		default:
		}
	}
	if err := f.c.Stop(t.Context()); err != nil {
		t.Fatalf("Stop = %v", err)
	}
	for i, lane := range f.lanes {
		if lane.drains.Load() != 1 || lane.errAtDrain != nil {
			t.Errorf("lane %d: drains=%d, handler context at drain=%v", i, lane.drains.Load(), lane.errAtDrain)
		}
		if lane.handlerCtx.Err() == nil {
			t.Errorf("lane %d: Stop left the handler context live", i)
		}
	}
	for name, done := range background {
		select {
		case <-done:
		default:
			t.Errorf("Stop left the %s running", name)
		}
	}
}

// The start context ends inside the last acquisition, which still succeeds.
// Start fails with that context's error, handlers already running stay live
// until the rollback drains them, and nothing reports running.
//
// spec: openspec/changes/bound-startall/specs/runtime-composition/spec.md#Requirement: A stop signal bounds startup only
func TestStartContextEndingInTheLastAcquisitionFailsTheStart(t *testing.T) {
	f := newStartFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	last := false
	f.onLast = func() {
		last = true
		cancel()
		if err := f.lanes[0].handlerCtx.Err(); err != nil {
			t.Errorf("a running handler was cancelled during setup: %v", err)
		}
	}
	if err := f.c.Start(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Start = %v, want the start context's error", err)
	}
	if !last || len(f.lanes) != lanes {
		t.Fatalf("Start stopped before its last acquisition: %d of %d lanes", len(f.lanes), lanes)
	}
	for i, lane := range f.lanes {
		if lane.drains.Load() != 1 || lane.errAtDrain != nil || lane.handlerCtx.Err() == nil {
			t.Errorf("lane %d: drains=%d, handler context at drain=%v and after=%v",
				i, lane.drains.Load(), lane.errAtDrain, lane.handlerCtx.Err())
		}
	}
	if h := f.c.Health(); h.Healthy || h.Status != component.HealthStopped {
		t.Errorf("a failed start reports running: %+v", h)
	}
}

// A deadline that passes during setup is reported as a deadline.
//
// spec: openspec/changes/bound-startall/specs/runtime-composition/spec.md#Requirement: A stop signal bounds startup only
func TestStartDeadlineDuringSetupIsReported(t *testing.T) {
	f := newStartFixture(t)
	f.c.waitForStreamInput = func(ctx context.Context, _ string) error {
		<-ctx.Done()
		return ctx.Err()
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	if err := f.c.Start(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Start = %v, want context.DeadlineExceeded", err)
	}
}
