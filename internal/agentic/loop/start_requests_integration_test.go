//go:build integration

package agenticloop

import (
	"context"
	"slices"
	"testing"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/model"
	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/internal/natstest"
	"github.com/stretchr/testify/require"
)

// Every request Start makes to the broker runs under the start context.
//
// spec: openspec/changes/bound-startall/specs/runtime-composition/spec.md#Requirement: A stop signal bounds startup only
func TestIntegrationStartContextEndsEverySetupRequest(t *testing.T) {
	b := natstest.New(t)
	_, err := b.CreateStream(t.Context(), "AGENT", "agent.>", "tool.>")
	require.NoError(t, err)
	lost := natstest.CancelAtEachRequest(t, b, func(ctx context.Context, client *natsclient.Client) (func(context.Context) error, error) {
		d, err := NewComponent([]byte(`{}`), component.Dependencies{
			NATSClient: client, Platform: types.PlatformMeta{Org: "acme", Platform: "ops"},
			ModelRegistry: &model.Registry{Endpoints: map[string]*model.EndpointConfig{"test-model": {Model: "test-model", MaxTokens: 128000}}},
		})
		if err != nil {
			return nil, err
		}
		c := d.(*Component)
		return c.Stop, c.Start(ctx)
	})
	for _, subject := range []string{
		"$JS.API.STREAM.INFO.KV_AGENT_LOOPS",
		"$JS.API.STREAM.INFO.KV_AGENT_TRAJECTORIES",
		"$JS.API.STREAM.INFO.KV_PERSONAS",
		"$JS.API.STREAM.CREATE.KV_PERSONAS",
		"$JS.API.CONSUMER.CREATE.KV_PERSONAS",
		"$JS.API.STREAM.INFO.AGENT",
	} {
		require.True(t, slices.Contains(lost, subject), "%s was never lost; lost %v", subject, lost)
	}
}
