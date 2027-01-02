package agenticloop

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/config"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/model"

	"github.com/c360studio/semteams/internal/agentic"
	agenticmodel "github.com/c360studio/semteams/internal/agentic/model"
	agvocab "github.com/c360studio/semteams/internal/agentic/vocab"
)

// costRegistry has a priced preferred endpoint, a priced fallback and a local
// endpoint without prices behind one capability.
func costRegistry() *model.Registry {
	return &model.Registry{
		Endpoints: map[string]*model.EndpointConfig{
			"big":   {Provider: "gemini", URL: "http://big/v1", Model: "big", MaxTokens: 100_000, InputPricePer1MTokens: 3, OutputPricePer1MTokens: 15},
			"small": {Provider: "gemini", URL: "http://small/v1", Model: "small", MaxTokens: 100_000, InputPricePer1MTokens: 1, OutputPricePer1MTokens: 5},
			"local": {Provider: "ollama", URL: "http://local/v1", Model: "local", MaxTokens: 100_000},
		},
		Capabilities: map[string]*model.CapabilityConfig{
			"thinker": {Preferred: []string{"big"}, Fallback: []string{"small", "local"}},
		},
		Defaults: model.DefaultsConfig{Model: "big"},
	}
}

func cached(n int) *int { return &n }

func usageOf(in, out int, cachedIn *int) agentic.TokenUsage {
	return agentic.TokenUsage{PromptTokens: in, CompletionTokens: out, CachedTokens: cachedIn}
}

// runCostLoop runs one loop on the "thinker" capability: a tool call answered
// with the first response's usage, then a final answer with the second's. It
// returns the terminal event and the facts that the graph writer makes of it.
func runCostLoop(t *testing.T, first, second agentic.AgentResponse) (*agentic.LoopCompletedEvent, map[string]any) {
	t.Helper()
	cfg := DefaultConfig()
	cfg.CachedInputPricePer1MTokens = map[string]float64{"big": 0.3, "small": 0.1}
	h := NewMessageHandler(cfg)
	h.modelRegistry = costRegistry()

	task, err := h.HandleTask(t.Context(), TaskMessage{TaskID: "task-cost", Role: "general", Model: "thinker", Prompt: "work"})
	require.NoError(t, err)
	loopID := task.LoopID

	first.RequestID = h.loopManager.OutstandingRequest(loopID)
	first.Status = agentic.StatusToolCall
	first.Message = agentic.ChatMessage{Role: "assistant", ToolCalls: []agentic.ToolCall{{ID: "call-1", Name: "look"}}}
	_, err = h.HandleModelResponse(t.Context(), loopID, first)
	require.NoError(t, err)

	// The same answer again changes nothing: the totals asserted below count it once.
	_, err = h.HandleModelResponse(t.Context(), loopID, first)
	require.ErrorIs(t, err, errResponseAlreadyApplied)

	_, err = h.HandleToolResult(t.Context(), loopID, agentic.ToolResult{CallID: "call-1", Name: "look", Content: "found", RequestID: first.RequestID})
	require.NoError(t, err)

	second.RequestID = h.loopManager.OutstandingRequest(loopID)
	// The component names the request in the record when it publishes it.
	require.NoError(t, h.loopManager.SetPublishedRequest(loopID, second.RequestID))
	second.Status = agentic.StatusComplete
	second.Message = agentic.ChatMessage{Role: "assistant", Content: "done"}
	result, err := h.HandleModelResponse(t.Context(), loopID, second)
	require.NoError(t, err)
	require.NotNil(t, result.CompletionState)

	facts := map[string]any{}
	for _, tr := range buildLoopCompletionTriples("acme.ops.agentic-loop.agent.execution."+loopID, result.CompletionState, "", false) {
		facts[tr.Predicate] = tr.Object
	}
	return result.CompletionState, facts
}

