//go:build integration

package agenticmodel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/c360studio/semteams/internal/natstest"

	semcomponent "github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/model"
	"github.com/c360studio/semteams/internal/agentic"
	payloadbuiltins "github.com/c360studio/semteams/internal/payloadset/payloadsettest"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
)

const (
	providerSettlementRequestStream  = "MODEL_PROVIDER_REQUEST"
	providerSettlementResponseStream = "MODEL_PROVIDER_RESPONSE"
)

func newProviderSettlementNATS(t *testing.T) *natstest.TestClient {
	t.Helper()
	return natstest.NewTestClient(t, natstest.WithJetStream(), natstest.WithStreams(
		natstest.TestStreamConfig{Name: providerSettlementRequestStream, Subjects: []string{"agent.request.>"}},
		natstest.TestStreamConfig{Name: providerSettlementResponseStream, Subjects: []string{"agent.response.>"}},
	))
}

func newProviderSettlementComponent(
	t *testing.T,
	tc *natstest.TestClient,
	providerURL string,
	suffix string,
) *Component {
	t.Helper()
	config := Config{
		Ports: &semcomponent.PortConfig{
			Inputs: []semcomponent.PortDefinition{{
				Name: "agent.request",
				Config: semcomponent.JetStreamPort{
					StreamName: providerSettlementRequestStream,
					Subjects:   []string{"agent.request.>"},
				},
				Required: true,
			}},
			Outputs: []semcomponent.PortDefinition{{
				Name: "agent.response",
				Config: semcomponent.JetStreamPort{
					StreamName: providerSettlementResponseStream,
					Subjects:   []string{"agent.response.*"},
				},
				Required: true,
			}},
		},
		ConsumerNameSuffix: suffix,
		Timeout:            "5s",
		Retry: RetryConfig{
			MaxAttempts:         1,
			MaxRateLimitRetries: 1,
			Backoff:             "linear",
		},
	}
	encoded, err := json.Marshal(config)
	require.NoError(t, err)
	discoverable, err := NewComponent(encoded, semcomponent.Dependencies{
		NATSClient: tc.Client,
		ModelRegistry: &model.Registry{Endpoints: map[string]*model.EndpointConfig{
			"test-model": {
				URL:         providerURL,
				Model:       "test-model",
				MaxTokens:   1024,
				WireBackend: "wire",
			},
		}},
		PayloadRegistry: payloadbuiltins.NewTestRegistry(t),
	})
	require.NoError(t, err)
	return discoverable.(*Component)
}

