package runtimecatalog

import (
	"github.com/c360studio/semengine/payloadregistry"
	"github.com/c360studio/semteams/internal/payloadset"
)

// RegisterPayloads registers the five framework payload owners required by
// SemTeams's composed runtime. Bootstrap layers product payloads on top.
// Internal lifecycle and hierarchy births need registrations even when no
// configured port names them. All owner errors are reported; callers must
// discard the registry on error.
func RegisterPayloads(registry *payloadregistry.Registry) error {
	return payloadset.Register(registry)
}
