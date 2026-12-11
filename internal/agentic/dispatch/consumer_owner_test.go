package agenticdispatch

import (
	"context"
	"sync"
	"testing"

	"github.com/c360studio/semengine/natsclient"
	"github.com/nats-io/nats.go/jetstream"
)

// Each of dispatch's three consumers names dispatch as its owner, as the
// frozen Meta().Name "router" did (SemStreams 8b99efe9
// processor/agentic-dispatch/component.go:285-291), so consumer policy metrics
// and startup logs are attributed to dispatch, not the loop (#455).
//
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestConsumersNameDispatchAsOwner(t *testing.T) {
	discoverable, err := NewComponent([]byte(`{}`), componentDependenciesForCausalTest())
	if err != nil {
		t.Fatal(err)
	}
	c := discoverable.(*Component)
	c.waitForStreamInput = func(context.Context, string) error { return nil }
	var mu sync.Mutex
	owners := map[string]string{}
	c.consumeStream = func(_ context.Context, owner natsclient.PortConsumerContext, _ natsclient.StreamConsumerConfig, _ func(context.Context, jetstream.Msg)) (jetstream.ConsumeContext, error) {
		mu.Lock()
		owners[owner.Port] = owner.Component
		mu.Unlock()
		h := &causalConsumeHandle{closed: make(chan struct{}), closedCalls: make(chan struct{}, 3)}
		close(h.closed)
		return h, nil
	}
	if err := c.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), activityTestWait)
		defer cancel()
		_ = c.Stop(ctx)
	})
	mu.Lock()
	defer mu.Unlock()
	if len(owners) != 3 {
		t.Fatalf("consumer owners = %v, want the three dispatch input ports", owners)
	}
	for port, owner := range owners {
		if owner != "router" {
			t.Errorf("port %s owner = %q, want %q", port, owner, "router")
		}
	}
}
