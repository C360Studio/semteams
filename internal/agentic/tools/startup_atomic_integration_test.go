//go:build integration

package agentictools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/c360studio/semteams/internal/natstest"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semengine/pkg/errs"
	"github.com/nats-io/nats.go"
)

// carried from SemStreams 8b99efe9 (inherited coverage)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestStartDiscoverySubscriptionFailureIsTransientAndRestartable(t *testing.T) {
	// SemEngine's natsclient has no SetConnection seam: a client that never
	// connected stands in for the frozen nil connection.
	unconnected, err := natsclient.NewClient("nats://127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	comp := newAtomicStartTestComponent(t, unconnected, "discovery-failure")
	// The frozen test dropped the connection after the server was up, so the
	// outcome ledger was acquired before discovery failed. An unconnected
	// client fails the ledger first; stand the ledger in so the real
	// SubscribeForRequests is the step that fails.
	comp.acquireOutcomeStore = func(context.Context) (completedOutcomeStore, error) { return nil, nil }

	err = comp.Start(t.Context())
	if err == nil {
		t.Fatal("Start() succeeded without a discovery subscription")
	}
	if !errs.IsTransient(err) {
		t.Errorf("Start() error class = %v, want transient", err)
	}
	if !errors.Is(err, natsclient.ErrNotConnected) {
		t.Errorf("Start() error = %v, want errors.Is(..., ErrNotConnected)", err)
	}
	var classified *errs.ClassifiedError
	if !errors.As(err, &classified) || classified.Component != "Component" || classified.Operation != "Start" {
		t.Errorf("Start() error context = %#v, want Component/Start", classified)
	}
	if !strings.Contains(err.Error(), "subscribe to tool.list discovery") {
		t.Errorf("Start() error = %v, want discovery-subscribe context", err)
	}
	assertAtomicStartResourcesCleared(t, comp)

	if err := comp.Start(t.Context()); !errors.Is(err, errs.ErrAlreadyStarted) {
		t.Fatalf("Start() after failed one-shot start = %v, want ErrAlreadyStarted", err)
	}
	if err := boundedStop(comp.Stop); err != nil {
		t.Fatalf("Stop() after completed rollback: %v", err)
	}
}

// carried from SemStreams 8b99efe9 (inherited coverage)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestStartLaterConsumerFailureRollsBackLocallyPreservesDurableAndRestarts(t *testing.T) {
	testClient := natstest.NewTestClient(t,
		natstest.WithJetStream(),
		natstest.WithStreams(natstest.TestStreamConfig{
			Name: "AGENT", Subjects: []string{"tool.execute.>", "tool.result.>"},
		}),
	)
	comp := newAtomicStartTestComponent(t, testClient.Client, "consumer-failure")
	latePort, err := (component.PortDefinition{
		Name: "late.tool.execute",
		Config: component.JetStreamPort{
			StreamName: "LATE_AGENT",
			Subjects:   []string{"late.tool.execute.>"},
		},
		Required: true,
	}).Resolve(component.DirectionInput)
	if err != nil {
		t.Fatal(err)
	}
	comp.inputs = append(comp.inputs, latePort)

	startCtx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	err = comp.Start(startCtx)
	if err == nil {
		t.Fatal("Start() succeeded with a missing later consumer stream")
	}
	if !errs.IsTransient(err) {
		t.Errorf("Start() later-consumer error class = %v, want transient", err)
	}
	assertAtomicStartResourcesCleared(t, comp)

	if _, err := testClient.GetNativeConnection().Request("discovery.tool.list", []byte("{}"), 100*time.Millisecond); !errors.Is(err, nats.ErrNoResponders) && !errors.Is(err, nats.ErrTimeout) {
		t.Errorf("discovery request after rollback error = %v, want no responder", err)
	}
	stream, err := testClient.GetStream(t.Context(), "AGENT")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Consumer(t.Context(), "agentic-tools-tool-execute-all-consumer-failure"); err != nil {
		t.Fatalf("rollback deleted the durable consumer instead of stopping only local consumption: %v", err)
	}

	if _, err := testClient.CreateStream(t.Context(), "LATE_AGENT", []string{"late.tool.execute.>"}); err != nil {
		t.Fatal(err)
	}
	if err := comp.Start(t.Context()); !errors.Is(err, errs.ErrAlreadyStarted) {
		t.Fatalf("Start() after failed one-shot start = %v, want ErrAlreadyStarted", err)
	}
	if err := boundedStop(comp.Stop); err != nil {
		t.Fatalf("Stop() after completed rollback: %v", err)
	}
}

func newAtomicStartTestComponent(t *testing.T, client *natsclient.Client, suffix string) *Component {
	t.Helper()
	config := DefaultConfig()
	config.ConsumerNameSuffix = suffix
	rawConfig, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	discoverable, err := NewComponent(rawConfig, component.Dependencies{NATSClient: client})
	if err != nil {
		t.Fatal(err)
	}
	comp, ok := discoverable.(*Component)
	if !ok {
		t.Fatalf("NewComponent() returned %T, want *Component", discoverable)
	}
	return comp
}

func assertAtomicStartResourcesCleared(t *testing.T, comp *Component) {
	t.Helper()
	if comp.running || comp.toolListSub != nil || len(comp.consumers) != 0 {
		t.Fatalf("failed Start() leaked resources: running=%t toolListSub=%v consumers=%v",
			comp.running, comp.toolListSub != nil, comp.consumers)
	}
	if comp.Health().Healthy {
		t.Error("failed Start() reported healthy")
	}
}