// spec: model-cost / A loop's cost follows the provider's reported usage
func TestLoopCostSumsEachCallAtTheEndpointThatAnswered(t *testing.T) {
	tests := []struct {
		name     string
		first    agentic.AgentResponse
		second   agentic.AgentResponse
		wantCost float64 // 0: no cost fact
	}{
		{
			name:   "the fallback answers the second call",
			first:  agentic.AgentResponse{Endpoint: "big", TokenUsage: usageOf(10_000, 1_000, nil)},
			second: agentic.AgentResponse{Endpoint: "small", TokenUsage: usageOf(20_000, 2_000, nil)},
			// big 0.030 + 0.015, small 0.020 + 0.010
			wantCost: 0.075,
		},
		{
			name:   "each endpoint has its own cached price",
			first:  agentic.AgentResponse{Endpoint: "big", TokenUsage: usageOf(10_000, 1_000, cached(8_000))},
			second: agentic.AgentResponse{Endpoint: "small", TokenUsage: usageOf(20_000, 2_000, cached(10_000))},
			// big 0.006 + 0.0024 + 0.015, small 0.010 + 0.001 + 0.010
			wantCost: 0.0444,
		},
		{
			name:     "a call without a price leaves no cost",
			first:    agentic.AgentResponse{Endpoint: "big", TokenUsage: usageOf(10_000, 1_000, nil)},
			second:   agentic.AgentResponse{Endpoint: "local", TokenUsage: usageOf(20_000, 2_000, nil)},
			wantCost: 0,
		},
		{
			name:     "a response that names no endpoint is charged at the preferred one",
			first:    agentic.AgentResponse{TokenUsage: usageOf(10_000, 1_000, nil)},
			second:   agentic.AgentResponse{TokenUsage: usageOf(20_000, 2_000, nil)},
			wantCost: 0.135,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			event, facts := runCostLoop(t, tc.first, tc.second)
			require.Equal(t, 30_000, facts[agvocab.LoopTokensIn])
			require.Equal(t, 3_000, facts[agvocab.LoopTokensOut])
			require.InDelta(t, tc.wantCost, event.CostUSD, 1e-9)
			if tc.wantCost == 0 {
				require.NotContains(t, facts, agvocab.LoopCostUSD, "a sum without one call would read too low")
				return
			}
			require.InDelta(t, tc.wantCost, facts[agvocab.LoopCostUSD], 1e-9)
		})
	}
}

// An answer without tokens still counts as a call: here the unpriced endpoint
// answered, so the sum of the priced calls is not the loop's cost.
//
// spec: model-cost / A loop's cost follows the provider's reported usage
func TestAnUnpricedAnswerWithoutUsageLeavesNoCost(t *testing.T) {
	event, facts := runCostLoop(t,
		agentic.AgentResponse{Endpoint: "big", TokenUsage: usageOf(10_000, 1_000, nil)},
		agentic.AgentResponse{Endpoint: "local"})
	require.Zero(t, event.CostUSD)
	require.NotContains(t, facts, agvocab.LoopCostUSD)
	require.Equal(t, 10_000, facts[agvocab.LoopTokensIn])
}

// A failed call is an answer too.
//
// spec: model-cost / A loop's cost follows the provider's reported usage
func TestAnUnpricedErrorWithoutUsageLeavesNoCost(t *testing.T) {
	c, bucket, loopID, _ := timedOutLoopWithASupersededRequest(t)
	require.NoError(t, c.handler.loopManager.SetTimeout(loopID, time.Hour))
	c.handler.modelRegistry = costRegistry()
	_, err := c.handler.trajectoryManager.startTrajectory(loopID)
	require.NoError(t, err)
	cost := 0.045
	_, err = c.handler.trajectoryManager.addStep(loopID, agentic.TrajectoryStep{
		Timestamp: time.Now(), StepType: "model_call", TokensIn: 10_000, TokensOut: 1_000, CostUSD: &cost,
	})
	require.NoError(t, err)

	payload := &agentic.AgentResponse{
		RequestID: c.handler.loopManager.OutstandingRequest(loopID), Status: agentic.StatusError,
		Endpoint: "local", Error: "no model loaded",
	}
	data, err := json.Marshal(message.NewBaseMessage(payload.Schema(), payload, "test"))
	require.NoError(t, err)
	c.handleResponseMessage(t.Context(), data)

	failure := markerFailure(t, bucket, loopID)
	require.Equal(t, 10_000, failure.TokensIn)
	require.Zero(t, failure.CostUSD)
	for _, tr := range buildLoopFailureTriples("acme.ops.agentic-loop.agent.execution."+loopID, &failure, "", false) {
		require.NotEqual(t, agvocab.LoopCostUSD, tr.Predicate)
	}
}

