//go:build integration

package executors

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/c360studio/semteams/internal/natstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/message"
	graphingest "github.com/c360studio/semengine/processor/graph-ingest"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/internal/agentic"
	agentictools "github.com/c360studio/semteams/internal/agentic/tools"
	agvocab "github.com/c360studio/semteams/internal/agentic/vocab"
	payloadbuiltins "github.com/c360studio/semteams/internal/payloadset/payloadsettest"
)

// TestWebObservationBirthIsRegistered (O-10): until a web-observation e2e tier
// exists, this is the gate that a web observation births through a graph-ingest
// carrying the builtin set with its registered type.
//
// carried from SemStreams 8b99efe9 (inherited coverage)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestWebObservationBirthIsRegistered(t *testing.T) {
	ctx := context.Background()
	tc := natstest.NewTestClient(t,
		natstest.WithKV(),
		natstest.WithStreams(natstest.TestStreamConfig{Name: "ENTITY", Subjects: []string{"entity.>"}}),
	)
	client := tc.Client

	configJSON, err := json.Marshal(graphingest.DefaultConfig())
	require.NoError(t, err)
	created, err := graphingest.CreateGraphIngest(configJSON, component.Dependencies{
		NATSClient: client, PayloadRegistry: payloadbuiltins.NewTestRegistry(t),
		// graph-ingest refuses an absent deployment authority (ADR-102 d5) and
		// rejects any subject outside it, so the fixture pair must match the
		// entity IDs this file uses.
		Platform: types.PlatformMeta{Org: "acme", Platform: "ops"},
	})
	require.NoError(t, err)
	ingest := created.(*graphingest.Component)
	require.NoError(t, ingest.Initialize())
	require.NoError(t, ingest.Start(ctx))
	t.Cleanup(func() { _ = boundedStop(ingest.Stop) })
	require.NoError(t, tc.GetNativeConnection().Flush())

	publisher := agentictools.NewNATSTriplePublisher(client)
	urlEntity, canonical, err := agentic.TryWebObservationEntityID("acme", "ops", "https://example.com/gate")
	require.NoError(t, err)
	now := time.Now()
	triples := []message.Triple{{
		Subject: urlEntity, Predicate: agvocab.WebURL, Object: canonical,
		Source: "agent-http-request", Timestamp: now, Confidence: 1.0,
	}}
	require.NoError(t, publishWebObservation(ctx, publisher, urlEntity, triples))

	js, err := client.JetStream()
	require.NoError(t, err)
	kv, err := js.KeyValue(ctx, graph.BucketEntityStates)
	require.NoError(t, err)
	entry, err := kv.Get(ctx, urlEntity)
	require.NoError(t, err)
	var entity graph.EntityState
	require.NoError(t, json.Unmarshal(entry.Value(), &entity))
	assert.Equal(t, agentic.WebObservationMessageType(), entity.MessageType)
	assert.Equal(t, "agentic.web_observation.v1", entity.MessageType.Key())
}
