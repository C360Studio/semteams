package runtimecatalog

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

// RegisterPayloads registers the five framework payload owners required by
// SemTeams's composed runtime. Bootstrap layers product payloads on top.
// Internal lifecycle and hierarchy births need registrations even when no
// configured port names them. All owner errors are reported; callers must
// discard the registry on error.
func RegisterPayloads(registry *payloadregistry.Registry) error {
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
