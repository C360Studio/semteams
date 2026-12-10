package trajectory

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/c360studio/semstreams/component"
	"github.com/c360studio/semstreams/natsclient"
	"github.com/c360studio/semstreams/pkg/errs"
	"github.com/nats-io/nats.go"
)

// validPage is a hand-written v1 page; its literal values are the oracle, not
// the agentic package constants the code under test reads.
const validPage = `{"schema_version":"v1","loop_id":"loop-1","coverage":"observed","observed_totals":{"facts":0},"terminal_observed":false,"facts":[],"next_cursor":"c2"}`

// The strict decode refuses every page shape the frozen donor refuses
// (gateway/graph-gateway/component.go:2092-2120 at 8b99efe9).
//
// spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Product-served trajectory route
func TestValidatePage(t *testing.T) {
	cases := []struct {
		name    string
		page    string
		wantErr bool
	}{
		{"valid page", validPage, false},
		{"valid page without optional next_cursor", strings.Replace(validPage, `,"next_cursor":"c2"`, "", 1), false},
		{"unknown top-level field", strings.Replace(validPage, `"facts":[]`, `"facts":[],"extra":1`, 1), true},
		{"unknown nested field", strings.Replace(validPage, `{"facts":0}`, `{"facts":0,"bogus":2}`, 1), true},
		{"trailing value", validPage + ` {}`, true},
		{"trailing garbage", validPage + `x`, true},
		{"wrong schema version", strings.Replace(validPage, `"v1"`, `"v2"`, 1), true},
		{"empty loop id", strings.Replace(validPage, `"loop-1"`, `""`, 1), true},
		{"unobserved coverage", strings.Replace(validPage, `"observed"`, `"inferred"`, 1), true},
		{"missing observed_totals", strings.Replace(validPage, `"observed_totals":{"facts":0},`, "", 1), true},
		{"missing terminal_observed", strings.Replace(validPage, `"terminal_observed":false,`, "", 1), true},
		{"missing facts", strings.Replace(validPage, `"facts":[],`, "", 1), true},
		{"not an object", `[]`, true},
		{"empty body", ``, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validatePage([]byte(tc.page))
			if (err != nil) != tc.wantErr {
				t.Fatalf("validatePage(%s) error = %v, wantErr %v", tc.page, err, tc.wantErr)
			}
		})
	}
}

// Design D2: the responder's class passes through; a transport failure is
// transient.
//
// spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Product-served trajectory route
func TestFailureStatus(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantClass  string
	}{
		{"invalid", errs.Classified(errs.ErrorInvalid, errors.New("trajectory not found: x")), 400, "invalid"},
		{"transient", errs.Classified(errs.ErrorTransient, errors.New("storage down")), 503, "transient"},
		{"fatal", errs.Classified(errs.ErrorFatal, errors.New("broken")), 502, "fatal"},
		{"wrapped invalid", fmt.Errorf("outer: %w", errs.Classified(errs.ErrorInvalid, errors.New("bad cursor"))), 400, "invalid"},
		{"nats timeout", nats.ErrTimeout, 503, "transient"},
		{"no responders", nats.ErrNoResponders, 503, "transient"},
		{"not connected", natsclient.ErrNotConnected, 503, "transient"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, class := failureStatus(tc.err)
			if status != tc.wantStatus || class != tc.wantClass {
				t.Fatalf("failureStatus(%v) = (%d, %q), want (%d, %q)", tc.err, status, class, tc.wantStatus, tc.wantClass)
			}
		})
	}
}

// newDisconnectedServer serves the route with a NATS client that never
// connected: any request that reaches NATS fails as transient (503), so a 400
// proves the route refused before sending.
func newDisconnectedServer(t *testing.T) *httptest.Server {
	t.Helper()
	client, err := natsclient.NewClient("nats://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	comp, err := Create(nil, component.Dependencies{NATSClient: client})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	comp.(*Component).RegisterHTTPHandlers("/trajectory-gateway", mux)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func getFailure(t *testing.T, method, rawURL string) (int, errorBody) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, rawURL, nil)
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
	var body errorBody
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("decode failure body %q: %v", data, err)
	}
	return resp.StatusCode, body
}

// spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Product-served trajectory route
func TestRouteRefusesInvalidRequestBeforeNATS(t *testing.T) {
	server := newDisconnectedServer(t)
	base := server.URL + "/trajectory-gateway/trajectories/"
	for name, rawURL := range map[string]string{
		"empty loopId":        base,
		"empty loopId query":  base + "?limit=5",
		"nested path":         base + "a/b",
		"encoded slash":       base + "a%2Fb",
		"non-integer limit":   base + "loop-1?limit=abc",
		"fractional limit":    base + "loop-1?limit=1.5",
		"negative limit":      base + "loop-1?limit=-1",
		"empty limit":         base + "loop-1?limit=",
		"overflowing limit":   base + "loop-1?limit=99999999999999999999",
		"whitespace in limit": base + "loop-1?limit=%201",
	} {
		t.Run(name, func(t *testing.T) {
			status, body := getFailure(t, http.MethodGet, rawURL)
			if status != http.StatusBadRequest || body.Class != "invalid" || body.Error == "" {
				t.Fatalf("GET %s = %d %+v, want 400 invalid with a message", rawURL, status, body)
			}
		})
	}
	t.Run("valid request reaches NATS", func(t *testing.T) {
		status, body := getFailure(t, http.MethodGet, base+"loop-1?limit=0&cursor=abc")
		if status != http.StatusServiceUnavailable || body.Class != "transient" {
			t.Fatalf("valid request = %d %+v, want 503 transient from the disconnected client", status, body)
		}
	})
	t.Run("non-GET method", func(t *testing.T) {
		status, body := getFailure(t, http.MethodPost, base+"loop-1")
		if status != http.StatusMethodNotAllowed || body.Class != "invalid" {
			t.Fatalf("POST = %d %+v, want 405 invalid", status, body)
		}
	})
}

// spec: openspec/changes/preswap-trajectory-gateway/specs/runtime-composition/spec.md#Requirement: Product-served trajectory route
func TestConfigSubjectFromPort(t *testing.T) {
	port := func(subject string) string {
		return fmt.Sprintf(`{"ports":{"outputs":[{"name":"agentic_queries","required":true,"config":{"kind":"nats-request","subject":%q}}]}}`, subject)
	}
	cases := []struct {
		name        string
		raw         string
		wantSubject string
		wantErr     bool
	}{
		{"omitted config falls back", ``, "agentic.query.trajectory", false},
		{"omitted ports fall back", `{"query_timeout":1000000000}`, "agentic.query.trajectory", false},
		{"configured subject wins", port("custom.trajectory"), "custom.trajectory", false},
		{"wildcard subject refused", port("agentic.query.*"), "", true},
		{"full wildcard refused", port("agentic.>"), "", true},
		{"wrong port name refused", strings.Replace(port("a.b"), "agentic_queries", "graph_queries", 1), "", true},
		{"input port refused", `{"ports":{"inputs":[{"name":"in","config":{"kind":"nats","subject":"x.y"}}]}}`, "", true},
		{"negative timeout refused", `{"query_timeout":-1}`, "", true},
		{"unknown key refused", `{"graphql_path":"/graphql"}`, "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, subject, err := resolveConfig(json.RawMessage(tc.raw))
			if (err != nil) != tc.wantErr {
				t.Fatalf("resolveConfig(%s) error = %v, wantErr %v", tc.raw, err, tc.wantErr)
			}
			if subject != tc.wantSubject {
				t.Fatalf("subject = %q, want %q", subject, tc.wantSubject)
			}
		})
	}
}
