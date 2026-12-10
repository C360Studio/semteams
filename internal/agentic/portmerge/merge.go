// Package portmerge keeps the frozen SemStreams named port-override merge the
// absorbed agent-runtime processors decode their "ports" block with.
// SemEngine dropped component.MergePortConfig; its own processors replace the
// whole port block instead. Copied from frozen SemStreams component/ports.go
// at 8b99efe9 (MIT, internal/agentic/LICENSE).
package portmerge

import (
	"fmt"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/pkg/errs"
)

// MergePortConfig applies complete named replacements to default declarations.
// Inputs and outputs are independent, ordering is stable, and returned data is
// cloned. An override naming no default port, a duplicate name, or an override
// of another port kind is refused.
func MergePortConfig(defaults, overrides component.PortConfig) (component.PortConfig, error) {
	inputs, err := mergePortDirection(defaults.Inputs, overrides.Inputs, component.DirectionInput)
	if err != nil {
		return component.PortConfig{}, err
	}
	outputs, err := mergePortDirection(defaults.Outputs, overrides.Outputs, component.DirectionOutput)
	if err != nil {
		return component.PortConfig{}, err
	}
	return component.PortConfig{Inputs: inputs, Outputs: outputs}, nil
}

func definitionFromPort(port component.Port) component.PortDefinition {
	return component.PortDefinition{
		Name:        port.Name,
		Required:    port.Required,
		Description: port.Description,
		External:    port.External,
		Config:      port.Config,
	}
}

func mergePortDirection(
	defaults, overrides []component.PortDefinition,
	direction component.Direction,
) ([]component.PortDefinition, error) {
	defaultIndexes := make(map[string]int, len(defaults))
	result := make([]component.PortDefinition, len(defaults))
	for index, definition := range defaults {
		if _, duplicate := defaultIndexes[definition.Name]; duplicate {
			return nil, portConfigError(definition.Name, kindOf(definition.Config), "name",
				fmt.Errorf("duplicate default port name %q", definition.Name))
		}
		port, err := definition.Resolve(direction)
		if err != nil {
			return nil, err
		}
		defaultIndexes[definition.Name] = index
		result[index] = definitionFromPort(port)
	}

	seenOverrides := make(map[string]struct{}, len(overrides))
	for _, override := range overrides {
		if _, duplicate := seenOverrides[override.Name]; duplicate {
			return nil, portConfigError(override.Name, kindOf(override.Config), "name",
				fmt.Errorf("duplicate override port name %q", override.Name))
		}
		seenOverrides[override.Name] = struct{}{}
		index, found := defaultIndexes[override.Name]
		if !found {
			return nil, portConfigError(override.Name, kindOf(override.Config), "name",
				fmt.Errorf("unknown override port name %q for %s ports", override.Name, direction))
		}
		port, err := override.Resolve(direction)
		if err != nil {
			return nil, err
		}
		if port.Config.Kind() != result[index].Config.Kind() {
			return nil, portConfigError(override.Name, port.Config.Kind(), "kind",
				fmt.Errorf("override kind %q does not match default kind %q", port.Config.Kind(), result[index].Config.Kind()))
		}
		result[index] = definitionFromPort(port)
	}
	return result, nil
}

func kindOf(config component.Portable) component.PortKind {
	if config == nil {
		return ""
	}
	return config.Kind()
}

func portConfigError(name string, kind component.PortKind, field string, err error) error {
	detail := fmt.Sprintf("port %q kind %q field %q: %v", name, kind, field, err)
	return errs.WrapInvalid(err, "component", "port", detail)
}
