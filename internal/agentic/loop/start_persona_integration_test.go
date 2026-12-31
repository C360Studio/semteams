//go:build integration

package agenticloop

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/internal/natstest"
	payloadbuiltins "github.com/c360studio/semteams/internal/payloadset/payloadsettest"
	"github.com/c360studio/semteams/internal/persona"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
)

// A start whose context has ended creates no persona bucket. The rest of the
// loop's setup is controlled, so the bucket is the only thing Start could create.
//
// spec: openspec/changes/bound-startall/specs/runtime-composition/spec.md#Requirement: A stop signal bounds startup only
func TestIntegrationInterruptedStartCreatesNoPersonaBucket(t *testing.T) {
	b := natstest.New(t)
	js, err := b.Client.JetStream()
	require.NoError(t, err)
	f := newStartFixture(t)
	f.c.natsClient = b.Client
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f.c.initializeKVBucketsInput = func(context.Context) error { cancel(); return nil }

	require.ErrorIs(t, f.c.Start(ctx), context.Canceled)
	_, err = js.KeyValue(t.Context(), "PERSONAS")
	require.ErrorIs(t, err, jetstream.ErrBucketNotFound, "Start created PERSONAS after its context ended")
}

// A task queued while the process was down is delivered as soon as the restarted
// loop binds its durable consumer, before Start returns. It runs with the stored
// personas. The consume seam holds Start in the task lane's acquisition until the
// task has been handled, so the order does not depend on timing.
//
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestIntegrationQueuedTaskRunsWithStoredPersonas(t *testing.T) {
	const marker = "stored-persona-marker"
	b := natstest.New(t)
	stream, err := b.CreateStream(t.Context(), "AGENT", "agent.>", "tool.>")
	require.NoError(t, err)
	personas, err := persona.NewManager(t.Context(), b.Client)
	require.NoError(t, err)
	require.NoError(t, personas.Create(t.Context(), &persona.Persona{ID: "role-queued", Category: 100, Content: marker}))

	newLoop := func() *Component {
		d, err := NewComponent([]byte(`{}`), component.Dependencies{
			NATSClient: b.Client, PayloadRegistry: payloadbuiltins.NewTestRegistry(t),
		})
		require.NoError(t, err)
		return d.(*Component)
	}
	stop := func(c *Component) {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		require.NoError(t, c.Stop(ctx))
	}
	// The first run leaves the durable task consumer behind.
	first := newLoop()
	require.NoError(t, first.Start(t.Context()))
	stop(first)

	task := &agentic.TaskMessage{TaskID: "queued-task", Role: "general", Model: "test-model", Prompt: "continue"}
	data, err := json.Marshal(message.NewBaseMessage(task.Schema(), task, "integration-test"))
	require.NoError(t, err)
	require.NoError(t, b.Client.PublishToStream(t.Context(), "agent.task.queued", data))
	requests, err := stream.CreateConsumer(t.Context(), jetstream.ConsumerConfig{FilterSubject: "agent.request.>"})
	require.NoError(t, err)

	c := newLoop()
	var request string
	c.consumeStream = func(setupCtx, handlerCtx context.Context, owner natsclient.PortConsumerContext, cfg natsclient.StreamConsumerConfig, handler func(context.Context, jetstream.Msg)) (jetstream.ConsumeContext, error) {
		handle, err := b.Client.ConsumeStreamWithConfigContexts(setupCtx, handlerCtx, owner, cfg, handler)
		if err != nil || owner.Port != "agent.task" {
			return handle, err
		}
		msg, err := requests.Next(jetstream.FetchMaxWait(15 * time.Second))
		if err != nil {
			t.Errorf("the queued task was not handled during Start: %v", err)
			return handle, nil
		}
		request = string(msg.Data())
		return handle, nil
	}
	require.NoError(t, c.Start(t.Context()))
	stop(c)
	require.NotEmpty(t, request)
	require.True(t, strings.Contains(request, marker), "the queued task ran without its persona: %s", request)
}
