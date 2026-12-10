package agenticmodel

import (
	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/types"
)

// RegistryInterface defines the minimal interface needed for registration
type RegistryInterface interface {
	Register(component.Registration) error
}

// Register registers the agentic-model processor component with the given registry
func Register(registry RegistryInterface) error {
	return registry.Register(component.Registration{
		Name:         "agentic-model",
		Factory:      NewComponent,
		Ports:        DeclarePorts,
		Schema:       agenticModelSchema,
		Type:         types.ComponentTypeProcessor,
		Protocol:     "openai",
		Domain:       "semantic",
		Description:  "OpenAI-compatible agentic model processor with tool calling support",
		Version:      "0.1.0",
		Dependencies: []string{component.DepModelRegistry},
	})
}
