package agentictools

import (
	"context"
	"errors"
	"testing"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/natsclient"
	"github.com/nats-io/nats.go/jetstream"
)

// The tools consumer names agentic-tools as its owner, the frozen Meta().Name
// (SemStreams 8b99efe9 processor/agentic-tools/component.go:1394), not the
// loop (#455).
//
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestConsumerNamesToolsAsOwner(t *testing.T) {
	d, err := NewComponent([]byte(`{}`), component.Dependencies{NATSClient: &natsclient.Client{}})
	if err != nil {
		t.Fatal(err)
	}
	c := d.(*Component)
	c.waitForStreamInput = func(context.Context, string) error { return nil }
	c.acquireOutcomeStore = func(context.Context) (completedOutcomeStore, error) { return nil, nil }
	c.subscribeRequests = func(context.Context, string, func(context.Context, []byte) ([]byte, error)) (requestSubscription, error) {
		return &causalRequestSub{}, nil
	}
	stop := errors.New("owner captured")
	var owner string
	c.consumeStream = func(_ context.Context, o natsclient.PortConsumerContext, _ natsclient.StreamConsumerConfig, _ func(context.Context, jetstream.Msg)) (jetstream.ConsumeContext, error) {
		owner = o.Component
		return nil, stop
	}
	if err := c.Start(t.Context()); !errors.Is(err, stop) {
		t.Fatalf("Start() = %v, want the seam's stop error", err)
	}
	if owner != "agentic-tools" {
		t.Fatalf("consumer owner = %q, want %q", owner, "agentic-tools")
	}
}
