package emitautoresearchbaseline

import (
	"context"
	"log/slog"
	"sync"
	"testing"

	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/internal/agentic"
)

func platform() types.PlatformMeta {
	return types.PlatformMeta{Org: "c360", Platform: "ops"}
}

type fakePub struct {
	mu      sync.Mutex
	triples []message.Triple
}

func (f *fakePub) Append(_ context.Context, ts []message.Triple) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.triples = append(f.triples, ts...)
	return nil
}

func (f *fakePub) find(pred string) (any, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, t := range f.triples {
		if t.Predicate == pred {
			return t.Object, true
		}
	}
	return nil, false
}

func baseArgs() map[string]any {
	return map[string]any{
		"command":              "task test:integration",
		"surface":              "test/, Taskfile.yml",
		"cap":                  float64(10),
		"metric_parser":        "last line matching ^Total time: ([0-9.]+)s$",
		"baseline_value":       float64(123.4),
		"baseline_pass":        true,
		"baseline_stdout_tail": "Total time: 123.4s",
	}
}

func runMetadata() map[string]any {
	return map[string]any{
		agentic.MetadataKeyRelatedLoops: map[string]any{
			"run-loop-entity-id": "c360.ops.agentic-loop.agent.execution.coord-1",
			"autoresearch-run":   "coord-1",
		},
	}
}

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestExecutor_Happy(t *testing.T) {
	pub := &fakePub{}
	e := NewExecutor(pub, platform(), slog.Default())
	res, _ := e.Execute(context.Background(), agentic.ToolCall{
		ID: "c1", Name: ToolName, Arguments: baseArgs(), Metadata: runMetadata(),
	})
	if res.Error != "" {
		t.Fatalf("unexpected error: %s", res.Error)
	}

	// ADR-053 Phase 3a: the run entity id is derived from the run loop id
	// (autoresearch-run="coord-1") via TryChainExecutionEntityID, NOT taken
	// verbatim from run-loop-entity-id. So the subject is the chain.execution
	// entity, not the coordinator's agentic-loop entity.
	wantSubject := "c360.ops.chain.agent.execution.coord-1"
	for _, tr := range pub.triples {
		if tr.Subject != wantSubject {
			t.Errorf("subject = %q, want %q", tr.Subject, wantSubject)
		}
	}

	// The reconcile-mode run-projection predicates belong to the rules
	// (rule 02 seeds them): a SemEngine reconcile replaces only its writer's
	// statements, so a seed under this tool's source could never be cleared.
	for _, owned := range []string{
		"autoresearch.run.status", "autoresearch.iteration.pending",
		"autoresearch.best.value", "autoresearch.best.experiment-id",
	} {
		if v, ok := pub.find(owned); ok {
			t.Errorf("%s = %v stamped by the tool; rules own it", owned, v)
		}
	}

	// Rule 02 substitutes baseline.value into best.value when run.cap
	// lands, so both ride this one batch.
	if bv, _ := pub.find("autoresearch.baseline.value"); bv != float64(123.4) {
		t.Errorf("baseline.value = %v, want 123.4", bv)
	}
	if at, ok := pub.find("autoresearch.baseline.stamped-at"); !ok || at == "" {
		t.Errorf("baseline.stamped-at = %v (ok=%v), want a timestamp", at, ok)
	}
	gotCap, _ := pub.find("autoresearch.run.cap")
	if gotCap != 10 {
		t.Errorf("cap = %v, want 10", gotCap)
	}
}

func TestExecutor_MissingRunEntityFails(t *testing.T) {
	e := NewExecutor(&fakePub{}, platform(), slog.Default())
	res, _ := e.Execute(context.Background(), agentic.ToolCall{
		ID: "c2", Name: ToolName, Arguments: baseArgs(),
	})
	if res.Error == "" {
		t.Errorf("expected error when autoresearch-run (run loop id) missing")
	}
}

func TestExecutor_RequiredFields(t *testing.T) {
	e := NewExecutor(&fakePub{}, platform(), slog.Default())
	for _, k := range []string{"command", "surface", "metric_parser"} {
		t.Run("missing "+k, func(t *testing.T) {
			args := baseArgs()
			delete(args, k)
			res, _ := e.Execute(context.Background(), agentic.ToolCall{
				ID: "c", Name: ToolName, Arguments: args, Metadata: runMetadata(),
			})
			if res.Error == "" {
				t.Errorf("expected error when %s missing", k)
			}
		})
	}
}

func TestExecutor_CapMinimum(t *testing.T) {
	e := NewExecutor(&fakePub{}, platform(), slog.Default())
	args := baseArgs()
	args["cap"] = float64(0)
	res, _ := e.Execute(context.Background(), agentic.ToolCall{
		ID: "c3", Name: ToolName, Arguments: args, Metadata: runMetadata(),
	})
	if res.Error == "" {
		t.Errorf("expected error when cap < 1")
	}
}

// Create satisfies beta.160's TriplePublisher; the fake delegates to
// Append so recording semantics are identical.
func (f *fakePub) Create(ctx context.Context, _ string, _ message.Type, triples []message.Triple) error {
	return f.Append(ctx, triples)
}
