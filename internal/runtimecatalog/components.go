// Package runtimecatalog declares the explicit component and payload catalog
// composed by SemTeams. Bootstrap, schema generation, and contract checks share
// this catalog. Substrate components come from SemEngine; the agent runtime is
// absorbed under internal/agentic.
package runtimecatalog

import (
	"errors"
	"fmt"

	"github.com/c360studio/semengine/component"
	graphgateway "github.com/c360studio/semengine/gateway/graph-gateway"
	graphingest "github.com/c360studio/semengine/processor/graph-ingest"
	graphquery "github.com/c360studio/semengine/processor/graph-query"
	"github.com/c360studio/semengine/processor/rule"
	"github.com/c360studio/semengine/storage/objectstore"
	"github.com/c360studio/semteams/internal/agentic"
	agenticdispatch "github.com/c360studio/semteams/internal/agentic/dispatch"
	agenticloop "github.com/c360studio/semteams/internal/agentic/loop"
	agenticmodel "github.com/c360studio/semteams/internal/agentic/model"
	"github.com/c360studio/semteams/internal/agentic/rulefamily"
	agentictools "github.com/c360studio/semteams/internal/agentic/tools"
	"github.com/c360studio/semteams/internal/gateway/trajectory"
)

// Wiring binds the catalog's agent-runtime factories to the composition
// root's shared dependencies. SemEngine's component.Dependencies carries no
// tool registry and no lifecycle manager (semengine#29), so they reach the
// factories through registration (manifest D2). The zero Wiring is the
// schema-only catalog: no tools, no lifecycle manager.
type Wiring struct {
	// Tools is the shared executor registry agentic-tools executes through
	// and agentic-loop, agentic-dispatch and publish_agent list tools from.
	Tools *agentictools.ExecutorRegistry
	// Lifecycle is the rule processor's lifecycle manager, built before
	// registration (SemEngine processor/rule/register.go:29,45).
	Lifecycle rule.LifecycleManager
	// Rules configures the publish_agent handler; its Tools are taken from
	// Wiring.Tools.
	Rules rulefamily.Config
}

// RegisterSchemaComponents registers the catalog with the zero Wiring, for
// schema generation and offline composition checks.
func RegisterSchemaComponents(registry *component.Registry) error {
	return RegisterComponents(registry, Wiring{})
}

// RegisterComponents registers the 10 component factories composed by
// SemTeams's shipped bootstrap configurations, bound to wiring. It does not
// enable components. A caller must discard the registry on error;
// registration is not atomic.
func RegisterComponents(registry *component.Registry, wiring Wiring) error {
	if registry == nil {
		return errors.New("register components: registry cannot be nil")
	}
	// A nil *ExecutorRegistry must reach the factories as a nil interface.
	var tools agentic.ToolRegistryReader
	if wiring.Tools != nil {
		tools = wiring.Tools
	}
	ruleConfig := wiring.Rules
	ruleConfig.Tools = tools
	registrations := []struct {
		name     string
		register func(*component.Registry) error
	}{
		{"graph-ingest", graphingest.Register},
		{"graph-query", graphquery.Register},
		{"rule-processor", func(reg *component.Registry) error {
			return rulefamily.Register(reg, ruleConfig, wiring.Lifecycle)
		}},
		{"objectstore", objectstore.Register},
		{"agentic-loop", func(reg *component.Registry) error { return agenticloop.RegisterWithToolRegistry(reg, tools) }},
		{"agentic-model", func(reg *component.Registry) error { return agenticmodel.Register(reg) }},
		{"agentic-tools", func(reg *component.Registry) error {
			return agentictools.RegisterWithExecutorRegistry(reg, wiring.Tools)
		}},
		{"agentic-dispatch", func(reg *component.Registry) error {
			return agenticdispatch.RegisterWithToolRegistry(reg, tools)
		}},
		{"graph-gateway", graphgateway.Register},
		{"trajectory-gateway", trajectory.Register},
	}
	for _, registration := range registrations {
		if err := registration.register(registry); err != nil {
			return fmt.Errorf("register component %q: %w", registration.name, err)
		}
	}
	return nil
}
