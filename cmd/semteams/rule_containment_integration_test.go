//go:build integration

package main

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestReviewerRejectedRetry_PerEntityCounterScope pins the partial-containment
// boundary of research rule 05 on SemEngine's running rule processor: its one
// publish_agent action carries max_iterations 3, and an action's count is kept
// per rule and key, never reset (processor/rule/doc.go "Actions";
// docs/state-tracking.md, "The record"). One reviewer loop that is rejected,
// leaves the match and is rejected again therefore retries three times; each
// fresh reviewer loop entity starts its own count. A run-wide retry cap across
// fresh loop identities stays tracked upstream (semengine#24).
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Engine-portable loaded rule corpus
func TestReviewerRejectedRetry_PerEntityCounterScope(t *testing.T) {
	const ruleID = "research_reviewer_rejected_retry"
	rig := startRuleRig(t, []string{"research/05-reviewer-rejected-retry.json"}, nil)
	reviewer := func(id string, decision string) uint64 {
		return rig.seed(id, map[string]any{
			"agent.loop.role":                  "reviewer-research",
			"coordinator.decision.next-action": decision,
			"agent.lineage.researcher":         "00000000-0000-4000-8000-000000000001",
		})
	}

	// One reviewer entity: capped at 3.
	{
		id := rig.loopID("55555555-5555-4555-8555-555555555550")
		rev := reviewer(id, "insufficient")
		rig.settled(ruleID, id, rev)
		for round := 2; round <= 5; round++ {
			rig.settled(ruleID, id, rig.set(id, "coordinator.decision.next-action", "approved"))
			rec := rig.settled(ruleID, id, rig.set(id, "coordinator.decision.next-action", "insufficient"))
			require.True(t, rec.IsMatching)
			require.Equal(t, round, rec.Iteration, "every rejection is a fresh entry")
		}
		tasks := rig.drainTasks()
		require.Len(t, tasks, 3, "five entries of one reviewer entity publish three retries")
		for _, task := range tasks {
			require.Equal(t, "researcher-research-plan", task.Role)
		}
	}

	// Distinct reviewer entities: each starts at iteration 1.
	{
		for pass := 1; pass <= 4; pass++ {
			id := rig.loopID(fmt.Sprintf("66666666-6666-4666-8666-66666666666%d", pass))
			rec := rig.settled(ruleID, id, reviewer(id, "insufficient"))
			require.Equal(t, 1, rec.Iteration)
		}
		require.Len(t, rig.drainTasks(), 4, "fresh reviewer loop entities do not share the per-entity count (semengine#24)")
	}
}

// TestFrozenCapRoundsBeyondDefault keeps the #405 qualification on SemEngine:
// an action's count is kept per rule and key across match exits and never
// resets (processor/rule/doc.go, "Actions"), so an action on the default cap
// of 3 would stop after its third entry for one run. The explicit 0 on the
// pause/resume and clarification-forwarding actions lifts that: a fourth and
// fifth round on one run is still attempted. The control rule keeps an
// explicit 3 and stops at 3. Attempts are read from the rule's RULE_STATE
// record (docs/state-tracking.md, "The record"); a failed attempt counts, so
// the lifecycle and triple actions need no run participant here.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Engine-portable loaded rule corpus
func TestFrozenCapRoundsBeyondDefault(t *testing.T) {
	const rounds = 5 // independent oracle: more rounds than the default cap of 3
	cases := []struct {
		file, ruleID string
		facts        map[string]any
		toggle       string // a condition predicate no action of the rule writes
		on           any
		want         int // attempts per on_enter action after `rounds` entries
	}{
		{"agent-run/09-executing-to-awaiting-on-clarification.json", "agent_run_executing_to_awaiting_on_clarification",
			map[string]any{"agent.run.phase": "executing"}, "agent.run.clarification-pending", "question", rounds},
		{"agent-run/11-resume-awaiting-to-executing.json", "agent_run_resume_awaiting_to_executing",
			map[string]any{"agent.run.clarification-resumed": "answer"}, "agent.run.phase", "awaiting_approval", rounds},
		{"agent-run/12-executing-to-awaiting-on-approval.json", "agent_run_executing_to_awaiting_on_approval",
			map[string]any{"agent.run.phase": "executing"}, "agent.run.approval-outstanding", 1, rounds},
		{"agent-run/13-resume-awaiting-to-executing-on-approval.json", "agent_run_resume_awaiting_to_executing_on_approval",
			map[string]any{"agent.run.approval-outstanding": 0, "agent.run.last-transition-note": "tool approval pending",
				"agent.run.last-transition-source": "rule", "agent.run.last-transition-from": "executing"},
			"agent.run.phase", "awaiting_approval", rounds},
		{"autoresearch/16-clarification-result-to-origin.json", "autoresearch_clarification_result_to_origin",
			map[string]any{"agent.run.phase": "executing"}, "autoresearch.reply.clarification", "source", rounds},
		{"agent-run/02-dispatched-to-executing.json", "agent_run_dispatched_to_executing", // control: explicit default
			map[string]any{"agent.run.phase": "dispatched"}, "agent.run.handoff", "handoff", 3},
	}
	files := make([]string, 0, len(cases))
	for _, tc := range cases {
		files = append(files, tc.file)
	}
	rig := startRuleRig(t, files, nil)
	for i, tc := range cases {
		token := fmt.Sprintf("77777777-7777-4777-8777-77777777777%d", i)
		id := rig.runID(token)
		facts := map[string]any{tc.toggle: tc.on}
		for p, v := range tc.facts {
			facts[p] = v
		}
		if tc.ruleID == "autoresearch_clarification_result_to_origin" {
			facts["agent.run.origin-entity-id"] = rig.loopID(token)
		}
		rec := rig.settled(tc.ruleID, id, rig.seed(id, facts))
		require.Equal(t, 1, rec.Iteration, "%s: first entry", tc.file)
		for round := 2; round <= rounds; round++ {
			rig.settled(tc.ruleID, id, rig.set(id, tc.toggle))
			rec = rig.settled(tc.ruleID, id, rig.set(id, tc.toggle, tc.on))
			require.Equal(t, round, rec.Iteration, "%s: entry %d", tc.file, round)
		}
		def := decodeRigRule(t, tc.file)
		require.Len(t, rec.ActionIterations, len(def.OnEnter), "%s: one count per on_enter action", tc.file)
		for key, n := range rec.ActionIterations {
			require.Equal(t, tc.want, n, "%s: action %s attempts after %d entries", tc.file, key, rounds)
		}
	}
}
