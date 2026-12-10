// Package runtimecatalog declares the explicit component and payload catalog
// composed by SemTeams. Bootstrap, schema generation, and contract checks share
// this catalog; implementations remain in frozen SemStreams until separately
// qualified extraction or SemEngine adoption.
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
	agenticdispatch "github.com/c360studio/semteams/internal/agentic/dispatch"
	agenticloop "github.com/c360studio/semteams/internal/agentic/loop"
	agenticmodel "github.com/c360studio/semteams/internal/agentic/model"
	agentictools "github.com/c360studio/semteams/internal/agentic/tools"
	"github.com/c360studio/semteams/internal/gateway/trajectory"
)

// RegisterComponents registers the 10 component factories composed by SemTeams's
// shipped bootstrap configurations. It does not enable components. A caller
// must discard the registry on error; registration is not atomic.
func RegisterComponents(registry *component.Registry) error {
	if registry == nil {
		return errors.New("register components: registry cannot be nil")
	}
	registrations := []struct {
		name     string
		register func(*component.Registry) error
	}{
		{"graph-ingest", graphingest.Register},
		{"graph-query", graphquery.Register},
		{"rule-processor", rule.Register},
		{"objectstore", objectstore.Register},
		{"agentic-loop", agenticloop.Register},
		{"agentic-model", func(reg *component.Registry) error { return agenticmodel.Register(reg) }},
		{"agentic-tools", func(reg *component.Registry) error { return agentictools.Register(reg) }},
		{"agentic-dispatch", agenticdispatch.Register},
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