func successfulProvider(calls *atomic.Int32) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"provider-response","object":"chat.completion",
			"choices":[{"index":0,"message":{"role":"assistant","content":"done"},"finish_reason":"stop"}],
			"usage":{"prompt_tokens":3,"completion_tokens":1}
		}`))
	}))
}

func publishProviderSettlementRequest(
	t *testing.T,
	tc *natstest.TestClient,
	requestID string,
) (*jetstream.PubAck, agentic.AgentRequest) {
	t.Helper()
	req := agentic.AgentRequest{
		RequestID: requestID,
		LoopID:    "loop-" + requestID,
		Role:      "general",
		Model:     "test-model",
		Messages:  []agentic.ChatMessage{{Role: "user", Content: "test"}},
	}
	ack, err := tc.Client.PublishToStreamWithAck(
		t.Context(), "agent.request."+requestID, encodeModelPayload(t, &req),
	)
	require.NoError(t, err)
	return ack, req
}

func publishProviderSettlementRequestForModel(
	t *testing.T,
	tc *natstest.TestClient,
	requestID string,
	modelName string,
) (*jetstream.PubAck, agentic.AgentRequest) {
	t.Helper()
	req := agentic.AgentRequest{
		RequestID: requestID,
		LoopID:    "loop-" + requestID,
		Role:      "general",
		Model:     modelName,
		Messages:  []agentic.ChatMessage{{Role: "user", Content: "test"}},
	}
	ack, err := tc.Client.PublishToStreamWithAck(
		t.Context(), "agent.request."+requestID, encodeModelPayload(t, &req),
	)
	require.NoError(t, err)
	return ack, req
}

func requireProviderSourceAck(
	t *testing.T,
	tc *natstest.TestClient,
	consumerName string,
	sequence uint64,
) {
	t.Helper()
	stream, err := tc.Client.GetStream(t.Context(), providerSettlementRequestStream)
	require.NoError(t, err)
	consumer, err := stream.Consumer(t.Context(), consumerName)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		info, infoErr := consumer.Info(t.Context())
		return infoErr == nil && info.AckFloor.Stream >= sequence && info.NumAckPending == 0
	}, 5*time.Second, 10*time.Millisecond)
}

func requireProviderSourceUnacked(
	t *testing.T,
	tc *natstest.TestClient,
	consumerName string,
	sequence uint64,
) {
	t.Helper()
	stream, err := tc.Client.GetStream(t.Context(), providerSettlementRequestStream)
	require.NoError(t, err)
	consumer, err := stream.Consumer(t.Context(), consumerName)
	require.NoError(t, err)
	info, err := consumer.Info(t.Context())
	require.NoError(t, err)
	require.Less(t, info.AckFloor.Stream, sequence)
}

// blockingRetainedResponseReader signals entry once and holds every lookup
// until release. The first lookup's error NAKs the delivery, so on a slow
// runner the redelivery can reach the same process before its subscription is
// gone and call this a second time; the close is guarded so that second call
// blocks and fails like the first instead of panicking, which the lane would
// quarantine as delivery-work failure.
type blockingRetainedResponseReader struct {
	entered     chan struct{}
	release     chan struct{}
	enteredOnce sync.Once
}

func (r *blockingRetainedResponseReader) ReadRetainedResponse(
	context.Context,
	string,
	string,
) (retainedResponseEvidence, bool, error) {
	r.enteredOnce.Do(func() { close(r.entered) })
	<-r.release
	return retainedResponseEvidence{}, false, errors.New("process replaced before retained lookup completed")
}

// TestBlockingRetainedResponseReaderToleratesARedelivery pins the harness
// guard above: a second lookup (a redelivery reaching the same process) must
// block on release and fail the same way, never panic on a closed channel.
//
// carried from SemStreams 8b99efe9 (inherited coverage)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestBlockingRetainedResponseReaderToleratesARedelivery(t *testing.T) {
	reader := &blockingRetainedResponseReader{entered: make(chan struct{}), release: make(chan struct{})}
	close(reader.release)
	for attempt := range 2 {
		require.NotPanics(t, func() {
			_, found, err := reader.ReadRetainedResponse(t.Context(), "request", "model")
			require.False(t, found)
			require.EqualError(t, err, "process replaced before retained lookup completed", "attempt %d", attempt+1)
		})
	}
	select {
	case <-reader.entered:
	default:
		t.Fatal("the first lookup did not signal entry")
	}
}

// upstream spec: semstreams agentic-model / Request delivery settles only on its own response (8b99efe9)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestIntegrationMatchingRetainedResponseSkipsProviderAndAcknowledgesSource(t *testing.T) {
	tc := newProviderSettlementNATS(t)
	var calls atomic.Int32
	provider := successfulProvider(&calls)
	defer provider.Close()

	const requestID = "matching-retained"
	retained := agentic.AgentResponse{
		RequestID: requestID,
		Status:    agentic.StatusComplete,
		Message:   agentic.ChatMessage{Role: "assistant", Content: "already committed"},
	}
	require.NoError(t, tc.Client.PublishToStream(
		t.Context(), "agent.response."+requestID, encodeModelPayload(t, &retained),
	))

	component := newProviderSettlementComponent(t, tc, provider.URL, "matching")
	require.NoError(t, component.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, boundedStop(component.Stop)) })
	ack, _ := publishProviderSettlementRequest(t, tc, requestID)

	requireProviderSourceAck(t, tc, "agentic-model-agent-request-all-matching", ack.Sequence)
	require.Zero(t, calls.Load())
}

// upstream spec: semstreams agentic-model / Model response publication is durably at-least-once (8b99efe9)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestIntegrationTypedAbsenceInvokesProviderAndPubAckPrecedesSourceAck(t *testing.T) {
	tc := newProviderSettlementNATS(t)
	var calls atomic.Int32
	provider := successfulProvider(&calls)
	defer provider.Close()

	component := newProviderSettlementComponent(t, tc, provider.URL, "absence")
	require.NoError(t, component.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, boundedStop(component.Stop)) })
	ack, req := publishProviderSettlementRequest(t, tc, "typed-absence")

	responseStream, err := tc.Client.GetStream(t.Context(), providerSettlementResponseStream)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		raw, readErr := responseStream.GetLastMsgForSubject(t.Context(), "agent.response."+req.RequestID)
		return readErr == nil && raw.Subject == "agent.response."+req.RequestID
	}, 5*time.Second, 10*time.Millisecond)
	requireProviderSourceAck(t, tc, "agentic-model-agent-request-all-absence", ack.Sequence)
	require.Equal(t, int32(1), calls.Load())
}

// upstream spec: semstreams agentic-model / Model response publication is durably at-least-once (8b99efe9)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestIntegrationProviderErrorPubAckPrecedesSourceAck(t *testing.T) {
	tc := newProviderSettlementNATS(t)
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.Error(w, "provider unavailable", http.StatusInternalServerError)
	}))
	defer provider.Close()

	component := newProviderSettlementComponent(t, tc, provider.URL, "provider-error")
	require.NoError(t, component.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, boundedStop(component.Stop)) })
	ack, req := publishProviderSettlementRequest(t, tc, "provider-error")

	responseStream, err := tc.Client.GetStream(t.Context(), providerSettlementResponseStream)
	require.NoError(t, err)
	var response agentic.AgentResponse
	decoder := payloadbuiltins.NewTestDecoder(t)
	require.Eventually(t, func() bool {
		raw, readErr := responseStream.GetLastMsgForSubject(t.Context(), "agent.response."+req.RequestID)
		if readErr != nil {
			return false
		}
		decoded, decodeErr := decoder.Decode(raw.Data)
		if decodeErr != nil {
			return false
		}
		payload, ok := decoded.Payload().(*agentic.AgentResponse)
		if !ok {
			return false
		}
		response = *payload
		return true
	}, 5*time.Second, 10*time.Millisecond)
	require.Equal(t, agentic.StatusError, response.Status)
	require.Equal(t, req.RequestID, response.RequestID)
	requireProviderSourceAck(t, tc, "agentic-model-agent-request-all-provider-error", ack.Sequence)
	require.Equal(t, int32(1), calls.Load())
}

// upstream spec: semstreams agentic-model / Request delivery settles only on its own response (8b99efe9)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestIntegrationRetainedResponseRequestIDConflictQuarantinesWithoutProvider(t *testing.T) {
	tc := newProviderSettlementNATS(t)
	var calls atomic.Int32
	provider := successfulProvider(&calls)
	defer provider.Close()

	const requestID = "correlation-conflict"
	conflict := agentic.AgentResponse{RequestID: "other-request", Status: agentic.StatusComplete}
	require.NoError(t, tc.Client.PublishToStream(
		t.Context(), "agent.response."+requestID, encodeModelPayload(t, &conflict),
	))

	component := newProviderSettlementComponent(t, tc, provider.URL, "conflict")
	require.NoError(t, component.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, boundedStop(component.Stop)) })
	ack, _ := publishProviderSettlementRequest(t, tc, requestID)

	require.Eventually(t, func() bool {
		health := component.Health()
		return !health.Healthy && health.Status == semcomponent.HealthDegraded &&
			health.LastError != "" && health.ErrorCount == 1
	}, 5*time.Second, 10*time.Millisecond)
	requireProviderSourceUnacked(t, tc, "agentic-model-agent-request-all-conflict", ack.Sequence)
	require.Zero(t, calls.Load())
}

// upstream spec: semstreams agentic-model / Request delivery settles only on its own response (8b99efe9)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestIntegrationRetainedResponseLookupFailureRetriesWithoutProvider(t *testing.T) {
	tc := newProviderSettlementNATS(t)
	var calls atomic.Int32
	provider := successfulProvider(&calls)
	defer provider.Close()

	component := newProviderSettlementComponent(t, tc, provider.URL, "lookup-failure")
	require.NoError(t, component.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, boundedStop(component.Stop)) })
	js, err := tc.Client.JetStream()
	require.NoError(t, err)
	require.NoError(t, js.DeleteStream(t.Context(), providerSettlementResponseStream))
	ack, _ := publishProviderSettlementRequest(t, tc, "lookup-failure")

	require.Eventually(t, func() bool {
		return component.Health().ErrorCount > 0
	}, 5*time.Second, 10*time.Millisecond)
	requireProviderSourceUnacked(t, tc, "agentic-model-agent-request-all-lookup-failure", ack.Sequence)
	require.Zero(t, calls.Load())
}

// upstream spec: semstreams agentic-model / Request delivery settles only on its own response (8b99efe9)
// upstream spec: semstreams agentic-model / Started markers do not claim invocation certainty (8b99efe9)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestIntegrationPreProviderReplacementSeesAbsenceAndInvokesOnce(t *testing.T) {
	tc := newProviderSettlementNATS(t)
	var calls atomic.Int32
	provider := successfulProvider(&calls)
	defer provider.Close()

	entered := make(chan struct{})
	release := make(chan struct{})
	first := newProviderSettlementComponent(t, tc, provider.URL, "pre-provider-replacement")
	first.responseEvidence = &blockingRetainedResponseReader{entered: entered, release: release}
	drainIssued := make(chan struct{})
	first.waitConsumerClosed = func(ctx context.Context, closed <-chan struct{}) error {
		close(drainIssued)
		select {
		case <-closed:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	require.NoError(t, first.Start(t.Context()))
	ack, req := publishProviderSettlementRequest(t, tc, "pre-provider-replacement")
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first process did not enter retained-response lookup")
	}

	stopDone := make(chan error, 1)
	go func() { stopDone <- first.Stop(t.Context()) }()
	select {
	case <-drainIssued:
	case <-time.After(5 * time.Second):
		t.Fatal("first delivery owner did not enter drain before lookup release")
	}
	// Drain is issued but the pull subscription unsubscribes asynchronously.
	// Until the server drops the first process's pull request, the Nak below
	// can be redelivered to that draining process, which admits it by design;
	// this harness fails that lookup too, and each re-entry spends one of the
	// three MaxDeliver attempts the replacement needs (#1375).
	sourceStream, err := tc.Client.GetStream(t.Context(), providerSettlementRequestStream)
	require.NoError(t, err)
	firstConsumer, err := sourceStream.Consumer(t.Context(), "agentic-model-agent-request-all-pre-provider-replacement")
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		info, infoErr := firstConsumer.Info(t.Context())
		return infoErr == nil && info.NumWaiting == 0
	}, 5*time.Second, 10*time.Millisecond)
	close(release)
	select {
	case stopErr := <-stopDone:
		require.NoError(t, stopErr)
	case <-time.After(5 * time.Second):
		t.Fatal("first component did not stop after lookup release")
	}
	require.Zero(t, calls.Load())
	requireProviderSourceUnacked(
		t, tc, "agentic-model-agent-request-all-pre-provider-replacement", ack.Sequence,
	)

	replacement := newProviderSettlementComponent(t, tc, provider.URL, "pre-provider-replacement")
	require.NoError(t, replacement.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, boundedStop(replacement.Stop)) })
	responseStream, err := tc.Client.GetStream(t.Context(), providerSettlementResponseStream)
	require.NoError(t, err)
	decoder := payloadbuiltins.NewTestDecoder(t)
	require.Eventually(t, func() bool {
		raw, readErr := responseStream.GetLastMsgForSubject(t.Context(), "agent.response."+req.RequestID)
		if readErr != nil {
			return false
		}
		decoded, decodeErr := decoder.Decode(raw.Data)
		if decodeErr != nil {
			return false
		}
		response, ok := decoded.Payload().(*agentic.AgentResponse)
		return ok && response.RequestID == req.RequestID
	}, 5*time.Second, 10*time.Millisecond)
	requireProviderSourceAck(
		t, tc, "agentic-model-agent-request-all-pre-provider-replacement", ack.Sequence,
	)
	require.Equal(t, int32(1), calls.Load())
}

// upstream spec: semstreams agentic-model / Model response publication is durably at-least-once (8b99efe9)
// upstream spec: semstreams agentic-model / Started markers do not claim invocation certainty (8b99efe9)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestIntegrationPostProviderPrePubAckReplacementMayInvokeAgain(t *testing.T) {
	tc := newProviderSettlementNATS(t)
	var calls atomic.Int32
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		call := calls.Add(1)
		entered <- struct{}{}
		if call == 1 {
			<-release
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"id":"replacement","object":"chat.completion","choices":[{"index":0,"message":{"role":"assistant","content":"done"},"finish_reason":"stop"}]}`)
	}))
	defer provider.Close()

	first := newProviderSettlementComponent(t, tc, provider.URL, "replacement")
	drainIssued := make(chan struct{})
	first.waitConsumerClosed = func(ctx context.Context, closed <-chan struct{}) error {
		close(drainIssued)
		select {
		case <-closed:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	require.NoError(t, first.Start(t.Context()))
	ack, req := publishProviderSettlementRequest(t, tc, "post-return-pre-puback")
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("provider was not invoked")
	}
	js, err := tc.Client.JetStream()
	require.NoError(t, err)
	require.NoError(t, js.DeleteStream(t.Context(), providerSettlementResponseStream))
	stopDone := make(chan error, 1)
	go func() { stopDone <- first.Stop(t.Context()) }()
	select {
	case <-drainIssued:
	case <-time.After(5 * time.Second):
		t.Fatal("first delivery owner did not enter drain before provider release")
	}
	close(release)
	select {
	case stopErr := <-stopDone:
		require.NoError(t, stopErr)
	case <-time.After(5 * time.Second):
		t.Fatal("first component did not stop after provider release")
	}
	requireProviderSourceUnacked(t, tc, "agentic-model-agent-request-all-replacement", ack.Sequence)

	_, err = js.CreateStream(t.Context(), jetstream.StreamConfig{
		Name:     providerSettlementResponseStream,
		Subjects: []string{"agent.response.>"},
	})
	require.NoError(t, err)
	replacement := newProviderSettlementComponent(t, tc, provider.URL, "replacement")
	require.NoError(t, replacement.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, boundedStop(replacement.Stop)) })

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("replacement provider invocation did not occur")
	}
	responseStream, err := tc.Client.GetStream(t.Context(), providerSettlementResponseStream)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		_, readErr := responseStream.GetLastMsgForSubject(t.Context(), "agent.response."+req.RequestID)
		return readErr == nil
	}, 5*time.Second, 10*time.Millisecond)
	requireProviderSourceAck(t, tc, "agentic-model-agent-request-all-replacement", ack.Sequence)
	require.Equal(t, int32(2), calls.Load())
}

