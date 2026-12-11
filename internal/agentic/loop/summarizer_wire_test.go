package agenticloop

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/c360studio/semteams/internal/agentic"
	wire "github.com/c360studio/semteams/internal/agentic/modelwire"
)

// Donor oracle, read from frozen SemStreams 8b99efe9 graph/llm/openai_client.go:
// MaxRetries defaults to 3 (:148-150) and the loop runs attempt 0..maxRetries
// (:262), so a failing summary is tried four times before the error returns.
const donorSummaryAttempts = 4

const regionConstraint = "The deployment region must remain europe-west1."

// scriptedSummaryTransport answers each request with the next status in
// statuses (200 once the script runs out) and counts requests.
type scriptedSummaryTransport struct {
	mu       sync.Mutex
	statuses []int
	calls    int
	onCall   func(call int)
}

func (s *scriptedSummaryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	s.mu.Lock()
	s.calls++
	call := s.calls
	status := http.StatusOK
	if call <= len(s.statuses) {
		status = s.statuses[call-1]
	}
	onCall := s.onCall
	s.mu.Unlock()
	if onCall != nil {
		onCall(call)
	}
	body := `{"choices":[{"message":{"role":"assistant","content":"` + regionConstraint + `"}}]}`
	if status != http.StatusOK {
		body = `{"error":{"message":"temporarily unavailable","type":"server_error"}}`
	}
	return &http.Response{
		StatusCode: status, Header: make(http.Header),
		Body: io.NopCloser(strings.NewReader(body)), Request: req,
	}, nil
}

func (s *scriptedSummaryTransport) requests() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// compactThroughWire runs one compaction over the production summary path:
// wire.NewClient -> wireSummaryClient -> NewLLMSummarizer -> Compactor.
func compactThroughWire(t *testing.T, ctx context.Context, transport http.RoundTripper) (CompactionResult, error) {
	t.Helper()
	client, err := wire.NewClient(wire.ClientConfig{
		BaseURL:    "http://summary.invalid/v1",
		HTTPClient: &http.Client{Transport: transport, Timeout: 5 * time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	summarizer := NewLLMSummarizer(&wireSummaryClient{client: client, model: "summary-model"}, nil)
	cfg := DefaultContextConfig()
	cm := NewContextManager("summary-loop", "summary-model", cfg)
	if err := cm.AddMessage(RegionRecentHistory, agentic.ChatMessage{Role: "user", Content: regionConstraint}); err != nil {
		t.Fatal(err)
	}
	return NewCompactor(cfg, WithSummarizer(summarizer)).Compact(ctx, cm)
}

// A transient provider failure is retried as the donor client did, so the
// summary keeps the evicted content instead of the lossy stub.
//
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestWireSummaryRetriesTransientFailureAndKeepsContent(t *testing.T) {
	for _, status := range []int{http.StatusServiceUnavailable, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			transport := &scriptedSummaryTransport{statuses: []int{status}}
			result, err := compactThroughWire(t, ctx, transport)
			if err != nil {
				t.Fatal(err)
			}
			if got := transport.requests(); got != 2 {
				t.Fatalf("requests = %d, want 2 (one failure, one retry)", got)
			}
			if !strings.Contains(result.Summary, "europe-west1") {
				t.Fatalf("summary = %q, want the evicted constraint kept", result.Summary)
			}
		})
	}
}

// Exhausted retries fall back to the stub only after the donor's attempt count.
//
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestWireSummaryExhaustedRetriesFallBackAfterDonorAttempts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	statuses := make([]int, donorSummaryAttempts+2)
	for i := range statuses {
		statuses[i] = http.StatusServiceUnavailable
	}
	transport := &scriptedSummaryTransport{statuses: statuses}
	result, err := compactThroughWire(t, ctx, transport)
	if err != nil {
		t.Fatal(err)
	}
	if got := transport.requests(); got != donorSummaryAttempts {
		t.Fatalf("requests = %d, want %d", got, donorSummaryAttempts)
	}
	if result.Summary != stubSummary(0, 1) {
		t.Fatalf("summary = %q, want the stub %q", result.Summary, stubSummary(0, 1))
	}
}

// Cancelling the context during the backoff ends the retry wait at once.
//
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestWireSummaryCancellationStopsRetrying(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	statuses := make([]int, donorSummaryAttempts)
	for i := range statuses {
		statuses[i] = http.StatusServiceUnavailable
	}
	transport := &scriptedSummaryTransport{statuses: statuses, onCall: func(int) { cancel() }}
	start := time.Now()
	result, err := compactThroughWire(t, ctx, transport)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if got := transport.requests(); got != 1 {
		t.Fatalf("requests = %d, want 1 (no retry after cancellation)", got)
	}
	// The donor's remaining waits total 100+400+900ms; a wait that ignored the
	// context would take at least the first of them on its own.
	if elapsed > 90*time.Millisecond {
		t.Fatalf("compaction took %v after cancellation, want it to return at once", elapsed)
	}
	if result.Summary != stubSummary(0, 1) {
		t.Fatalf("summary = %q, want the stub after cancellation", result.Summary)
	}
}
