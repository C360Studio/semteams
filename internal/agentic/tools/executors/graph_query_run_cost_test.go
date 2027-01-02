package executors

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/message"

	"github.com/c360studio/semteams/internal/agentic"
	agvocab "github.com/c360studio/semteams/internal/agentic/vocab"
)

const (
	pricedLoopID  = "acme.ops.agentic-loop.agent.execution.11111111-1111-4111-8111-111111111111"
	linkingLoopID = "acme.ops.agentic-loop.agent.execution.22222222-2222-4222-8222-222222222222"
	endpointID    = "acme.ops.model-registry.agent.endpoint.big"
)

func storeEntity(t *testing.T, kv *mockKVGetter, id string, kind message.Type, facts map[string]any) []byte {
	t.Helper()
	state := graph.EntityState{ID: id, MessageType: kind, UpdatedAt: time.Unix(1_700_000_000, 0).UTC()}
	for predicate, object := range facts {
		state.Triples = append(state.Triples, message.Triple{
			Subject: id, Predicate: predicate, Object: object, Source: "test", Timestamp: state.UpdatedAt, Confidence: 1,
		})
	}
	raw, err := json.Marshal(state)
	require.NoError(t, err)
	kv.Put(id, raw)
	return raw
}

func runGraphTool(t *testing.T, kv *mockKVGetter, tool string, arguments map[string]any) string {
	t.Helper()
	result, err := NewGraphQueryExecutor(kv).Execute(t.Context(), agentic.ToolCall{ID: "c", Name: tool, Arguments: arguments})
	require.NoError(t, err)
	require.Empty(t, result.Error)
	return result.Content
}

// spec: model-cost / Agents do not see run cost by default
func TestGraphToolsOmitRunCostAndModelPrices(t *testing.T) {
	kv := newMockKVGetter()
	stored := storeEntity(t, kv, pricedLoopID, agentic.LoopExecutionMessageType(), map[string]any{
		agvocab.LoopTokensIn:       71234,
		agvocab.LoopTokensCachedIn: 50321,
		agvocab.LoopTokensOut:      4567,
		agvocab.LoopCostUSD:        0.987654,
	})
	storeEntity(t, kv, endpointID, agentic.ModelEndpointMessageType(), map[string]any{
		agvocab.ModelProvider:    "gemini",
		agvocab.ModelInputPrice:  3.25,
		agvocab.ModelOutputPrice: 15.75,
	})
	storeEntity(t, kv, linkingLoopID, agentic.LoopExecutionMessageType(), map[string]any{
		agvocab.LoopParent:    pricedLoopID,
		agvocab.LoopModelUsed: endpointID,
	})
	require.Contains(t, string(stored), agvocab.LoopCostUSD, "the operator's record keeps the cost")

	for tool, arguments := range map[string][]map[string]any{
		"query_entity":    {{"entity_id": pricedLoopID}, {"entity_id": endpointID}},
		"query_entities":  {{"entity_ids": []any{pricedLoopID, endpointID}}},
		"query_neighbors": {{"entity_id": linkingLoopID}},
	} {
		t.Run(tool, func(t *testing.T) {
			content := ""
			for _, args := range arguments {
				content += runGraphTool(t, kv, tool, args)
			}
			for _, hidden := range []string{
				agvocab.LoopCostUSD, "0.987654", agvocab.ModelInputPrice, "3.25", agvocab.ModelOutputPrice, "15.75",
			} {
				require.NotContains(t, content, hidden)
			}
			for _, kept := range []string{
				agvocab.LoopTokensIn, "71234", agvocab.LoopTokensCachedIn, "50321", agvocab.LoopTokensOut, "4567",
				agvocab.ModelProvider, "gemini",
			} {
				require.Contains(t, content, kept)
			}
		})
	}
}

// spec: model-cost / Agents do not see run cost by default
func TestARecordWithoutCostIsReturnedAsStored(t *testing.T) {
	const beyondFloat64 = 9007199254740993 // 2^53 + 1
	kv := newMockKVGetter()
	stored := storeEntity(t, kv, pricedLoopID, agentic.LoopExecutionMessageType(), map[string]any{
		agvocab.LoopTokensIn: beyondFloat64,
	})
	content := runGraphTool(t, kv, "query_entity", map[string]any{"entity_id": pricedLoopID})
	require.JSONEq(t, string(stored), content)
	require.Contains(t, content, "9007199254740993")

	// With a cost to remove, the other statements still keep their digits.
	storeEntity(t, kv, pricedLoopID, agentic.LoopExecutionMessageType(), map[string]any{
		agvocab.LoopTokensIn: beyondFloat64, agvocab.LoopCostUSD: 0.5,
	})
	content = runGraphTool(t, kv, "query_entity", map[string]any{"entity_id": pricedLoopID})
	require.Contains(t, content, "9007199254740993")
	require.NotContains(t, content, agvocab.LoopCostUSD)

	_, err := withoutRunCost([]byte(`{"triples":"not a list"}`))
	require.Error(t, err, "a record that cannot be read is refused, not passed on")
}
