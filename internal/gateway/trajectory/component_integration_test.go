//go:build integration

package trajectory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/c360studio/semstreams/component"
	"github.com/c360studio/semstreams/pkg/errs"
	"github.com/c360studio/semteams/internal/natstest"
)

// testSubject differs from DefaultSubject so a reply proves the route sent on
// the configured agentic_queries port rather than the fallback constant.
const testSubject = "test.agentic.query.trajectory"

// fakeResponder answers testSubject with whatever the current subtest set and
// records every request it received.
type fakeResponder struct {
	mu       sync.Mutex
	reply    []byte
	replyErr error
	block    chan struct{}
	received [][]byte
}

// set replaces the next reply. A non-nil block holds the reply until the
// channel closes; NATS serializes a subscription's callbacks, so the subtest
// that blocks must close it before the next one runs.
func (f *fakeResponder) set(reply []byte, replyErr error, block chan struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reply, f.replyErr, f.block, f.received = reply, replyErr, block, nil
}

func (f *fakeResponder) requests() [][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]byte(nil), f.received...)
}

func (f *fakeResponder) handle(ctx context.Context, data []byte) ([]byte, error) {
	f.mu.Lock()
	f.received = append(f.received, append([]byte(nil), data...))
	reply, replyErr, block := f.reply, f.replyErr, f.block
	f.mu.Unlock()
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
		}
		return nil, errors.New("released after the caller timed out")
	}
	return reply, replyErr
}

func startRoute(t *testing.T) (*fakeResponder, string) {
	t.Helper()
	broker := natstest.New(t)
	responder := &fakeResponder{}
	sub, err := broker.Client.SubscribeForRequests(t.Context(), testSubject, responder.handle)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sub.Unsubscribe(); err != nil {
			t.Errorf("unsubscribe responder: %v", err)
		}
	})
	raw := `{"query_timeout":500000000,"ports":{"outputs":[{"name":"agentic_queries","required":true,"config":{"kind":"nats-request","subject":"` + testSubject + `"}}]}}`
	comp, err := Create(json.RawMessage(raw), component.Dependencies{NATSClient: broker.Client})
	if err != nil {
		t.Fatal(err)
	}
	gateway := comp.(*Component)
	startCtx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := gateway.Start(startCtx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.WithoutCancel(t.Context()), 5*time.Second)
		defer stopCancel()
		if err := gateway.Stop(stopCtx); err != nil {
			t.Errorf("stop gateway: %v", err)
		}
	})
	mux := http.NewServeMux()
	gateway.RegisterHTTPHandlers("/trajectory-gateway", mux)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return responder, server.URL + "/trajectory-gateway/trajectories/"
}

func get(t *testing.T, rawURL string) (int, string, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header.Get("Content-Type"), data
}

func decodeFailure(t *testing.T, data []byte) errorBody {
	t.Helper()
	var body errorBody
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		t.Fatalf("decode failure body %q: %v", data, err)
	}
	return body
}

// The oracle for every case is what the fake responder sent or received.
//
// spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Product-served trajectory route
func TestTrajectoryRouteAgainstResponder(t *testing.T) {
	responder, base := startRoute(t)

	t.Run("page returned verbatim with query forwarded", func(t *testing.T) {
		page := []byte(`{"schema_version":"v1", "loop_id":"loop-1","coverage":"observed","observed_totals":{"facts":1},"terminal_observed":true,"facts":[],"next_cursor":"next-2"}`)
		responder.set(page, nil, nil)
		status, contentType, data := get(t, base+"loop-1?limit=25&cursor=opaque%2Bcursor%3D")
		if status != http.StatusOK || contentType != "application/json" || !bytes.Equal(data, page) {
			t.Fatalf("got %d %q %s, want 200 application/json with the responder bytes %s", status, contentType, data, page)
		}
		received := responder.requests()
		if len(received) != 1 {
			t.Fatalf("responder received %d requests, want 1", len(received))
		}
		var request map[string]any
		if err := json.Unmarshal(received[0], &request); err != nil {
			t.Fatal(err)
		}
		want := map[string]any{"loopId": "loop-1", "limit": float64(25), "cursor": "opaque+cursor="}
		if len(request) != len(want) || request["loopId"] != want["loopId"] || request["limit"] != want["limit"] || request["cursor"] != want["cursor"] {
			t.Fatalf("responder received %v, want %v", request, want)
		}
	})

	t.Run("unknown loop keeps the responder message", func(t *testing.T) {
		message := "trajectory not found: loop-404"
		responder.set(nil, errs.Classified(errs.ErrorInvalid, errors.New(message)), nil)
		status, _, data := get(t, base+"loop-404")
		body := decodeFailure(t, data)
		if status != http.StatusBadRequest || body.Class != "invalid" || body.Error != message {
			t.Fatalf("got %d %+v, want 400 invalid %q", status, body, message)
		}
	})

	t.Run("transient responder failure", func(t *testing.T) {
		responder.set(nil, errs.Classified(errs.ErrorTransient, errors.New("trajectory fact storage unavailable")), nil)
		status, _, data := get(t, base+"loop-1")
		body := decodeFailure(t, data)
		if status != http.StatusServiceUnavailable || body.Class != "transient" || body.Error != "trajectory fact storage unavailable" {
			t.Fatalf("got %d %+v, want 503 transient with the responder message", status, body)
		}
	})

	t.Run("responder timeout", func(t *testing.T) {
		release := make(chan struct{})
		responder.set(nil, nil, release)
		defer close(release)
		status, _, data := get(t, base+"loop-1")
		body := decodeFailure(t, data)
		if status != http.StatusServiceUnavailable || body.Class != "transient" {
			t.Fatalf("got %d %+v, want 503 transient", status, body)
		}
	})

	for name, page := range map[string]string{
		"unknown field":    `{"schema_version":"v1","loop_id":"l","coverage":"observed","observed_totals":{},"terminal_observed":false,"facts":[],"surprise":true}`,
		"trailing value":   `{"schema_version":"v1","loop_id":"l","coverage":"observed","observed_totals":{},"terminal_observed":false,"facts":[]}{}`,
		"invalid metadata": `{"schema_version":"v0","loop_id":"l","coverage":"observed","observed_totals":{},"terminal_observed":false,"facts":[]}`,
		"missing key":      `{"schema_version":"v1","loop_id":"l","coverage":"observed","observed_totals":{},"terminal_observed":false}`,
	} {
		t.Run("invalid page: "+name, func(t *testing.T) {
			responder.set([]byte(page), nil, nil)
			status, _, data := get(t, base+"l")
			body := decodeFailure(t, data)
			if status != http.StatusBadGateway || body.Class != "fatal" || strings.Contains(string(data), "schema_version") {
				t.Fatalf("got %d %s, want 502 fatal with no page", status, data)
			}
		})
	}

	for name, path := range map[string]string{
		"empty loopId":      "",
		"non-integer limit": "loop-1?limit=ten",
	} {
		t.Run("invalid request sends nothing: "+name, func(t *testing.T) {
			responder.set([]byte(`{}`), nil, nil)
			status, _, data := get(t, base+path)
			body := decodeFailure(t, data)
			if status != http.StatusBadRequest || body.Class != "invalid" {
				t.Fatalf("got %d %+v, want 400 invalid", status, body)
			}
			if received := responder.requests(); len(received) != 0 {
				t.Fatalf("responder received %d requests, want none", len(received))
			}
		})
	}
}
