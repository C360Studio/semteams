package contract

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"

	"github.com/c360studio/semengine/config"

	"github.com/c360studio/semteams/internal/agentic"
	agenticmodel "github.com/c360studio/semteams/internal/agentic/model"
)

// geminiEfforts lists the reasoning_effort values each shipped Gemini model
// accepts on the OpenAI-compatible endpoint, read 2026-12-31 from
// https://aistudio.google.com/docs/openai. Anything else is HTTP 400.
var geminiEfforts = map[string][]string{
	"gemini-4-neon": {"low", "medium", "high", "xhigh"},
	"gemini-helium": {"minimal", "low", "medium", "high", "xhigh"},
}

// geminiRequestFields is what the client may send. Google's Gemini 4 migration
// guides (https://aistudio.google.com/docs/whats-new-gemini-4-neon and
// /docs/whats-new-gemini-helium, read 2026-12-31) remove top_p, top_k and
// candidate_count ("n" in the OpenAI shape). They also remove temperature, but
// say an in-range value is ignored and only an out-of-range one returns 400.
var geminiRequestFields = []string{
	"model", "messages", "tools", "tool_choice", "max_tokens", "temperature", "reasoning_effort", "response_format",
}

// TestShippedGeminiEndpointsSendAcceptedParameters sends a second-turn tool
// request through every Gemini endpoint of configs/flow-bootstrap.json and
// checks the body on the wire against Google's published rules.
//
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestShippedGeminiEndpointsSendAcceptedParameters(t *testing.T) {
	data, err := os.ReadFile("../../configs/flow-bootstrap.json")
	if err != nil {
		t.Fatalf("read flow-bootstrap.json: %v", err)
	}
	cfg, err := config.NewLoader().LoadFromBytes(data)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	checked := 0
	for name, shipped := range cfg.ModelRegistry.Endpoints {
		if shipped.Provider != "gemini" {
			continue
		}
		checked++
		t.Run(name, func(t *testing.T) {
			var body []byte
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ = io.ReadAll(r.Body)
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
			}))
			defer server.Close()

			endpoint := *shipped
			endpoint.URL = server.URL
			t.Setenv(endpoint.APIKeyEnv, "test-key")
			client, err := agenticmodel.NewClient(&endpoint)
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			client.SetAdapter(agenticmodel.AdapterFor(endpoint.Provider))

			response, err := client.ChatCompletion(t.Context(), agentic.AgentRequest{
				RequestID: "gemini-params",
				Messages: []agentic.ChatMessage{
					{Role: "user", Content: "Look both up."},
					{
						Role:      "assistant",
						ToolCalls: []agentic.ToolCall{{ID: "call-1", Name: "lookup"}, {ID: "call-2", Name: "lookup"}},
						ReasoningRecords: []agentic.ReasoningRecord{{
							Provider: "google", CarrierKind: agentic.ReasoningCarrierToolCall,
							ToolCallID: "call-1", Opaque: []byte("signature-1"),
						}},
					},
					{Role: "tool", ToolCallID: "call-1", Name: "lookup", Content: "1"},
					{Role: "tool", ToolCallID: "call-2", Name: "lookup", Content: "2"},
				},
				Tools:       []agentic.ToolDefinition{{Name: "lookup", Parameters: map[string]any{"type": "object"}}},
				ToolChoice:  &agentic.ToolChoice{Mode: "required"},
				MaxTokens:   2048,
				Temperature: 0.3, // the highest value SemTeams sends: loop/summarizer.go
			})
			if err != nil || response.Status == agentic.StatusError {
				t.Fatalf("ChatCompletion: err=%v response=%+v", err, response)
			}
			if errs := geminiRequestViolations(body); len(errs) > 0 {
				t.Fatalf("request to %s breaks Google's rules: %v\n%s", endpoint.Model, errs, body)
			}
		})
	}
	if checked != 2 {
		t.Fatalf("checked %d Gemini endpoints, want gemini-flash and gemini-pro", checked)
	}
}

