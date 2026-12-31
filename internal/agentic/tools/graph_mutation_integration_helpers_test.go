//go:build integration

package agentictools_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/c360studio/semteams/internal/natstest"

	"github.com/stretchr/testify/require"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semengine/pkg/projection"
	graphingest "github.com/c360studio/semengine/processor/graph-ingest"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/internal/agentic/graphmutation"
	builtins "github.com/c360studio/semteams/internal/agentic/vocab"
	payloadbuiltins "github.com/c360studio/semteams/internal/payloadset/payloadsettest"
)

func startGraphIngestForMutationTest(t *testing.T, client *natsclient.Client) *graphingest.Component {
	t.Helper()

	configJSON, err := json.Marshal(graphingest.DefaultConfig())
	require.NoError(t, err)
	created, err := graphingest.CreateGraphIngest(configJSON, component.Dependencies{
		NATSClient: client, PayloadRegistry: payloadbuiltins.NewTestRegistry(t),
		// graph-ingest refuses an absent deployment authority (ADR-102 d5) and
		// rejects any subject outside it, so the fixture pair must match the entity
		// IDs this file uses.
		Platform: types.PlatformMeta{Org: "acme", Platform: "ops"},
	})
	require.NoError(t, err)

	ingest := created.(*graphingest.Component)
	require.NoError(t, ingest.Initialize())
	require.NoError(t, ingest.Start(context.Background()))
	t.Cleanup(func() { require.NoError(t, boundedStop(ingest.Stop)) })
	return ingest
}

// createEntityForMutationTest births an entity over the graph.mutation port, the
// path production writers use.
func createEntityForMutationTest(
	t *testing.T, client *natsclient.Client, entity *graph.EntityState, triples []message.Triple,
) {
	t.Helper()
	mutations, err := graphmutation.NewClient(client, 5*time.Second)
	require.NoError(t, err)
	_, err = mutations.Create(t.Context(), graph.CreateEntityRequest{Entity: entity, Triples: triples})
	require.NoError(t, err)
}

func readEntityKV(t *testing.T, client *natsclient.Client, entityID string) *graph.EntityState {
	t.Helper()

	js, err := client.JetStream()
	require.NoError(t, err)
	kv, err := js.KeyValue(context.Background(), graph.BucketEntityStates)
	require.NoError(t, err)
	entry, err := kv.Get(context.Background(), entityID)
	require.NoError(t, err)

	var entity graph.EntityState
	require.NoError(t, json.Unmarshal(entry.Value(), &entity))
	return &entity
}

func predicatesPresent(entity *graph.EntityState, predicate string) int {
	count := 0
	for _, triple := range entity.Triples {
		if triple.Predicate == predicate {
			count++
		}
	}
	return count
}

func objectsOf(entity *graph.EntityState, predicate string) []string {
	var objects []string
	for _, triple := range entity.Triples {
		if triple.Predicate != predicate {
			continue
		}
		value, ok := triple.Object.(string)
		if ok {
			objects = append(objects, value)
		}
	}
	return objects
}

func graphMutationTestClient(t *testing.T) *natsclient.Client {
	t.Helper()
	return natstest.NewTestClient(t,
		natstest.WithKV(),
		natstest.WithStreams(natstest.TestStreamConfig{Name: "ENTITY", Subjects: []string{"entity.>"}}),
	).Client
}

func newTestMutationClient(t *testing.T, client *natsclient.Client) *projection.MutationClient {
	t.Helper()

	builtins.Register()
	mutations, err := projection.NewMutationClient(projection.MutationClientConfig{
		NATS:      client,
		Contracts: payloadbuiltins.NewTestRegistry(t).Contracts(),
	})
	require.NoError(t, err)
	return mutations
}
