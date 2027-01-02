package agenticmodel

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/sashabaranov/go-openai"

	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/internal/agentic/modelwire"
)

// billedUsage turns one provider's reported counts into the tokens it bills.
//
// Google's OpenAI-compatible endpoint reports thinking only in total_tokens and
// bills it as output, so for Gemini the output is the larger of the completion
// count and the rest of the total. Other providers count reasoning inside the
// completion, and what else their totals may hold is unknown.
//
// A negative cached count reports nothing usable, and one above the prompt is
// limited to it, so that no call gets a negative charge.
func billedUsage(adapter ProviderAdapter, prompt, completion, total int, cached *int) agentic.TokenUsage {
	if _, gemini := adapter.(*GeminiAdapter); gemini {
		completion = max(completion, total-prompt)
	}
	usage := agentic.TokenUsage{PromptTokens: prompt, CompletionTokens: completion}
	if cached != nil && *cached >= 0 {
		limited := min(*cached, prompt)
		usage.CachedTokens = &limited
	}
	return usage
}

func wireUsage(adapter ProviderAdapter, usage *wire.Usage) agentic.TokenUsage {
	return billedUsage(adapter, usage.PromptTokens, usage.CompletionTokens, usage.TotalTokens,
		usage.PromptTokensDetails.Cached())
}

// The SDK decodes the cached count into a plain integer, which reads 0 for an
// empty details object as well as for a reported zero. The functions below read
// the count from the raw JSON instead.

// cachedTokensIn returns the cached count that a chat completion or chunk
// reports, or nil when it reports none.
func cachedTokensIn(raw []byte) *int {
	var body struct {
		Usage *wire.Usage `json:"usage"`
	}
	// The SDK has already accepted this JSON, and reads only its first value.
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&body); err != nil || body.Usage == nil {
		return nil
	}
	return body.Usage.PromptTokensDetails.Cached()
}

// recvChunk is the SDK's stream.Recv that also reads the chunk's cached count.
func recvChunk(stream *openai.ChatCompletionStream) (openai.ChatCompletionStreamResponse, *int, error) {
	var chunk openai.ChatCompletionStreamResponse
	raw, err := stream.RecvRaw()
	if err != nil {
		return chunk, nil, err
	}
	if err := json.Unmarshal(raw, &chunk); err != nil {
		return chunk, nil, err
	}
	if chunk.Usage == nil {
		return chunk, nil, nil
	}
	return chunk, cachedTokensIn(raw), nil
}

type bodyCopyKey struct{}

// withBodyCopy asks bodyCopyDoer to copy the response body into dst. The
// request owns dst, so concurrent requests on one client do not share it.
func withBodyCopy(ctx context.Context, dst *bytes.Buffer) context.Context {
	return context.WithValue(ctx, bodyCopyKey{}, dst)
}

// bodyCopyDoer gives the SDK its HTTP client and copies the body of a response
// for a caller that asked for it, since the SDK does not return the body.
type bodyCopyDoer struct{ client *http.Client }

func (d bodyCopyDoer) Do(req *http.Request) (*http.Response, error) {
	resp, err := d.client.Do(req)
	if err != nil {
		return resp, err
	}
	if dst, ok := req.Context().Value(bodyCopyKey{}).(*bytes.Buffer); ok {
		resp.Body = struct {
			io.Reader
			io.Closer
		}{io.TeeReader(resp.Body, dst), resp.Body}
	}
	return resp, nil
}
