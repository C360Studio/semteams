package agentictools

import (
	"encoding/json"
	"fmt"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/pkg/errs"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/internal/agentic"
)

// RegistryInterface defines the minimal interface needed for registration
type RegistryInterface interface {
	Register(component.Registration) error
}

// Register registers the agentic-tools processor component with the given registry
func Register(registry RegistryInterface) error {
	return RegisterWithToolRegistry(registry, nil)
}

// RegisterWithToolRegistry registers the agentic-tools factory bound to
// the shared executor registry (manifest D2; nil for schema-only callers).
func RegisterWithToolRegistry(registry RegistryInterface, shared agentic.ToolRegistryReader) error {
	if registry == nil {
		return errs.WrapInvalid(fmt.Errorf("registry cannot be nil"), "Factory", "Register", "validate registry")
	}
	return registry.Register(component.Registration{
		Name: "agentic-tools",
		Factory: func(raw json.RawMessage, deps component.Dependencies) (component.Discoverable, error) {
			return NewComponentWithToolRegistry(raw, deps, shared)
		},
		Ports:       DeclarePorts,
		Schema:      agenticToolsSchema,
		Type:        types.ComponentTypeProcessor,
		Protocol:    "tools",
		Domain:      "semantic",
		Description: "Tool executor processor with filtering and timeout support",
		Version:     "0.1.0",
	})
}
