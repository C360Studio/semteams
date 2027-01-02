package agenticmodel

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/c360studio/semengine/model"

	"github.com/c360studio/semteams/internal/agentic"
)

// usagePath is one of the five places where a provider's usage becomes a
// TokenUsage: two backends with and without streaming, and the Responses API.
type usagePath struct {
	name        string
	wireBackend string
	stream      bool
}

var chatUsagePaths = []usagePath{
	{name: "sdk", wireBackend: ""},
	{name: "sdk-stream", wireBackend: "", stream: true},
	{name: "wire", wireBackend: "wire"},
	{name: "wire-stream", wireBackend: "wire", stream: true},
}

// usageOf serves one provider response with the given usage object on the
// path and returns what the client read from it.
func usageOf(t *testing.T, path usagePath, provider, usage string) agentic.TokenUsage {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch {
		case path.wireBackend == "responses":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"id":"r","object":"response","status":"completed","model":"m",`+
				`"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"hi"}]}],"usage":%s}`, usage)
		case path.stream:
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, `data: {"id":"c","object":"chat.completion.chunk","model":"m","choices":[{"index":0,"delta":{"role":"assistant","content":"hi"},"finish_reason":"stop"}]}`+"\n\n")
			fmt.Fprintf(w, `data: {"id":"c","object":"chat.completion.chunk","model":"m","choices":[],"usage":%s}`+"\n\n", usage)
			fmt.Fprint(w, "data: [DONE]\n\n")
		default:
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"id":"c","object":"chat.completion","model":"m",`+
				`"choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],"usage":%s}`, usage)
		}
	}))
	t.Cleanup(srv.Close)

	client, err := NewClient(&model.EndpointConfig{
		Provider: provider, URL: srv.URL, Model: "m", MaxTokens: 1000,
		WireBackend: path.wireBackend, Stream: path.stream,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	client.SetAdapter(AdapterFor(provider))
	resp, err := client.ChatCompletion(context.Background(), agentic.AgentRequest{
		RequestID: "req", LoopID: "loop", Role: "general", Model: "m",
		Messages: []agentic.ChatMessage{{Role: "user", Content: "hello"}},
	})
	if err != nil {
		t.Fatalf("ChatCompletion: %v", err)
	}
	if resp.Status != agentic.StatusComplete {
		t.Fatalf("status = %q (%s), want complete", resp.Status, resp.Error)
	}
	return resp.TokenUsage
}

// The counts are call 1 of docs/migrations/semengine-beta1-qualification/evidence/pulse-beta1-b/spend.jsonl.
//
// spec: model-cost / Thinking tokens count as output
func TestThinkingTokensCountAsOutputForGeminiOnly(t *testing.T) {
	const usage = `{"prompt_tokens":8021,"completion_tokens":68,"total_tokens":8597}`
	for _, path := range chatUsagePaths {
		for provider, want := range map[string]int{"gemini": 576, "openai": 68} {
			t.Run(path.name+"/"+provider, func(t *testing.T) {
				got := usageOf(t, path, provider, usage)
				if got.PromptTokens != 8021 || got.CompletionTokens != want {
					t.Errorf("usage = %d in, %d out; want 8021 in, %d out", got.PromptTokens, got.CompletionTokens, want)
				}
			})
		}
	}

	t.Run("a total that leaves thinking out changes nothing", func(t *testing.T) {
		got := usageOf(t, chatUsagePaths[2], "gemini", `{"prompt_tokens":100,"completion_tokens":68,"total_tokens":0}`)
		if got.CompletionTokens != 68 {
			t.Errorf("output = %d, want the reported 68", got.CompletionTokens)
		}
	})
}

// A reported zero is a measurement and a missing count is not, so the two must
// stay apart on every path. An empty details object reports nothing.
//
// spec: model-cost / Cached input is counted and priced apart
func TestCachedInputCountOnEveryPath(t *testing.T) {
	count := func(n int) *int { return &n }
	tests := []struct {
		name    string
		details string // the member that follows the token counts, empty for none
		want    *int
	}{
		{"reported", `,"%s":{"cached_tokens":60}`, count(60)},
		{"reported zero", `,"%s":{"cached_tokens":0}`, count(0)},
		{"no details", ``, nil},
		{"null details", `,"%s":null`, nil},
		{"empty details", `,"%s":{}`, nil},
		{"more than the prompt", `,"%s":{"cached_tokens":500}`, count(100)},
		{"negative", `,"%s":{"cached_tokens":-5}`, nil},
	}
	paths := append([]usagePath{{name: "responses", wireBackend: "responses"}}, chatUsagePaths...)
	for _, path := range paths {
		for _, tc := range tests {
			t.Run(path.name+"/"+tc.name, func(t *testing.T) {
				counts, member := `"prompt_tokens":100,"completion_tokens":10,"total_tokens":110`, "prompt_tokens_details"
				if path.wireBackend == "responses" {
					counts, member = `"input_tokens":100,"output_tokens":10,"total_tokens":110`, "input_tokens_details"
				}
				got := usageOf(t, path, "openai", "{"+counts+strings.Replace(tc.details, "%s", member, 1)+"}")
				if got.PromptTokens != 100 {
					t.Fatalf("prompt tokens = %d, want 100", got.PromptTokens)
				}
				switch {
				case tc.want == nil && got.CachedTokens != nil:
					t.Errorf("cached = %d, want not reported", *got.CachedTokens)
				case tc.want != nil && got.CachedTokens == nil:
					t.Errorf("cached = not reported, want %d", *tc.want)
				case tc.want != nil && *got.CachedTokens != *tc.want:
					t.Errorf("cached = %d, want %d", *got.CachedTokens, *tc.want)
				}
			})
		}
	}
}

// Two registry entries can name one URL and model with different providers. The
// first one used must not decide how the other is billed.
//
// spec: model-cost / Thinking tokens count as output
func TestProviderOfTheEndpointDecidesItsOutput(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"c","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],`+
			`"usage":{"prompt_tokens":8021,"completion_tokens":68,"total_tokens":8597}}`)
	}))
	t.Cleanup(srv.Close)
	want := map[string]int{"openai": 68, "gemini": 576}

	for _, order := range [][]string{{"openai", "gemini"}, {"gemini", "openai"}} {
		t.Run(strings.Join(order, " first, then "), func(t *testing.T) {
			c := healthChainTestComponent(t, model.NewRollingWindowBreaker(model.BreakerConfig{}))
			registry := healthChainTestRegistry()
			for provider := range want {
				registry.Endpoints[provider] = &model.EndpointConfig{
					Provider: provider, URL: srv.URL, Model: "m", MaxTokens: 1000, WireBackend: "wire", MaxConcurrent: 2,
				}
			}
			c.modelRegistry = registry
			clients := map[string]*Client{}
			for _, name := range order {
				req := agentic.AgentRequest{
					RequestID: "r", LoopID: "l", Role: "general", Model: name,
					Messages: []agentic.ChatMessage{{Role: "user", Content: "q"}},
				}
				client, _, _, endpoint, err := c.getClientForRequest(req)
				if err != nil {
					t.Fatalf("getClientForRequest(%s): %v", name, err)
				}
				resp, err := client.ChatCompletion(context.Background(), req)
				if err != nil {
					t.Fatalf("ChatCompletion(%s): %v", name, err)
				}
				if endpoint != name || resp.TokenUsage.CompletionTokens != want[name] {
					t.Errorf("%s: endpoint %q, output %d, want %d", name, endpoint, resp.TokenUsage.CompletionTokens, want[name])
				}
				clients[name] = client
			}
			if clients["openai"].throttle != clients["gemini"].throttle {
				t.Error("two clients of one URL and model must share its limits")
			}
		})
	}
}
