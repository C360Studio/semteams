//go:build integration

package agentrun_test

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"

	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/natsclient"
	semerrs "github.com/c360studio/semengine/pkg/errs"
	"github.com/c360studio/semengine/pkg/lifecycle"
	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/internal/agentic/agentrun"
	"github.com/c360studio/semteams/internal/natstest"
)

// A failed Start whose rollback cannot release the first lane within
// SemEngine's five-second budget (pkg/lifecyclecleanup/lifecyclecleanup.go:30
// at v0.1.0-alpha.16) must return the joined error together with the retained
// stop closure (caller obligations 3 and 4, lifecyclecleanup.go:12-15), and
// that closure must release the lane once the in-flight callback ends
// (obligation 5).
//
// The complete lane is put in flight by a backlog on its durable: a first
// subscriber binds and stops (the durable stays in NATS), a milestone is
// published, and the failed-lane durable is held locally so the second
// acquisition fails. The backlog reaching the callback before that failure is
// not something the test can order without a production seam, so an attempt
// where it does not (rollback succeeds, nothing retained) is checked as the
// successful-rollback branch and retried; the retained branch must be reached
// within the attempts. A probe at 0a734349 reached it 10 times in 10.
//
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestIntegration_MilestoneSubscriberFailedRollbackRetainsStop(t *testing.T) {
	tc := natstest.NewTestClient(t, natstest.WithJetStream(), natstest.WithStreams(
		natstest.TestStreamConfig{Name: agentrun.AgentStreamName, Subjects: []string{"agent.>"}},
	))
	defer tc.Terminate()
	mgr := lifecycle.NewManager(tc.Client, nil)
	require.NoError(t, agentrun.Register(mgr))
	serveAbsentRunAuthority(t.Context(), t, tc.Client)

	const attempts = 3
	for i := 0; i < attempts; i++ {
		if retainedAttempt(t, tc.Client, mgr, fmt.Sprintf("retain-%d", i)) {
			return
		}
	}
	t.Fatalf("no attempt in %d put the complete callback in flight before the failed lane failed", attempts)
}

// retainedAttempt runs one scenario and reports whether it reached the
// retained branch. Either branch's outcome is asserted.
func retainedAttempt(t *testing.T, client *natsclient.Client, mgr *lifecycle.Manager, suffix string) bool {
	cfg := agentrun.StartConfig{StreamName: agentrun.AgentStreamName, ConsumerNameSuffix: suffix}
	first := agentrun.NewMilestoneSubscriber(mgr, nil, "acme", "ops", nil)
	stopFirst, err := first.Start(t.Context(), client, cfg)
	require.NoError(t, err)
	require.NoError(t, stopFirst(t.Context()))

	payload := &agentic.LoopCompletedEvent{
		LoopID: "run-" + suffix, TaskID: "task-" + suffix, Outcome: agentic.OutcomeSuccess,
		CompletedAt: time.Now().UTC(), RunEntityID: agentic.ChainExecutionEntityID("acme", "ops", "missing-"+suffix),
	}
	data, err := json.Marshal(message.NewBaseMessage(payload.Schema(), payload, "agentic-loop"))
	require.NoError(t, err)
	require.NoError(t, client.PublishToStream(t.Context(), "agent.complete."+payload.Schema().Category, data))

	incumbent, err := client.ConsumeInternalStreamWithConfig(t.Context(), natsclient.StreamConsumerConfig{
		StreamName: agentrun.AgentStreamName, ConsumerName: "agentrun-milestone-failed-" + suffix,
		FilterSubject: "agent.failed.*", AckPolicy: "explicit", DeliverPolicy: "new",
		MaxDeliver: 5, AckWait: 30 * time.Second,
	}, func(context.Context, jetstream.Msg) {})
	require.NoError(t, err)
	defer func() {
		incumbent.Drain()
		<-incumbent.Closed()
	}()

	handler := &blockingIntegrationMilestoneHandler{
		entered: make(chan struct{}), release: make(chan struct{}), ctxErr: make(chan error, 1),
	}
	sub := agentrun.NewMilestoneSubscriber(mgr, nil, "acme", "ops", nil)
	sub.AddHandler(handler)
	begin := time.Now()
	retained, startErr := sub.Start(t.Context(), client, cfg)
	elapsed := time.Since(begin)
	require.Error(t, startErr)
	require.True(t, semerrs.IsInvalid(startErr), "Start error lost the failed-lane acquisition: %v", startErr)

	if retained == nil {
		// Successful rollback: nothing was in flight, so nothing is retained
		// and no budget error is joined.
		require.NotErrorIs(t, startErr, context.DeadlineExceeded)
		select {
		case <-handler.entered:
			t.Fatal("rollback released a lane whose callback was still in flight")
		default:
		}
		return false
	}

	require.ErrorIs(t, startErr, context.DeadlineExceeded, "rollback failure must be joined into Start's error")
	require.GreaterOrEqual(t, elapsed, 5*time.Second, "rollback gave up before its budget")
	select {
	case <-handler.entered:
	default:
		t.Fatal("rollback failed with no callback in flight")
	}
	// The callback's context is client-owned in SemEngine (natsclient
	// stream.go:563 at v0.1.0-alpha.16), so the rollback's cancel does not
	// reach it (#457); its outcome is not asserted here.
	close(handler.release)
	<-handler.ctxErr

	stopCtx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	require.NoError(t, retained(stopCtx), "retained stop must release the lane once the callback ends")
	require.NoError(t, retained(stopCtx), "retained stop is done after it succeeds")
	requireLaneReleased(t, client, "agentrun-milestone-complete-"+suffix, "agent.complete.*")
	return true
}

// requireLaneReleased binds the durable the subscriber held; the local
// identity is refused (IsInvalid) until the retained stop gave it up.
func requireLaneReleased(t *testing.T, client *natsclient.Client, consumer, filter string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for {
		handle, err := client.ConsumeInternalStreamWithConfig(ctx, natsclient.StreamConsumerConfig{
			StreamName: agentrun.AgentStreamName, ConsumerName: consumer, FilterSubject: filter,
			AckPolicy: "explicit", DeliverPolicy: "new", MaxDeliver: 5, AckWait: 30 * time.Second,
		}, func(context.Context, jetstream.Msg) {})
		if err == nil {
			handle.Drain()
			<-handle.Closed()
			return
		}
		require.True(t, semerrs.IsInvalid(err), "unexpected reacquisition failure: %v", err)
		require.NoError(t, ctx.Err(), "lane was not released")
		runtime.Gosched()
	}
}
