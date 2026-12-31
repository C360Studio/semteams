package agentrun

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"

	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semengine/pkg/lifecycle"
)

// startedMilestone is a subscriber whose lanes the test controls. SemEngine uses
// the acquisition's context for setup only (natsclient/stream.go:476-479 at
// v0.1.0-beta.1), so what a delivery lives by is seen only by running the
// callback Start handed over, here with a handler that blocks until its context
// ends.
type startedMilestone struct {
	s         *MilestoneSubscriber
	handles   []*heldHandle
	callbacks []func(context.Context, jetstream.Msg)
	entered   chan struct{}
	ended     chan struct{}
}

func newStartedMilestone(t *testing.T, onAcquire func(m *startedMilestone, n int)) *startedMilestone {
	m := &startedMilestone{
		s:       quietSubscriber(&stubRunReader{err: lifecycle.ErrEntityNotFound}, stubTripleReader{}, "acme"),
		entered: make(chan struct{}),
		ended:   make(chan struct{}),
	}
	m.s.AddHandler(handlerFunc(func(ctx context.Context, _ LoopTerminalEvent, _ *AgentRun) error {
		close(m.entered)
		<-ctx.Done()
		close(m.ended)
		return ctx.Err()
	}))
	m.s.consumeInternal = func(_ context.Context, _ natsclient.StreamConsumerConfig, callback func(context.Context, jetstream.Msg)) (jetstream.ConsumeContext, error) {
		handle := newHeldHandle(t, true)
		m.handles = append(m.handles, handle)
		m.callbacks = append(m.callbacks, callback)
		if onAcquire != nil {
			onAcquire(m, len(m.handles))
		}
		return handle, nil
	}
	return m
}

// deliver runs one delivery on the complete lane and returns once its handler
// is working. The message context is live throughout, as SemEngine's is.
func (m *startedMilestone) deliver(t *testing.T) {
	t.Helper()
	msg := &settlementMsg{data: terminalBytes(t, "blocked-loop", ""), subject: "agent.complete.x", delivered: 1}
	go m.callbacks[0](context.WithoutCancel(t.Context()), msg)
	select {
	case <-m.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("handler never started")
	}
}

func (m *startedMilestone) requireWorking(t *testing.T, why string) {
	t.Helper()
	select {
	case <-m.ended:
		t.Error(why)
	case <-time.After(50 * time.Millisecond):
	}
}

func (m *startedMilestone) requireEnded(t *testing.T) {
	t.Helper()
	select {
	case <-m.ended:
	case <-time.After(10 * time.Second):
		t.Fatal("the in-flight handler was never cancelled")
	}
	for i, handle := range m.handles {
		require.Equal(t, int32(1), handle.drains.Load(), "lane %d drains", i)
	}
}

// spec: openspec/changes/bound-startall/specs/runtime-composition/spec.md#Requirement: A stop signal bounds startup only
func TestMilestoneWorkOutlivesTheStartContext(t *testing.T) {
	m := newStartedMilestone(t, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := startBounded(ctx, t, m.s)
	require.NoError(t, r.err)
	m.deliver(t)
	cancel()
	m.requireWorking(t, "ending the start context cancelled an in-flight milestone")
	require.NoError(t, r.stop(t.Context()))
	m.requireEnded(t)
}

// The start context ends inside the second acquisition, which still succeeds,
// while a milestone from the first lane is being handled.
//
// spec: openspec/changes/bound-startall/specs/runtime-composition/spec.md#Requirement: A stop signal bounds startup only
func TestMilestoneStartContextEndingInTheLastAcquisitionFailsTheStart(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	m := newStartedMilestone(t, func(m *startedMilestone, n int) {
		if n == 2 {
			m.deliver(t)
			cancel()
			m.requireWorking(t, "an in-flight milestone was cancelled during setup")
		}
	})
	r := startBounded(ctx, t, m.s)
	require.ErrorIs(t, r.err, context.Canceled)
	require.NotErrorIs(t, r.err, context.DeadlineExceeded, "the rollback finished within its budget")
	require.Nil(t, r.stop, "a completed rollback retains nothing")
	require.Len(t, m.handles, 2)
	m.requireEnded(t)
}

// A rollback that cannot close a lane keeps the stop, as every failed start does.
// The bubble's clock makes its five-second budget instant.
//
// spec: openspec/changes/bound-startall/specs/runtime-composition/spec.md#Requirement: A stop signal bounds startup only
func TestMilestoneStartContextEndingRetainsAnUnreleasedLane(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := quietSubscriber(&stubRunReader{}, stubTripleReader{}, "acme")
		held, calls := newHeldHandle(t, false), 0
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		s.consumeInternal = func(context.Context, natsclient.StreamConsumerConfig, func(context.Context, jetstream.Msg)) (jetstream.ConsumeContext, error) {
			if calls++; calls == 2 {
				cancel()
				return newHeldHandle(t, true), nil
			}
			return held, nil
		}
		r := startBounded(ctx, t, s)
		require.ErrorIs(t, r.err, context.Canceled)
		require.NotNil(t, r.stop)
		short, expire := context.WithTimeout(t.Context(), time.Second)
		defer expire()
		require.ErrorIs(t, r.stop(short), context.DeadlineExceeded, "the retained stop still waits for the open lane")
		requireRetainedThenReleased(t, r, held)
		require.Equal(t, int32(1), held.drains.Load())
	})
}

// spec: openspec/changes/bound-startall/specs/runtime-composition/spec.md#Requirement: A stop signal bounds startup only
func TestMilestoneStartDeadlineDuringSetupIsReported(t *testing.T) {
	s := quietSubscriber(&stubRunReader{}, stubTripleReader{}, "acme")
	s.consumeInternal = func(ctx context.Context, _ natsclient.StreamConsumerConfig, _ func(context.Context, jetstream.Msg)) (jetstream.ConsumeContext, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	r := startBounded(ctx, t, s)
	require.ErrorIs(t, r.err, context.DeadlineExceeded)
	require.Nil(t, r.stop)
}