// upstream spec: semstreams agentic-model / Request delivery settles only on its own response (8b99efe9)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
//
// A request naming an endpoint the registry cannot resolve fails before any
// provider call. The delivery still settles on a durable response — the error
// response is published first and the source is acked only after its PubAck —
// because a configuration error is not transient and retrying it would wedge
// the loop behind a delivery that can never succeed.
func TestIntegrationEndpointResolutionFailurePublishesErrorBeforeSourceAck(t *testing.T) {
	tc := newProviderSettlementNATS(t)
	var calls atomic.Int32
	provider := successfulProvider(&calls)
	defer provider.Close()

	component := newProviderSettlementComponent(t, tc, provider.URL, "endpoint-failure")
	require.NoError(t, component.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, boundedStop(component.Stop)) })
	ack, req := publishProviderSettlementRequestForModel(
		t, tc, "endpoint-failure", "model-that-is-not-registered")

	responseStream, err := tc.Client.GetStream(t.Context(), providerSettlementResponseStream)
	require.NoError(t, err)
	decoder := payloadbuiltins.NewTestDecoder(t)
	var response agentic.AgentResponse
	require.Eventually(t, func() bool {
		raw, readErr := responseStream.GetLastMsgForSubject(t.Context(), "agent.response."+req.RequestID)
		if readErr != nil {
			return false
		}
		decoded, decodeErr := decoder.Decode(raw.Data)
		if decodeErr != nil {
			return false
		}
		payload, ok := decoded.Payload().(*agentic.AgentResponse)
		if !ok {
			return false
		}
		response = *payload
		return true
	}, 5*time.Second, 10*time.Millisecond)
	require.Equal(t, agentic.StatusError, response.Status)
	require.Equal(t, req.RequestID, response.RequestID)
	requireProviderSourceAck(t, tc, "agentic-model-agent-request-all-endpoint-failure", ack.Sequence)
	require.Zero(t, calls.Load(), "endpoint resolution fails before any provider call")
}

