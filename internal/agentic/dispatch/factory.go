package agenticdispatch

import (
	"encoding/json"
	"reflect"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/internal/agentic"
)

// schema is the configuration schema for agentic-dispatch, generated from Config struct tags
var schema = component.GenerateConfigSchema(reflect.TypeOf(Config{}))

// Register registers the router component factory with the registry
func Register(registry *component.Registry) error {
	return RegisterWithToolRegistry(registry, nil)
}

// RegisterWithToolRegistry registers the agentic-dispatch factory bound to the
// shared tool registry used to resolve default_tools (manifest D2; nil for
// schema-only callers).
func RegisterWithToolRegistry(registry *component.Registry, shared agentic.ToolRegistryReader) error {
	if registry == nil {
		panic("registry cannot be nil")
	}

	return registry.Register(component.Registration{
		Name:        "agentic-dispatch",
		Type:        types.ComponentTypeProcessor,
		Protocol:    "jetstream",
		Domain:      "agentic",
		Description: "Routes user messages to agentic loops with command parsing and permissions",
		Version:     "1.0.0",
		Schema:      schema,
		Factory: func(raw json.RawMessage, deps component.Dependencies) (component.Discoverable, error) {
			return NewComponentWithToolRegistry(raw, deps, shared)
		},
		Ports:        DeclarePorts,
		Dependencies: []string{component.DepModelRegistry},
	})
}

// buildDefaultInputPorts returns the default input ports
func buildDefaultInputPorts() ([]component.Port, error) {
	defaultConfig := DefaultConfig()
	ports := make([]component.Port, 0, len(defaultConfig.Ports.Inputs))

	for _, def := range defaultConfig.Ports.Inputs {
		port, err := def.Resolve(component.DirectionInput)
		if err != nil {
			return nil, err
		}
		ports = append(ports, port)
	}

	return ports, nil
}

// buildDefaultOutputPorts returns the default output ports
func buildDefaultOutputPorts() ([]component.Port, error) {
	defaultConfig := DefaultConfig()
	ports := make([]component.Port, 0, len(defaultConfig.Ports.Outputs))

	for _, def := range defaultConfig.Ports.Outputs {
		port, err := def.Resolve(component.DirectionOutput)
		if err != nil {
			return nil, err
		}
		ports = append(ports, port)
	}

	return ports, nil
}
