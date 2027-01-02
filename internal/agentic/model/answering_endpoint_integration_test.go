//go:build integration

package agenticmodel

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"

	"github.com/c360studio/semengine/model"
	"github.com/c360studio/semengine/natsclient"

	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/internal/natstest"
	payloadbuiltins "github.com/c360studio/semteams/internal/payloadset/payloadsettest"
)

// The loop prices a call at the endpoint that the response names, so the
// response must name the one that answered and not the preferred one.
//
// spec: model-cost / A loop's cost follows the provider's reported usage
func TestIntegrationTheResponseNamesTheEndpointThatAnswered(t *testing.T) {
	ctx := t.Context()
	tc := natstest.NewTestClient(t, natstest.WithStreams(
		natstest.TestStreamConfig{Name: "ANSWERING_ENDPOINT", Subjects: []string{"agent.response.>"}},
	))
	// The stream answer breaks off after its usage, which makes an error
	// response that was billed.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/broken/chat/completions" {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprint(w, `data: {"id":"c","choices":[],"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}}`+"\n\n"+"data: {broken\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"id":"c","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],`+
			`"usage":{"prompt_tokens":7,"completion_tokens":3,"total_tokens":10}}`)
	}))
	t.Cleanup(srv.Close)

	policy := model.NewRollingWindowBreaker(model.BreakerConfig{})
	c := healthChainTestComponent(t, policy)
	registry := healthChainTestRegistry()
	registry.Endpoints["fallback"].URL = srv.URL
	registry.Endpoints["broken"] = &model.EndpointConfig{
		Provider: "openai", URL: srv.URL + "/broken", Model: "broken-model", MaxTokens: 8192, Stream: true,
	}
	c.modelRegistry = registry
	c.natsClient = tc.Client
	c.decoder = payloadbuiltins.NewTestDecoder(t)
	c.responseEvidence = &stubRetainedResponseReader{}
	for range 50 { // well past the breaker's threshold
		policy.RecordResult("preferred", model.Result{Kind: model.ErrorKindServerError, Latency: time.Millisecond})
	}
	require.False(t, policy.IsHealthy("preferred"))

	stream, err := tc.Client.GetStream(ctx, "ANSWERING_ENDPOINT")
	require.NoError(t, err)
	for requested, want := range map[string]struct{ endpoint, status string }{
		"fast":   {"fallback", agentic.StatusComplete},
		"broken": {"broken", agentic.StatusError},
	} {
		t.Run(requested, func(t *testing.T) {
			req := providerSettlementRequest()
			req.RequestID, req.Model = "request-"+requested, requested
			decision, err := c.handleRequest(ctx, encodeModelPayload(t, &req))
			require.NoError(t, err)
			require.Equal(t, natsclient.DeliveryDecisionAck, decision)

			consumer, err := stream.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
				FilterSubject: "agent.response." + req.RequestID, AckPolicy: jetstream.AckNonePolicy,
			})
			require.NoError(t, err)
			msg, err := consumer.Next(jetstream.FetchMaxWait(3 * time.Second))
			require.NoError(t, err)
			envelope, err := c.decoder.Decode(msg.Data())
			require.NoError(t, err)
			response, ok := envelope.Payload().(*agentic.AgentResponse)
			require.True(t, ok)
			require.Equal(t, want.status, response.Status)
			require.Equal(t, want.endpoint, response.Endpoint)
			require.Equal(t, 7, response.TokenUsage.PromptTokens)
		})
	}
}
