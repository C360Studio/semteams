package main

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semteams/cmd/semteams/devviaspec"
	"github.com/c360studio/semteams/cmd/semteams/research"
	"github.com/c360studio/semteams/cmd/semteams/semsource"
	"github.com/c360studio/semteams/cmd/semteams/signin"
	"github.com/c360studio/semteams/cmd/semteams/workgraph"
	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/internal/runtimecatalog"
)

// spec: openspec/specs/runtime-composition/spec.md#Requirement: Product-owned registration boundary
func TestSetupRegistriesAndManagerRegistersProductCatalog(t *testing.T) {
	componentRegistry, manager, err := setupRegistriesAndManager(runtimecatalog.Wiring{})
	if err != nil {
		t.Fatalf("setupRegistriesAndManager: %v", err)
	}
	if componentRegistry == nil {
		t.Fatal("componentRegistry is nil")
	}
	if manager == nil {
		t.Fatal("service manager is nil")
	}

	got := componentRegistry.ListFactories()
	if len(got) != 10 {
		t.Fatalf("registered factory count = %d, want 10", len(got))
	}

	wantRegistry := component.NewRegistry()
	if err := runtimecatalog.RegisterSchemaComponents(wantRegistry); err != nil {
		t.Fatalf("RegisterComponents: %v", err)
	}
	for name := range wantRegistry.ListFactories() {
		if _, ok := got[name]; !ok {
			t.Errorf("setupRegistriesAndManager missing factory %q", name)
		}
	}

}

// spec: openspec/specs/runtime-composition/spec.md#Requirement: Product-owned registration boundary
func TestProductionPayloadRegistryDecodesTypedUserResponse(t *testing.T) {
	reg, err := buildPayloadRegistry()
	if err != nil {
		t.Fatalf("build payload registry: %v", err)
	}

	response := &agentic.UserResponse{
		ResponseID:  "response-1",
		ChannelType: "web",
		ChannelID:   "channel-1",
		Type:        agentic.ResponseTypeText,
		Content:     "status report ready",
		Timestamp:   time.Now().UTC(),
	}
	encoded, err := json.Marshal(message.NewBaseMessage(response.Schema(), response, "contract-test"))
	if err != nil {
		t.Fatalf("marshal typed user response: %v", err)
	}

	decoded, err := message.NewDecoder(reg).Decode(encoded)
	if err != nil {
		t.Fatalf("decode typed user response with production registry: %v", err)
	}
	if _, ok := decoded.Payload().(*agentic.UserResponse); !ok {
		t.Fatalf("decoded payload type = %T, want *agentic.UserResponse", decoded.Payload())
	}
}

// Exercise the actual bootstrap overlay, including decoding compatibility for
// parked product families; registration alone does not activate their packs.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Product-owned registration boundary
func TestProductionPayloadRegistryDecodesProductPayloads(t *testing.T) {
	reg, err := buildPayloadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 10, 3, 12, 0, 0, 0, time.UTC)
	payloads := []message.Payload{
		&signin.PersonEntity{ID: "c360.semteams.semteams.work.person.catalog", Name: "Catalog", WrittenAt: at},
		&workgraph.Entity{ID: "c360.semteams.portfolio.work.program.catalog", Type: "program", Kind: "portfolio", Title: "Catalog", Key: "program:catalog", WroteAt: at},
		&workgraph.Entity{ID: "c360.semteams.portfolio.work.project.catalog", Type: "project", Kind: "portfolio", Title: "Catalog", Key: "project:catalog",
			PartOf: []string{"c360.semteams.portfolio.work.program.catalog"}, WroteAt: at},
		&workgraph.Entity{ID: "c360.semteams.github.work.item.github-com-1", Type: "item", Kind: "github", Title: "Catalog", Key: "a/b#1",
			URL: "https://github.com/a/b/issues/1", State: "open", PartOf: []string{"c360.semteams.portfolio.work.project.catalog"},
			Parent: "c360.semteams.github.work.item.github-com-2", BlockedBy: []string{"c360.semteams.github.work.item.github-com-3"}, WroteAt: at},
		&research.Artifact{LoopID: "research-1", Revision: 1, TestHarness: "catalog-test", ProducedAt: at},
		&devviaspec.Plan{LoopID: "research-1", Revision: 1, Goal: "catalog parity", Context: "frozen baseline", Epics: []string{"registration"}, ProducedAt: at},
		&semsource.EntityPayload{ID: "c360.semteams.source.repo.file.catalog", UpdatedAt: at},
		&semsource.StatusPayload{Status: "ready", Sources: 2, Entities: 42, Uptime: "5m0s"},
		&semsource.ManifestPayload{Namespace: "semteams", Sources: []semsource.ManifestSource{{Type: "git", Path: "/workspace", Branch: "main"}}, Timestamp: at},
		&semsource.PredicateSchemaPayload{Sources: []semsource.SourcePredicateSchema{{SourceType: "git", Predicates: []semsource.PredicateDescriptor{{Name: "source.file.path", DataType: "string", Role: "location"}}}}, Timestamp: at},
	}
	for _, payload := range payloads {
		t.Run(payload.Schema().Key(), func(t *testing.T) {
			if err := payload.Validate(); err != nil {
				t.Fatalf("invalid fixture: %v", err)
			}
			wire, err := json.Marshal(message.NewBaseMessage(payload.Schema(), payload, "contract-test"))
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := message.NewDecoder(reg).Decode(wire)
			if err != nil {
				t.Fatal(err)
			}
			if err := decoded.Validate(); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(payload, decoded.Payload()) {
				t.Errorf("decoded %#v, want %#v", decoded.Payload(), payload)
			}
		})
	}
}
