//go:build integration

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/cmd/semteams/tools/emitautoresearchbaseline"
	"github.com/c360studio/semteams/internal/agentic"
	agentictools "github.com/c360studio/semteams/internal/agentic/tools"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAutoresearchBaselineSeedLetsTheDriverIterate drives the shipped baseline
// tool and the iteration rules on graph-ingest and the rule processor. Under
// SemEngine a reconcile replaces only the writer's statements, so a run fact
// the baseline tool seeds under its own source survives every rule reconcile:
// the E2E chain in #408 stopped after one propose with iteration.pending and
// best.value each holding the tool's and the rules' statements. The oracle is
// the published tasks and the run's statement count per predicate, not the
// rule files.
//
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestAutoresearchBaselineSeedLetsTheDriverIterate(t *testing.T) {
	const (
		seedRule   = "autoresearch_baseline_seed_run_state"
		driverRule = "autoresearch_iteration_dispatch"
		cleanRule  = "autoresearch_execute_stamp_completion_clean"
		keptRule   = "autoresearch_execute_promote_best_on_kept"
	)
	rig := startRuleRig(t, []string{
		"autoresearch/02-baseline-seed-run-state.json",
		"autoresearch/04a-execute-stamp-completion.json",
		"autoresearch/04c-execute-promote-best-on-kept.json",
		"autoresearch/05-iteration-dispatch.json",
	}, nil)
	f := newReplyFixture(rig, "executing")

	baseline := emitautoresearchbaseline.NewExecutor(agentictools.NewNATSTriplePublisher(rig.broker.Client),
		types.PlatformMeta{Org: rig.org, Platform: rig.platform}, quietLogger())
	res, err := baseline.Execute(rig.ctx, agentic.ToolCall{
		ID: "baseline-1", Name: emitautoresearchbaseline.ToolName,
		Arguments: map[string]any{
			"command": "task test", "surface": "test/", "cap": float64(3), "metric_parser": "seconds",
			"baseline_value": 1.2, "baseline_pass": true,
		},
		Metadata: map[string]any{agentic.MetadataKeyRelatedLoops: map[string]any{"autoresearch-run": f.root}},
	})
	require.NoError(t, err)
	require.Empty(t, res.Error)

	quiesce(rig, f.run, seedRule, driverRule)
	tasks := rig.drainTasks()
	require.Len(t, tasks, 1, "the seeded run starts iteration 1")
	require.Equal(t, "autoresearch-propose", tasks[0].Role)
	requireRunState(t, rig, f.run, "active", fmt.Sprint(1.2), "baseline")

	// Execute iteration 1 keeps 1.0 and completes cleanly: 04c promotes the
	// best, 04a re-arms the marker, and the driver must enter again.
	rev := f.seedSource(rig, map[string]any{
		"agent.loop.role": "autoresearch-execute", "agent.loop.outcome": "success",
		"coordinator.decision.next-action": "measured",
		"autoresearch.measurement.outcome": "kept", "autoresearch.measurement.value": 1.0,
	})
	rig.settled(cleanRule, f.source, rev)
	rig.settled(keptRule, f.source, rev)
	quiesce(rig, f.run, seedRule, driverRule)
	tasks = rig.drainTasks()
	require.Len(t, tasks, 1, "a clean execute completion re-enters the driver for iteration 2")
	require.Equal(t, "autoresearch-propose", tasks[0].Role)
	requireRunState(t, rig, f.run, "active", fmt.Sprint(1.0), f.source)
}

// requireRunState asserts each rule-maintained run fact holds exactly one
// statement and the pending marker none (the driver cleared it).
func requireRunState(t *testing.T, rig *ruleRig, run, status, best, bestID string) {
	t.Helper()
	require.Empty(t, rig.values(run, "autoresearch.iteration.pending"), "the driver clears every pending statement")
	require.Equal(t, []string{status}, rig.values(run, "autoresearch.run.status"))
	require.Equal(t, []string{best}, rig.values(run, "autoresearch.best.value"))
	require.Equal(t, []string{bestID}, rig.values(run, "autoresearch.best.experiment-id"))
	// emit_autoresearch_measurement compares numerically, so the seeded best
	// keeps the baseline's number type rather than its text.
	for _, tr := range rig.read(run).Entity.Triples {
		if tr.Predicate == "autoresearch.best.value" {
			require.IsType(t, float64(0), tr.Object, "best.value stays a number")
		}
	}
}

// quiesce waits until every rule in ruleIDs has evaluated id at its current
// revision, so the actions those evaluations ran (each a new revision) have
// themselves been evaluated: the entity is at rest for these rules.
func quiesce(rig *ruleRig, id string, ruleIDs ...string) {
	rig.t.Helper()
	var last string
	ok := assert.Eventually(rig.t, func() bool {
		exact, err := rig.reader.ReadExactEntity(rig.ctx, id)
		if err != nil {
			last = err.Error()
			return false
		}
		for _, ruleID := range ruleIDs {
			entry, err := rig.state.Get(rig.ctx, "semteams."+ruleID+"."+id)
			if errors.Is(err, jetstream.ErrKeyNotFound) {
				last = ruleID + ": no record"
				return false
			}
			if err != nil {
				last = err.Error()
				return false
			}
			var rec ruleRecord
			if err := json.Unmarshal(entry.Value(), &rec); err != nil {
				last = err.Error()
				return false
			}
			if rec.SourceRevision < exact.KVRevision {
				last = fmt.Sprintf("%s at revision %d, entity at %d", ruleID, rec.SourceRevision, exact.KVRevision)
				return false
			}
		}
		again, err := rig.reader.ReadExactEntity(rig.ctx, id)
		return err == nil && again.KVRevision == exact.KVRevision
	}, 20*time.Second, 20*time.Millisecond)
	require.True(rig.t, ok, "rules never came to rest on %s: %s", id, last)
}
