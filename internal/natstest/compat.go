package natstest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// This file keeps the option surface of frozen SemStreams
// natsclient.NewTestClient (natsclient/test_client.go at 8b99efe9), which
// SemEngine does not ship, over this package's digest-pinned Broker, so the
// absorbed integration tests change only the package they call. Every broker
// runs JetStream, so WithJetStream and WithKV only mark intent; the timeout
// options are accepted and ignored because startBudget bounds startup.

// TestStreamConfig names a stream TestClient creates at start.
type TestStreamConfig struct {
	Name     string
	Subjects []string
}

// TestOption configures NewTestClient.
type TestOption func(*testConfig)

type testConfig struct {
	streams   []TestStreamConfig
	kvBuckets []string
	broker    []Option
}

// WithJetStream is accepted for compatibility; every broker runs JetStream.
func WithJetStream() TestOption { return func(*testConfig) {} }

// WithKV is accepted for compatibility; every broker runs JetStream KV.
func WithKV() TestOption { return func(*testConfig) {} }

// WithFastStartup is accepted for compatibility; startBudget bounds startup.
func WithFastStartup() TestOption { return func(*testConfig) {} }

// WithTestTimeout is accepted for compatibility; startBudget bounds startup.
func WithTestTimeout(time.Duration) TestOption { return func(*testConfig) {} }

// WithStartTimeout is accepted for compatibility; startBudget bounds startup.
func WithStartTimeout(time.Duration) TestOption { return func(*testConfig) {} }

// WithKVBuckets creates the named KV buckets at start.
func WithKVBuckets(buckets ...string) TestOption {
	return func(cfg *testConfig) { cfg.kvBuckets = append(cfg.kvBuckets, buckets...) }
}

// WithStreams creates the given streams at start.
func WithStreams(streams ...TestStreamConfig) TestOption {
	return func(cfg *testConfig) { cfg.streams = append(cfg.streams, streams...) }
}

// WithTestMaxPayload sets the broker's max_payload (WithMaxPayload).
func WithTestMaxPayload(maxPayload int64) TestOption {
	return func(cfg *testConfig) { cfg.broker = append(cfg.broker, WithMaxPayload(maxPayload)) }
}

// TestClient is a Broker with the frozen test client's accessors.
type TestClient struct {
	*Broker
}

// NewTestClient starts a broker for t, creates the requested streams and
// buckets, and registers bounded cleanup.
func NewTestClient(t testing.TB, opts ...TestOption) *TestClient {
	t.Helper()
	cfg := collect(opts)
	tc := &TestClient{Broker: New(t, cfg.broker...)}
	if err := tc.setup(cfg); err != nil {
		t.Fatalf("natstest: %v", err)
	}
	return tc
}

// NewSharedTestClient starts a broker owned by the caller, for a TestMain
// shared across tests; the caller calls Terminate.
func NewSharedTestClient(opts ...TestOption) (*TestClient, error) {
	cfg := collect(opts)
	ctx, cancel := context.WithTimeout(context.Background(), startBudget)
	defer cancel()
	broker, err := startBroker(ctx, func(string, ...any) {}, cfg.broker...)
	if err != nil {
		return nil, fmt.Errorf("natstest: start shared broker: %w", err)
	}
	tc := &TestClient{Broker: broker}
	if err := tc.setup(cfg); err != nil {
		return nil, fmt.Errorf("natstest: %w", err)
	}
	return tc, nil
}

func collect(opts []TestOption) testConfig {
	var cfg testConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	return cfg
}

func (tc *TestClient) setup(cfg testConfig) error {
	ctx, cancel := context.WithTimeout(context.Background(), startBudget)
	defer cancel()
	for _, bucket := range cfg.kvBuckets {
		if _, err := tc.CreateKVBucket(ctx, bucket); err != nil {
			return fmt.Errorf("create KV bucket %s: %w", bucket, err)
		}
	}
	for _, stream := range cfg.streams {
		if _, err := tc.Broker.CreateStream(ctx, stream.Name, stream.Subjects...); err != nil {
			return fmt.Errorf("create stream %s: %w", stream.Name, err)
		}
	}
	return nil
}

// Terminate stops the broker; it is safe to call more than once.
func (tc *TestClient) Terminate() error { return tc.stop() }

// GetNativeConnection returns the underlying nats.go connection.
func (tc *TestClient) GetNativeConnection() *nats.Conn { return tc.Client.GetConnection() }

// GetKVBucket returns an existing KV bucket.
func (tc *TestClient) GetKVBucket(ctx context.Context, name string) (jetstream.KeyValue, error) {
	return tc.Client.GetKeyValueBucket(ctx, name)
}

// CreateStream creates or ensures a stream, with the frozen signature.
func (tc *TestClient) CreateStream(ctx context.Context, name string, subjects []string) (jetstream.Stream, error) {
	return tc.Broker.CreateStream(ctx, name, subjects...)
}

// GetStream returns an existing stream.
func (tc *TestClient) GetStream(ctx context.Context, name string) (jetstream.Stream, error) {
	js, err := tc.Client.JetStream()
	if err != nil {
		return nil, err
	}
	return js.Stream(ctx, name)
}
