//go:build integration

package main

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/c360studio/semengine/config"
	rulepkg "github.com/c360studio/semengine/processor/rule"
	"github.com/stretchr/testify/require"
)

// storedRuleEdit decodes a shipped rule file with edit applied to its JSON, as
// an operator's stored copy of it.
func storedRuleEdit(t *testing.T, file string, edit func(map[string]any)) rulepkg.Definition {
	t.Helper()
	path := "../../configs/rules/" + file
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(data, &fields))
	edit(fields)
	edited, err := json.Marshal(fields)
	require.NoError(t, err)
	def, err := rulepkg.DecodeDefinition(edited, path)
	require.NoError(t, err)
	return def
}

// TestStoredRulesApplyBeforeComponentsStart restarts the production
// composition (composeRuntime, then runUntilShutdown) over stored rules and
// entities that came to match while it was down. The rule manager applies
// the stored set to the built processor before StartAll (design D1; SemEngine
// docs/boot.md:196-207), so the processor's bootstrap replay, its first
// evaluations, runs the stored set: a stored disabled rule fires nothing and a
// stored modified rule fires as modified. Had the file set run first, both
// file actions would fire on the replay. The replay's completion
// (bootstrap_complete) is the synchronization point. A stored rule the
// processor refuses fails the boot before StartAll, naming the rule.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Stored rules apply before components start
func TestStoredRulesApplyBeforeComponentsStart(t *testing.T) {
	const (
		disabledID = "research_reviewer_rejected_retry"            // research/05
		modifiedID = "research_needs_clarification_to_coordinator" // research/06
	)
	// Boot 1 loads neither rule from files, only an unrelated one so the pack
	// watches entities. New rules are evaluated only for entities written
	// after them (processor/rule docs/entity-watching.md:50), so the stored
	// rules saved after the entities fire nothing here.
	rig := startRuleRig(t, []string{"research/09-loop-failed-run-outcome.json"}, nil)
	reviewer := rig.loopID("88888888-8888-4888-8888-888888888881")
	rig.seed(reviewer, map[string]any{
		"agent.loop.role": "reviewer-research", "coordinator.decision.next-action": "insufficient",
		"agent.lineage.researcher": "00000000-0000-4000-8000-000000000001",
	})
	planner := rig.loopID("88888888-8888-4888-8888-888888888882")
	rig.seed(planner, map[string]any{
		"agent.loop.role": "researcher-research-plan", "coordinator.decision.next-action": "needs_clarification",
	})
	require.NoError(t, rig.rt.rules.SaveRule(rig.ctx, disabledID,
		storedRuleEdit(t, "research/05-reviewer-rejected-retry.json", func(f map[string]any) { f["enabled"] = false })))
	require.NoError(t, rig.rt.rules.SaveRule(rig.ctx, modifiedID,
		storedRuleEdit(t, "research/06-needs-clarification-replan.json", func(f map[string]any) {
			f["on_enter"].([]any)[0].(map[string]any)["loop_max_iterations"] = "5"
		})))
	require.Empty(t, rig.drainTasks())

	// Boot 2 loads both rules from files; the stored copies must win from the
	// first evaluation.
	rig.rules = []string{
		"research/09-loop-failed-run-outcome.json",
		"research/05-reviewer-rejected-retry.json",
		"research/06-needs-clarification-replan.json",
	}
	rig.restart()
	tasks := rig.drainTasks()
	require.Len(t, tasks, 1, "only the stored modified rule fires on the replay")
	require.Equal(t, "coordinator", tasks[0].Role)
	require.NotNil(t, tasks[0].MaxIterations)
	require.Equal(t, 5, *tasks[0].MaxIterations, "the stored modification, not the file's 8")
	require.True(t, settleOn(rig, modifiedID, planner).IsMatching)
	_, err := rig.state.Get(rig.ctx, "semteams."+disabledID+"."+reviewer)
	require.Error(t, err, "a stored disabled rule is never evaluated")

	// A stored rule the processor refuses (an undeclared predicate) fails the
	// next boot inside composeRuntime, before StartAll starts any component.
	rig.stop()
	bucket, err := config.BucketName(rig.org, "semteams-bootstrap-e2e")
	require.NoError(t, err)
	js, err := rig.broker.Client.JetStream()
	require.NoError(t, err)
	kv, err := js.KeyValue(rig.ctx, bucket)
	require.NoError(t, err)
	refused, err := json.Marshal(map[string]any{
		"id": "refused_stored_rule", "type": "expression", "name": "refused", "enabled": true,
		"entity":     map[string]any{"pattern": "c360.*.agentic-loop.agent.execution.*"},
		"conditions": []any{map[string]any{"field": "undeclared.fixture.predicate", "operator": "eq", "value": "x"}},
		"on_enter":   []any{map[string]any{"type": "publish", "subject": "fixture.refused", "max_iterations": 3}},
	})
	require.NoError(t, err)
	_, err = kv.Put(rig.ctx, "rules."+rulePackID+".refused_stored_rule", refused)
	require.NoError(t, err)
	before := rig.statusRevision()
	err = rig.tryBoot()
	require.Error(t, err)
	require.Contains(t, err.Error(), "refused_stored_rule")
	require.Contains(t, err.Error(), "undeclared.fixture.predicate", "refused for the rule itself, not for its key")
	require.Nil(t, rig.rt, "composeRuntime returned no runtime, so StartAll never ran")
	require.Equal(t, before, rig.statusRevision(), "no rule processor started and published readiness")
	require.Empty(t, rig.drainTasks())
}
