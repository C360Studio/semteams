package agenticloop

import (
	"encoding/json"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/internal/agentic"
)

// Register registers the agentic-loop component factory with the registry
func Register(registry *component.Registry) error {
	return RegisterWithToolRegistry(registry, nil)
}

// RegisterWithToolRegistry registers the agentic-loop factory bound to the
// shared tool registry (manifest D2; nil for schema-only callers).
func RegisterWithToolRegistry(registry *component.Registry, shared agentic.ToolRegistryReader) error {
	if registry == nil {
		panic("registry cannot be nil")
	}

	return registry.Register(component.Registration{
		Name:        "agentic-loop",
		Type:        types.ComponentTypeProcessor,
		Protocol:    "nats",
		Domain:      "agentic",
		Description: "Orchestrates agentic loops with tool calls, state management, and trajectory tracking",
		Version:     "1.0.0",
		Schema:      schema,
		Factory: func(raw json.RawMessage, deps component.Dependencies) (component.Discoverable, error) {
			return NewComponentWithToolRegistry(raw, deps, shared)
		},
		Ports:        DeclarePorts,
		Dependencies: []string{component.DepModelRegistry},
	})
}
