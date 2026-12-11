// Package payloadset owns the framework payload owners SemTeams's composed
// runtime registers. It sits below internal/runtimecatalog so absorbed
// agent-runtime packages (and their tests) can build the same registry
// without importing the catalog, which imports them.
package payloadset

import (
	"errors"
	"fmt"

	"github.com/c360studio/semengine/graph/inference"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/payloadregistry"
	"github.com/c360studio/semengine/pkg/lifecycle"
	"github.com/c360studio/semengine/storage/objectstore"
	"github.com/c360studio/semteams/internal/agentic"
)

// Register registers the five framework payload owners required by
// SemTeams's composed runtime. Internal lifecycle and hierarchy births need
// registrations even when no configured port names them. All owner errors
// are reported; callers must discard the registry on error.
func Register(registry *payloadregistry.Registry) error {
	if registry == nil {
		return errors.New("register payloads: registry cannot be nil")
	}
	owners := []struct {
		name     string
		register func(*payloadregistry.Registry) error
	}{
		{"message", message.RegisterPayloads},
		{"agentic", agentic.RegisterPayloads},
		{"storage/objectstore", objectstore.RegisterPayloads},
		{"pkg/lifecycle", lifecycle.RegisterPayloads},
		{"graph/inference", inference.RegisterPayloads},
	}
	var errs []error
	for _, owner := range owners {
		if err := owner.register(registry); err != nil {
			errs = append(errs, fmt.Errorf("register payload owner %q: %w", owner.name, err))
		}
	}
	return errors.Join(errs...)
}
