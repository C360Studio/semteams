package contract

import (
	"os"
	"testing"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/composition"
	"github.com/c360studio/semengine/config"
	"github.com/c360studio/semteams/internal/runtimecatalog"
)

// These are the two shipped compositions. The same declaration-based validator
// gates boot, so an upstream port change is caught without starting production.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Product-owned registration boundary
func TestShippedBootstrapCompositions(t *testing.T) {
	registry := component.NewRegistry()
	if err := runtimecatalog.RegisterSchemaComponents(registry); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"../../configs/flow-bootstrap.json", "../../configs/e2e-flow-bootstrap.json"} {
		t.Run(path, func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := config.NewLoader().LoadFromBytes(data)
			if err != nil {
				t.Fatal(err)
			}
			result, err := composition.Validate(registry, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Errors) != 0 {
				t.Fatalf("composition %s has errors: %+v", result.Status, result.Errors)
			}
		})
	}
}