// spec: model-cost / Cached input is counted and priced apart
func TestAReportedZeroOfAnAnswerWithoutTokensIsKept(t *testing.T) {
	event, facts := runCostLoop(t,
		agentic.AgentResponse{Endpoint: "big", TokenUsage: usageOf(10_000, 1_000, nil)},
		agentic.AgentResponse{Endpoint: "big", TokenUsage: usageOf(0, 0, cached(0))})
	require.Equal(t, cached(0), event.TokensCachedIn)
	require.Equal(t, 0, facts[agvocab.LoopTokensCachedIn])
	require.InDelta(t, 0.045, facts[agvocab.LoopCostUSD], 1e-9)
}

// spec: model-cost / Cached input is counted and priced apart
func TestReportedCachedCountsAreSummed(t *testing.T) {
	tests := []struct {
		name          string
		first, second *int
		want          *int
	}{
		{"both reported", cached(4_000), cached(6_000), cached(10_000)},
		{"one reported", cached(4_000), nil, cached(4_000)},
		{"a reported zero and a missing count", cached(0), nil, cached(0)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			event, facts := runCostLoop(t,
				agentic.AgentResponse{Endpoint: "big", TokenUsage: usageOf(10_000, 1_000, tc.first)},
				agentic.AgentResponse{Endpoint: "big", TokenUsage: usageOf(10_000, 1_000, tc.second)})
			require.Equal(t, tc.want, event.TokensCachedIn)
			require.Equal(t, *tc.want, facts[agvocab.LoopTokensCachedIn])
		})
	}
}

// spec: model-cost / Cached input is counted and priced apart
func TestNoCachedCountReportedLeavesNoFact(t *testing.T) {
	event, facts := runCostLoop(t,
		agentic.AgentResponse{Endpoint: "big", TokenUsage: usageOf(10_000, 1_000, nil)},
		agentic.AgentResponse{Endpoint: "big", TokenUsage: usageOf(10_000, 1_000, nil)})
	require.Nil(t, event.TokensCachedIn)
	require.NotContains(t, facts, agvocab.LoopTokensCachedIn)
	require.InDelta(t, 0.09, facts[agvocab.LoopCostUSD], 1e-9) // 20k * 3 + 2k * 15

	raw, err := json.Marshal(event)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "tokens_cached_in")
}

// spec: model-cost / Cached input is counted and priced apart
func TestCallCostWithoutACachedPrice(t *testing.T) {
	got := callCost(costRegistry(), nil, "big", usageOf(10_000, 0, cached(10_000)))
	require.NotNil(t, got)
	require.InDelta(t, 0.03, *got, 1e-9, "cached input without a cached price is charged at the input price")

	half := costRegistry()
	half.Endpoints["big"].OutputPricePer1MTokens = 0
	require.Nil(t, callCost(half, nil, "big", usageOf(10, 10, nil)), "one missing price makes the cost unknown")
	half = costRegistry()
	half.Endpoints["big"].InputPricePer1MTokens = 0
	require.Nil(t, callCost(half, nil, "big", usageOf(10, 10, nil)))
	require.Nil(t, callCost(costRegistry(), nil, "gone", usageOf(10, 10, nil)))
	require.Nil(t, callCost(nil, nil, "big", usageOf(10, 10, nil)))
}

