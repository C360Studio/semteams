package agenticloop_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/model"
	agenticloop "github.com/c360studio/semteams/internal/agentic/loop"
)

// carried from SemStreams 8b99efe9 (inherited coverage)
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestShippedAgenticAssembliesInheritTrajectoryPortsAndProvideEvidenceStore(t *testing.T) {
	// SemTeams's shipped flow configs; the frozen SemStreams list named files
	// that live only in the SemStreams repository. SemTeams names its loop
	// instance teams-loop.
	paths := []string{
		"configs/flow-bootstrap.json",
		"configs/e2e-flow-bootstrap.json",
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			encoded, err := os.ReadFile(filepath.Join("..", "..", "..", path))
			if err != nil {
				t.Fatal(err)
			}
			var assembly struct {
				Components map[string]struct {
					Type    string          `json:"type"`
					Name    string          `json:"name"`
					Enabled bool            `json:"enabled"`
					Config  json.RawMessage `json:"config"`
				} `json:"components"`
				ModelRegistry *model.Registry `json:"model_registry"`
			}
			if err := json.Unmarshal(encoded, &assembly); err != nil {
				t.Fatal(err)
			}

			provider, ok := assembly.Components["objectstore"]
			if !ok || !provider.Enabled || provider.Type != "storage" || provider.Name != "objectstore" {
				t.Fatalf("objectstore provider contract drift: %#v", provider)
			}
			var providerConfig struct {
				BucketName string `json:"bucket_name"`
			}
			if err := json.Unmarshal(provider.Config, &providerConfig); err != nil {
				t.Fatal(err)
			}
			if providerConfig.BucketName != "AGENT_CONTENT" {
				t.Fatalf("objectstore bucket = %q, want AGENT_CONTENT", providerConfig.BucketName)
			}

			loopConfig, ok := assembly.Components["teams-loop"]
			if !ok {
				t.Fatal("agentic-loop component missing")
			}
			var rawLoopConfig struct {
				Ports struct {
					Outputs []struct {
						Name string `json:"name"`
					} `json:"outputs"`
				} `json:"ports"`
			}
			if err := json.Unmarshal(loopConfig.Config, &rawLoopConfig); err != nil {
				t.Fatal(err)
			}
			for _, output := range rawLoopConfig.Ports.Outputs {
				if output.Name == "trajectories" {
					t.Fatal("redundant trajectories override must be absent")
				}
			}

			discoverable, err := agenticloop.NewComponent(loopConfig.Config, component.Dependencies{ModelRegistry: assembly.ModelRegistry})
			if err != nil {
				t.Fatalf("construct agentic-loop from shipped config: %v", err)
			}
			assertCanonicalTrajectoryPorts(t, discoverable)
		})
	}
}

func assertCanonicalTrajectoryPorts(t *testing.T, discoverable component.Discoverable) {
	t.Helper()
	var queryFound, factsFound bool
	for _, port := range discoverable.InputPorts() {
		if port.Name != "trajectory_query" {
			continue
		}
		facts, err := port.Facts()
		if err != nil {
			t.Fatal(err)
		}
		contract, ok := facts.Interface()
		queryFound = port.Required && facts.Kind() == component.PortKindNATSRequest &&
			len(facts.NATSSubjects()) == 1 && facts.NATSSubjects()[0] == "agentic.query.trajectory" &&
			ok && contract.Type == "agentic.query" && contract.Version == "v1"
	}
	for _, port := range discoverable.OutputPorts() {
		if port.Name != "trajectories" {
			continue
		}
		facts, err := port.Facts()
		if err != nil {
			t.Fatal(err)
		}
		contract, ok := facts.Interface()
		factsFound = port.Required && facts.Kind() == component.PortKindKVWrite &&
			facts.ResourceID() == "kv:AGENT_TRAJECTORIES" && ok &&
			contract.Type == "agentic.trajectory.fact" && contract.Version == "v1"
	}
	if !queryFound || !factsFound {
		t.Fatalf("canonical trajectory ports missing: query=%t facts=%t", queryFound, factsFound)
	}
}
