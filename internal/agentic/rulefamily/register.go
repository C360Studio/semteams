// Package rulefamily registers SemTeams's agent rule actions onto SemEngine's
// rule processor. publish_agent, the action that spawns an agent loop from a
// rule firing, left SemEngine's core (processor/rule/MIGRATION.md:107); this
// package carries it as a rule.ActionHandler, ported from frozen SemStreams
// processor/rule/actions.go at 8b99efe9 (executePublishAgent and its stamps,
// MIT, internal/agentic/LICENSE).
//
// A failed publish is returned to the rule processor and is not retried here:
// SemEngine saves the transition and does not run the action again for it
// (SemEngine processor/rule/docs/state-tracking.md:179-183). SemTeams builds no
// retry or journal of its own while semengine#24 is open (design D3, ADR-061).
package rulefamily

import (
	"errors"
	"log/slog"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/processor/rule"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/internal/agentic/agentrun"
)

// ActionTypePublishAgent is the rule action type that spawns an agent loop.
const ActionTypePublishAgent = "publish_agent"

// Config is what the publish_agent handler needs from the composition root.
type Config struct {
	// Platform is the deployment's effective authority (read after the
	// configuration manager starts). A run_scope=new run is minted under it,
	// and framework writes go only to firing entities that carry it.
	Platform types.PlatformMeta
	// Lifecycle mints run_scope=new runs. Nil makes run_scope=new fall back to
	// inherit, logged, as on the frozen pin.
	Lifecycle agentrun.MintableManager
	// Tools resolves an action's tool names to definitions. Nil leaves a
	// named tools list unresolved (task.Tools empty), logged.
	Tools agentic.ToolRegistryReader
	// Logger defaults to slog.Default().
	Logger *slog.Logger
}

// Handlers returns the product action handlers for rule.Extensions.Handlers.
func Handlers(cfg Config) map[string]rule.ActionHandler {
	return map[string]rule.ActionHandler{ActionTypePublishAgent: NewPublishAgentHandler(cfg)}
}

// Register registers SemEngine's rule processor with SemTeams's action
// handlers and lifecycle manager (SemEngine processor/rule/register.go:45).
// The lifecycle manager must be built before this call, so the rule
// processor's lifecycle actions and $entity.lifecycle.* resolve.
func Register(registry *component.Registry, cfg Config, lifecycle rule.LifecycleManager) error {
	if registry == nil {
		return errors.New("rulefamily: registry cannot be nil")
	}
	return rule.RegisterWith(registry, rule.Extensions{
		Handlers:         Handlers(cfg),
		LifecycleManager: lifecycle,
	})
}