// The evicted tokens of a compaction were billed by earlier calls. Both step
// kinds are left out, and neither makes the cost unknown.
//
// spec: model-cost / A loop's cost follows the provider's reported usage
func TestCompactionStepsAddNoTokensOrCost(t *testing.T) {
	cost := 0.25
	for _, kind := range []string{"context_compaction", "context_compaction_retry"} {
		traj := agentic.NewTrajectory("loop")
		traj.AddStep(agentic.TrajectoryStep{Timestamp: time.Now(), StepType: "model_call", TokensIn: 100, TokensOut: 10, CostUSD: &cost})
		traj.AddStep(agentic.TrajectoryStep{Timestamp: time.Now(), StepType: kind, TokensIn: 9_000, TokensOut: 500})
		require.Equal(t, 100, traj.TotalTokensIn, kind)
		require.Equal(t, 10, traj.TotalTokensOut, kind)
		require.InDelta(t, 0.25, traj.Cost(), 1e-9, kind)
	}
}

// spec: model-cost / The call that ends a loop is counted
func TestTheCallThatEndsALoopIsCounted(t *testing.T) {
	response := func(requestID string) []byte {
		payload := &agentic.AgentResponse{
			RequestID: requestID, Status: agentic.StatusComplete, Endpoint: "big",
			Message:    agentic.ChatMessage{Role: "assistant", Content: "late"},
			TokenUsage: usageOf(10_000, 1_000, cached(5_000)),
		}
		data, err := json.Marshal(message.NewBaseMessage(payload.Schema(), payload, "test"))
		require.NoError(t, err)
		return data
	}
	for _, limit := range []string{"timeout", "max_iterations"} {
		t.Run(limit, func(t *testing.T) {
			c, bucket, loopID, _ := timedOutLoopWithASupersededRequest(t)
			c.handler.modelRegistry = costRegistry()
			c.handler.config.CachedInputPricePer1MTokens = map[string]float64{"big": 0.3}
			_, err := c.handler.trajectoryManager.startTrajectory(loopID)
			require.NoError(t, err)
			if limit == "max_iterations" {
				require.NoError(t, c.handler.loopManager.SetTimeout(loopID, time.Hour))
				for range 4 { // the fixture's loop is at 1 of 5
					require.NoError(t, c.handler.loopManager.IncrementIteration(loopID))
				}
			}

			c.handleResponseMessage(t.Context(), response(c.handler.loopManager.OutstandingRequest(loopID)))

			failure := markerFailure(t, bucket, loopID)
			require.Equal(t, limit, failure.Reason)
			require.Equal(t, 10_000, failure.TokensIn)
			require.Equal(t, 1_000, failure.TokensOut)
			require.Equal(t, cached(5_000), failure.TokensCachedIn)
			require.InDelta(t, 0.0315, failure.CostUSD, 1e-9) // 5k * 3 + 5k * 0.3 + 1k * 15

			facts := map[string]any{}
			for _, tr := range buildLoopFailureTriples("acme.ops.agentic-loop.agent.execution."+loopID, &failure, "", false) {
				facts[tr.Predicate] = tr.Object
			}
			require.Equal(t, 5_000, facts[agvocab.LoopTokensCachedIn])
			require.InDelta(t, 0.0315, facts[agvocab.LoopCostUSD], 1e-9)
		})
	}
}

// spec: model-cost / Cached input is counted and priced apart
func TestNewComponentRefusesAWrongCachedPrice(t *testing.T) {
	tests := []struct {
		name    string
		prices  map[string]float64
		wantErr []string
	}{
		{"no endpoint", map[string]float64{"thinker": 0.1}, []string{`"thinker"`, "not an endpoint"}},
		{"negative", map[string]float64{"big": -0.1}, []string{`"big"`, "negative"}},
		{"above the input price", map[string]float64{"big": 3.01}, []string{`"big"`, "above its input price"}},
		{"valid", map[string]float64{"big": 0, "small": 1}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(map[string]any{"cached_input_price_per_1m_tokens": tc.prices})
			require.NoError(t, err)
			_, err = NewComponent(raw, component.Dependencies{ModelRegistry: costRegistry()})
			if tc.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			for _, want := range tc.wantErr {
				require.ErrorContains(t, err, want)
			}
		})
	}
}