// TestGeminiRequestViolationsSensitivity proves the checker reports each kind
// of request Google rejects.
//
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestGeminiRequestViolationsSensitivity(t *testing.T) {
	const user = `"messages":[{"role":"user","content":"hi"}]`
	cases := map[string]string{
		"minimal effort on neon":   `{"model":"gemini-4-neon","reasoning_effort":"minimal",` + user + `}`,
		"unknown model":            `{"model":"gemini-4-helium",` + user + `}`,
		"top_k":                    `{"model":"gemini-helium","top_k":40,` + user + `}`,
		"candidate count":          `{"model":"gemini-helium","n":2,` + user + `}`,
		"temperature out of range": `{"model":"gemini-helium","temperature":2.5,` + user + `}`,
		"prefilled model turn":     `{"model":"gemini-helium","messages":[{"role":"assistant","content":"Sure,"}]}`,
		"missing signature": `{"model":"gemini-helium","messages":[{"role":"assistant","tool_calls":[{"id":"a"}]},` +
			`{"role":"tool","tool_call_id":"a"}]}`,
		"signature copied to a parallel call": `{"model":"gemini-helium","messages":[{"role":"assistant","tool_calls":[` +
			`{"id":"a","extra_content":{"google":{"thought_signature":"s"}}},` +
			`{"id":"b","extra_content":{"google":{"thought_signature":"s"}}}]},{"role":"tool","tool_call_id":"a"}]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if errs := geminiRequestViolations([]byte(body)); len(errs) != 1 {
				t.Fatalf("violations = %v, want exactly one", errs)
			}
		})
	}
}

// geminiRequestViolations reports how a chat completions body breaks the rules
// quoted above. The signature rules are from
// https://aistudio.google.com/docs/thought-signatures?generate-content=true:
// the first function call of a step must carry its signature, and one signature
// is never copied to a parallel call.
func geminiRequestViolations(body []byte) []string {
	var fields map[string]json.RawMessage
	var request struct {
		Model       string  `json:"model"`
		Effort      string  `json:"reasoning_effort"`
		Temperature float64 `json:"temperature"`
		Messages    []struct {
			Role      string `json:"role"`
			ToolCalls []struct {
				Extra struct {
					Google struct {
						Signature string `json:"thought_signature"`
					} `json:"google"`
				} `json:"extra_content"`
			} `json:"tool_calls"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &fields); err != nil {
		return []string{err.Error()}
	}
	if err := json.Unmarshal(body, &request); err != nil {
		return []string{err.Error()}
	}

	var errs []string
	for field := range fields {
		if !slices.Contains(geminiRequestFields, field) {
			errs = append(errs, fmt.Sprintf("field %q is not accepted", field))
		}
	}
	efforts, known := geminiEfforts[request.Model]
	if !known {
		errs = append(errs, fmt.Sprintf("model %q is not a documented ID", request.Model))
	} else if request.Effort != "" && !slices.Contains(efforts, request.Effort) {
		errs = append(errs, fmt.Sprintf("reasoning_effort %q is rejected by %s", request.Effort, request.Model))
	}
	if request.Temperature < 0 || request.Temperature > 2 {
		errs = append(errs, fmt.Sprintf("temperature %v is out of range", request.Temperature))
	}
	if n := len(request.Messages); n == 0 || request.Messages[n-1].Role == "assistant" {
		errs = append(errs, "the conversation ends in a model turn")
	}
	for i, message := range request.Messages {
		for j, call := range message.ToolCalls {
			signature := call.Extra.Google.Signature
			if j == 0 && signature == "" {
				errs = append(errs, fmt.Sprintf("message %d: first tool call has no signature", i))
			}
			if j > 0 && signature != "" && signature == message.ToolCalls[0].Extra.Google.Signature {
				errs = append(errs, fmt.Sprintf("message %d: signature copied to tool call %d", i, j))
			}
		}
	}
	return errs
}