// upstream spec: semstreams agentic-model / Request delivery settles only on its own response (8b99efe9)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
//
// The #1328 acceptance half that does not depend on a duplicate window: a
// second publish of the SAME deterministic RequestID, arriving as its own
// stream message with no Nats-Msg-Id dedup available, is answered from the
// retained response. The provider is called once across both deliveries. This
// is the guarantee; the server-side window is the bonus.
func TestIntegrationRepublishedRequestIDReusesRetainedResponseOutsideAnyWindow(t *testing.T) {
	tc := newProviderSettlementNATS(t)
	var calls atomic.Int32
	provider := successfulProvider(&calls)
	defer provider.Close()

	component := newProviderSettlementComponent(t, tc, provider.URL, "republished")
	require.NoError(t, component.Start(t.Context()))
	t.Cleanup(func() { require.NoError(t, boundedStop(component.Stop)) })

	const requestID = "loop-republished:req:1:0"
	firstAck, req := publishProviderSettlementRequest(t, tc, requestID)
	responseStream, err := tc.Client.GetStream(t.Context(), providerSettlementResponseStream)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		_, readErr := responseStream.GetLastMsgForSubject(t.Context(), "agent.response."+req.RequestID)
		return readErr == nil
	}, 5*time.Second, 10*time.Millisecond)
	requireProviderSourceAck(t, tc, "agentic-model-agent-request-all-republished", firstAck.Sequence)
	require.Equal(t, int32(1), calls.Load())

	// The republish carries no Nats-Msg-Id, so the server stores it as a new
	// message: the window cannot be what prevents the second provider call.
	secondAck, _ := publishProviderSettlementRequest(t, tc, requestID)
	require.Greater(t, secondAck.Sequence, firstAck.Sequence,
		"the republish must reach the stream for the retained-response rule to be what answers it")
	requireProviderSourceAck(t, tc, "agentic-model-agent-request-all-republished", secondAck.Sequence)
	require.Equal(t, int32(1), calls.Load(),
		"a redelivered request with a committed response must never call the provider again")
}