// Three spellings of a price, in the shipped configuration: left out means the
// input price, 0 means free, and null is refused instead of read as free.
//
// spec: model-cost / Cached input is counted and priced apart
func TestOmittedZeroAndNullCachedPrice(t *testing.T) {
	usage := usageOf(200_000, 100_000, cached(150_000))
	registry := costRegistry()
	for raw, want := range map[string]float64{
		`{"cached_input_price_per_1m_tokens":{}}`:        2.1,  // 200k * 3 + 100k * 15
		`{"cached_input_price_per_1m_tokens":{"big":0}}`: 1.65, // 50k * 3 + 100k * 15
	} {
		built, err := NewComponent([]byte(raw), component.Dependencies{ModelRegistry: registry})
		require.NoError(t, err, raw)
		got := callCost(registry, built.(*Component).config.CachedInputPricePer1MTokens, "big", usage)
		require.NotNil(t, got, raw)
		require.InDelta(t, want, *got, 1e-9, raw)
	}
	_, err := NewComponent([]byte(`{"cached_input_price_per_1m_tokens":{"big":null}}`), component.Dependencies{ModelRegistry: registry})
	require.ErrorContains(t, err, `endpoint "big" has the price null`)
}

// The expected sums were computed from the same records by a separate script
// (the change's design, Context); the second is also what the spending guard
// of that run counted. They do not come from this code.
//
// spec: model-cost / A loop's cost follows the provider's reported usage
func TestRecordedUsageOfTwoRealRuns(t *testing.T) {
	raw, err := os.ReadFile("../../../configs/flow-bootstrap.json")
	require.NoError(t, err)
	shipped, err := config.NewLoader().LoadFromBytes(raw)
	require.NoError(t, err)
	var loopConfig Config
	require.NoError(t, json.Unmarshal(shipped.Components["teams-loop"].Config, &loopConfig))

	endpointOf := map[string]string{}
	for name, ep := range shipped.ModelRegistry.Endpoints {
		endpointOf[ep.Model] = name
	}

	var usage json.RawMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"id":"c","object":"chat.completion","choices":[{"index":0,`+
			`"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":%s}`, usage)
	}))
	t.Cleanup(srv.Close)
	clients := map[string]*agenticmodel.Client{}
	for _, name := range endpointOf {
		ep := *shipped.ModelRegistry.Endpoints[name]
		if ep.Provider != "gemini" {
			continue
		}
		ep.URL, ep.APIKeyEnv = srv.URL, ""
		client, err := agenticmodel.NewClient(&ep)
		require.NoError(t, err)
		client.SetAdapter(agenticmodel.AdapterFor(ep.Provider))
		clients[name] = client
	}

	for run, want := range map[string]struct {
		calls int
		usd   float64
	}{
		"pulse-beta1":   {28, 0.4827},
		"pulse-beta1-b": {37, 0.7953},
	} {
		t.Run(run, func(t *testing.T) {
			file, err := os.Open("../../../docs/migrations/semengine-beta1-qualification/evidence/" + run + "/spend.jsonl")
			require.NoError(t, err)
			defer file.Close()
			calls, total := 0, 0.0
			for lines := bufio.NewScanner(file); lines.Scan(); {
				var call struct {
					Model string          `json:"model"`
					Usage json.RawMessage `json:"usage"`
				}
				require.NoError(t, json.Unmarshal(lines.Bytes(), &call))
				if call.Usage == nil {
					continue // the guard refused this one, so it was not sent
				}
				usage = call.Usage
				name := endpointOf[call.Model]
				resp, err := clients[name].ChatCompletion(t.Context(), agentic.AgentRequest{
					RequestID: "r", LoopID: "l", Role: "general", Model: name,
					Messages: []agentic.ChatMessage{{Role: "user", Content: "q"}},
				})
				require.NoError(t, err)
				cost := callCost(shipped.ModelRegistry, loopConfig.CachedInputPricePer1MTokens, name, resp.TokenUsage)
				require.NotNil(t, cost, strings.TrimSpace(lines.Text()))
				calls++
				total += *cost
			}
			require.Equal(t, want.calls, calls)
			require.Less(t, math.Abs(total-want.usd), 0.0001, "total = %f", total)
		})
	}
}
