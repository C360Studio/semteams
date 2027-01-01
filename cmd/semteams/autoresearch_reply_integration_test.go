//go:build integration

package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/internal/agentic/agentrun"
	agenticloop "github.com/c360studio/semteams/internal/agentic/loop"
	"github.com/stretchr/testify/require"
)

// The autoresearch return path runs on SemEngine's rule processor with the
// shipped rules, the real agent-run workflow and graph-ingest (ruleRig). The
// frozen tests drove the evaluator directly with an in-memory graph; SemEngine
// exports no evaluator, so each fact is written through graph-ingest and each
// rule's RULE_STATE record is the synchronization point.

// replyFixture is one autoresearch run: the origin coordinator loop, the run
// it minted, an older run the coordinator inherited, and a source loop that
// reports into the run. Each fixture has its own tokens, so fixtures in one
// rig never share an entity.
type replyFixture struct {
	root, old, origin, run, source string
}

var replyFixtureCount int

// newReplyFixture creates the origin loop and a run in phase whose origin is
// that loop. The origin also holds the inherited run's token, as a recovery
// coordinator does before minting its own.
func newReplyFixture(rig *ruleRig, phase string) replyFixture {
	rig.t.Helper()
	replyFixtureCount++
	token := func(k int) string { return fmt.Sprintf("%08d-0000-4000-8000-%012d", replyFixtureCount, k) }
	f := replyFixture{root: token(1), old: token(3)}
	f.origin = rig.loopID(f.root)
	f.source = rig.loopID(token(2))
	rig.seed(f.origin, map[string]any{"agent.loop.role": "coordinator", "coordinator.decision.next-action": "autoresearch"})
	rig.set(f.origin, "agent.loop.run", f.old, f.root)
	f.run = rig.run(f.root, phase, f.origin)
	return f
}

// seedSource creates the source loop with facts; the run anchors name f.run.
func (f replyFixture) seedSource(rig *ruleRig, facts map[string]any) uint64 {
	rig.t.Helper()
	all := map[string]any{"agent.lineage.run-loop-entity-id": f.run, "agent.lineage.autoresearch-run": f.root}
	for p, v := range facts {
		all[p] = v
	}
	return rig.seed(f.source, all)
}

// settleOn waits until ruleID has evaluated id at its current revision.
func settleOn(rig *ruleRig, ruleID, id string) ruleRecord {
	rig.t.Helper()
	return rig.settled(ruleID, id, rig.read(id).KVRevision)
}

func requireReplyTask(t *testing.T, rig *ruleRig, f replyFixture, task *agentic.TaskMessage, kind, phase string) {
	t.Helper()
	require.Equal(t, f.root, task.ParentLoopID)
	require.Equal(t, f.root, task.RunID)
	require.Equal(t, "coordinator", task.Role)
	related, ok := task.Metadata[agentic.MetadataKeyRelatedLoops].(map[string]any)
	require.True(t, ok, "related loops %T", task.Metadata[agentic.MetadataKeyRelatedLoops])
	require.Equal(t, f.source, related[kind])
	require.Equal(t, f.root, related["autoresearch-run"])
	require.Contains(t, task.Prompt, f.source)
	require.NotContains(t, task.Prompt, "$entity")
	run := rig.getRun(f.run)
	require.Equal(t, phase, run.PhaseField, "the reply must not move the run")
	require.Equal(t, f.origin, run.OriginEntityID, "Mint must reuse the run, never re-mint it")
}

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Autoresearch returns use the run's authoritative origin
func TestAutoresearchReplyNativeOrigin(t *testing.T) {
	rig := startRuleRig(t, []string{
		"autoresearch/08-reviewer-approved-to-coordinator.json",
		"autoresearch/14-completed-result-to-origin.json", "autoresearch/15-origin-approved-result-to-coordinator.json",
		"autoresearch/16-clarification-result-to-origin.json", "autoresearch/17-origin-clarification-to-coordinator.json",
		"autoresearch/18-failed-result-to-origin.json", "autoresearch/19-origin-failed-to-coordinator.json",
	}, nil)

	// The reviewer records its approval on the run; while the run is not
	// complete nothing reaches the origin or publishes.
	f := newReplyFixture(rig, "executing")
	rig.settled("autoresearch_reviewer_approved_to_coordinator", f.source, f.seedSource(rig, map[string]any{
		"agent.loop.role": "reviewer-autoresearch", "agent.loop.outcome": "success", "coordinator.decision.next-action": "approved",
	}))
	require.Equal(t, []string{f.source}, rig.values(f.run, "autoresearch.reply.approved"))
	settleOn(rig, "autoresearch_completed_result_to_origin", f.run)
	require.Empty(t, rig.values(f.origin, "autoresearch.reply.approved"))
	require.Empty(t, rig.drainTasks(), "an orphan reviewer must not publish the final coordinator directly")

	type replyCase struct {
		name, phase, predicate, forward, publish, kind string
		f                                              replyFixture
	}
	cases := []*replyCase{
		{name: "approved", phase: "completed", predicate: "autoresearch.reply.approved",
			forward: "autoresearch_completed_result_to_origin", publish: "autoresearch_origin_approved_to_coordinator", kind: "terminal"},
		{name: "clarification", phase: "executing", predicate: "autoresearch.reply.clarification",
			forward: "autoresearch_clarification_result_to_origin", publish: "autoresearch_origin_clarification_to_coordinator", kind: "rejecting"},
		{name: "failed", phase: "failed", predicate: "autoresearch.reply.failed",
			forward: "autoresearch_failed_result_to_origin", publish: "autoresearch_origin_failed_to_coordinator", kind: "failed"},
	}
	for _, tc := range cases {
		tc.f = newReplyFixture(rig, tc.phase)
		rig.settled(tc.forward, tc.f.run, rig.set(tc.f.run, tc.predicate, tc.f.source))
		require.Equal(t, []string{tc.f.source}, rig.values(tc.f.origin, tc.predicate), tc.name)
		settleOn(rig, tc.publish, tc.f.origin)
		tasks := rig.drainTasks()
		require.Len(t, tasks, 1, tc.name)
		requireReplyTask(t, rig, tc.f, tasks[0], tc.kind, tc.phase)
	}

	// A restart re-evaluates every entity from the bootstrap snapshot; a rule
	// still matching runs on_recovery (none here), never on_enter again.
	rig.restart()
	for _, tc := range cases {
		require.Equal(t, []string{tc.f.source}, rig.values(tc.f.origin, tc.predicate), tc.name)
	}
	require.Empty(t, rig.drainTasks(), "a restart must not publish a reply again")
}

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Autoresearch returns use the run's authoritative origin
func TestAutoresearchReplyPhaseAndOriginGuards(t *testing.T) {
	rig := startRuleRig(t, []string{
		"autoresearch/14-completed-result-to-origin.json",
		"autoresearch/16-clarification-result-to-origin.json",
		"autoresearch/18-failed-result-to-origin.json",
	}, nil)
	forwards := []struct{ ruleID, predicate, phase string }{
		{"autoresearch_completed_result_to_origin", "autoresearch.reply.approved", "completed"},
		{"autoresearch_clarification_result_to_origin", "autoresearch.reply.clarification", "executing"},
		{"autoresearch_failed_result_to_origin", "autoresearch.reply.failed", "failed"},
	}
	for _, phase := range []string{"dispatched", "executing", "awaiting_approval", "completed", "failed", "cancelled"} {
		for _, fw := range forwards {
			f := newReplyFixture(rig, phase)
			rig.settled(fw.ruleID, f.run, rig.set(f.run, fw.predicate, f.source))
			forwarded := len(rig.values(f.origin, fw.predicate)) > 0
			require.Equal(t, phase == fw.phase, forwarded, "%s in phase %s", fw.ruleID, phase)
		}
	}

	for _, tc := range []struct {
		name             string
		origins, sources func(f replyFixture) []any
	}{
		{"missing origin", func(replyFixture) []any { return nil }, func(f replyFixture) []any { return []any{f.source} }},
		{"foreign authority", func(f replyFixture) []any {
			return []any{"peer." + rig.platform + ".agentic-loop.agent.execution." + f.root}
		}, func(f replyFixture) []any { return []any{f.source} }},
		{"wrong instance", func(f replyFixture) []any { return []any{rig.loopID(f.old)} }, func(f replyFixture) []any { return []any{f.source} }},
		{"two origins", func(f replyFixture) []any { return []any{f.origin, rig.loopID(f.old)} }, func(f replyFixture) []any { return []any{f.source} }},
		{"missing source", func(f replyFixture) []any { return []any{f.origin} }, func(replyFixture) []any { return nil }},
		{"ambiguous source", func(f replyFixture) []any { return []any{f.origin} }, func(f replyFixture) []any { return []any{f.source, f.origin} }},
	} {
		// The run carries no workflow origin; the rig states the origin facts.
		replyFixtureCount++
		token := func(k int) string { return fmt.Sprintf("%08d-0000-4000-8000-%012d", replyFixtureCount, k) }
		f := replyFixture{root: token(1), old: token(3)}
		f.origin, f.source = rig.loopID(f.root), rig.loopID(token(2))
		rig.seed(f.origin, map[string]any{"agent.loop.role": "coordinator", "coordinator.decision.next-action": "autoresearch"})
		f.run = rig.run(f.root, "completed", "")
		rig.set(f.run, "agent.run.origin-entity-id", tc.origins(f)...)
		rig.set(f.run, "autoresearch.reply.approved", tc.sources(f)...)
		settleOn(rig, "autoresearch_completed_result_to_origin", f.run)
		require.Empty(t, rig.values(f.origin, "autoresearch.reply.approved"), tc.name)
	}
}

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Autoresearch returns use the run's authoritative origin
func TestAutoresearchReplyExistingRunMint(t *testing.T) {
	rig := startRuleRig(t, []string{"autoresearch/15-origin-approved-result-to-coordinator.json"}, nil)
	for _, phase := range []string{"completed", "failed", "awaiting_approval"} {
		f := newReplyFixture(rig, phase)
		rig.settled("autoresearch_origin_approved_to_coordinator", f.origin,
			rig.set(f.origin, "autoresearch.reply.approved", f.source))
		tasks := rig.drainTasks()
		require.Len(t, tasks, 1, phase)
		requireReplyTask(t, rig, f, tasks[0], "terminal", phase)
	}

	// Mint refuses a stored run minted from a different origin.
	replyFixtureCount++
	root := fmt.Sprintf("%08d-0000-4000-8000-%012d", replyFixtureCount, 1)
	rig.run(root, "completed", rig.loopID(fmt.Sprintf("%08d-0000-4000-8000-%012d", replyFixtureCount, 3)))
	_, err := agentrun.Mint(rig.ctx, rig.lifecycle, rig.org, rig.platform, root, rig.loopID(root), "")
	require.Error(t, err)
	require.Contains(t, err.Error(), "origin")
	require.Empty(t, rig.drainTasks(), "a direct Mint publishes nothing")
}

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Autoresearch returns use the run's authoritative origin
func TestAutoresearchIterationCapAboveDefaultActionLimit(t *testing.T) {
	const ruleID = "autoresearch_iteration_dispatch"
	rig := startRuleRig(t, []string{"autoresearch/05-iteration-dispatch.json"}, nil)
	f := newReplyFixture(rig, "executing")
	// Rules maintain these run facts in production (the run-projection
	// reconcile groups and the run's birth), so the rig writes them under the
	// rule source; the rule's own reconcile then replaces them as it would.
	for p, v := range map[string]any{
		"autoresearch.run.command": "task test", "autoresearch.run.surface": "test/", "autoresearch.run.metric-parser": "seconds",
		"autoresearch.baseline.value": 10, "autoresearch.best.value": 7, "autoresearch.best.experiment-id": "baseline",
		"autoresearch.run.cap": 5, "autoresearch.run.status": "active",
	} {
		rig.setAs(graph.SourceRule, f.run, p, v)
	}
	for i := 1; i <= 6; i++ {
		rig.settled(ruleID, f.run, rig.setAs(graph.SourceRule, f.run, "autoresearch.iteration.pending", fmt.Sprint(i)))
		// The entry cleared the marker; wait for the exit that write caused.
		rec := settleOn(rig, ruleID, f.run)
		require.False(t, rec.IsMatching, "iteration %d: the cleared marker must end the match", i)
		require.Empty(t, rig.values(f.run, "autoresearch.iteration.pending"), "pending must clear on iteration %d", i)
	}
	tasks := rig.drainTasks()
	require.Len(t, tasks, 6, "cap 5 produces five proposals and one synthesis")
	for _, task := range tasks[:5] {
		require.Equal(t, "autoresearch-propose", task.Role)
	}
	require.Equal(t, "autoresearch-synthesize", tasks[5].Role)
	require.Equal(t, []string{"stopped"}, rig.values(f.run, "autoresearch.run.status"))

	rig.settled(ruleID, f.run, rig.setAs(graph.SourceRule, f.run, "autoresearch.iteration.pending", "stale completion"))
	rig.restart()
	require.Empty(t, rig.drainTasks(), "a stopped driver stays stopped across a stale completion and a restart")
}

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Autoresearch returns use the run's authoritative origin
func TestAutoresearchReplySourceBoundaries(t *testing.T) {
	rules := map[string]string{
		"08-reviewer-approved-to-coordinator.json":      "autoresearch_reviewer_approved_to_coordinator",
		"10b-descended-needs-clarification-replan.json": "autoresearch_descended_needs_clarification_replan",
		"12-baseline-loop-failed-run-outcome.json":      "autoresearch_baseline_loop_failed_run_outcome",
		"13-loop-failed-run-outcome.json":               "autoresearch_loop_failed_run_outcome",
		"15-origin-approved-result-to-coordinator.json": "autoresearch_origin_approved_to_coordinator",
	}
	files := make([]string, 0, len(rules))
	for file := range rules {
		files = append(files, "autoresearch/"+file)
	}
	rig := startRuleRig(t, files, nil)
	for _, tc := range []struct {
		name, file, role, outcome, decision, predicate string
		want                                           bool
	}{
		{"approval before terminal", "08-reviewer-approved-to-coordinator.json", "reviewer-autoresearch", "", "approved", "approved", false},
		{"approved terminal", "08-reviewer-approved-to-coordinator.json", "reviewer-autoresearch", "success", "approved", "approved", true},
		{"rejected review", "08-reviewer-approved-to-coordinator.json", "reviewer-autoresearch", "success", "insufficient", "approved", false},
		{"clarification before terminal", "10b-descended-needs-clarification-replan.json", "autoresearch-propose", "", "needs_clarification", "clarification", false},
		{"descended clarification", "10b-descended-needs-clarification-replan.json", "autoresearch-propose", "success", "needs_clarification", "clarification", true},
		{"voluntary execute clarification", "10b-descended-needs-clarification-replan.json", "autoresearch-execute", "success", "needs_clarification", "clarification", true},
		{"baseline failure", "12-baseline-loop-failed-run-outcome.json", "autoresearch-baseline", "failed", "", "failed", true},
		{"propose failure", "13-loop-failed-run-outcome.json", "autoresearch-propose", "failed", "", "failed", true},
		{"budgeted execute failure", "13-loop-failed-run-outcome.json", "autoresearch-execute", "failed", "", "failed", false},
		{"coordinator failure excluded", "13-loop-failed-run-outcome.json", "coordinator", "failed", "", "failed", false},
	} {
		f := newReplyFixture(rig, "executing")
		facts := map[string]any{"agent.loop.role": tc.role, "agent.run.entity-id": f.run}
		for p, v := range map[string]string{"agent.loop.outcome": tc.outcome, "coordinator.decision.next-action": tc.decision} {
			if v != "" { // an empty frozen value never satisfied a condition; absent is the same here
				facts[p] = v
			}
		}
		rig.settled(rules[tc.file], f.source, f.seedSource(rig, facts))
		got := rig.values(f.run, "autoresearch.reply."+tc.predicate)
		if tc.want {
			require.Equal(t, []string{f.source}, got, tc.name)
		} else {
			require.Empty(t, got, tc.name)
		}
	}
	require.Empty(t, rig.drainTasks(), "source roles record facts; native publication belongs to the origin")

	// Only the original category's coordinator consumes the result.
	for _, tc := range []struct{ role, decision string }{
		{"autoresearch-propose", "autoresearch"}, {"coordinator", "research"}, {"coordinator", "respond_direct"},
	} {
		f := newReplyFixture(rig, "completed")
		rig.set(f.origin, "agent.loop.role", tc.role)
		rig.set(f.origin, "coordinator.decision.next-action", tc.decision)
		rig.settled(rules["15-origin-approved-result-to-coordinator.json"], f.origin,
			rig.set(f.origin, "autoresearch.reply.approved", f.source))
	}
	require.Empty(t, rig.drainTasks())
}

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Autoresearch returns use the run's authoritative origin
func TestAutoresearchReplyAmbiguousSourceAnchor(t *testing.T) {
	rig := startRuleRig(t, []string{
		"autoresearch/10b-descended-needs-clarification-replan.json",
		"autoresearch/12-baseline-loop-failed-run-outcome.json",
		"autoresearch/13-loop-failed-run-outcome.json",
	}, nil)
	for _, tc := range []struct{ name, ruleID, role, outcome, decision, anchor, predicate string }{
		{"clarification", "autoresearch_descended_needs_clarification_replan", "autoresearch-propose", "success", "needs_clarification",
			"agent.lineage.run-loop-entity-id", "clarification"},
		{"baseline failure", "autoresearch_baseline_loop_failed_run_outcome", "autoresearch-baseline", "failed", "",
			"agent.run.entity-id", "failed"},
		{"descended failure", "autoresearch_loop_failed_run_outcome", "autoresearch-propose", "failed", "",
			"agent.lineage.run-loop-entity-id", "failed"},
	} {
		f := newReplyFixture(rig, "executing")
		facts := map[string]any{"agent.loop.role": tc.role, "agent.loop.outcome": tc.outcome}
		if tc.decision != "" {
			facts["coordinator.decision.next-action"] = tc.decision
		}
		// Both anchors exist from the source's first write, as two writers'
		// statements would; written one after the other the first would fire.
		facts[tc.anchor] = []any{f.run, rig.runID(f.old)}
		rig.settled(tc.ruleID, f.source, f.seedSource(rig, facts))
		require.Empty(t, rig.values(f.run, "autoresearch.reply."+tc.predicate),
			"%s: an ambiguous source must not forward a result using the first anchor", tc.name)
	}
}

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Autoresearch returns use the run's authoritative origin
func TestAutoresearchReplyAdmitsChildOfTerminalRun(t *testing.T) {
	rig := startRuleRig(t, []string{
		"autoresearch/15-origin-approved-result-to-coordinator.json",
		"autoresearch/19-origin-failed-to-coordinator.json",
	}, nil)
	for _, tc := range []struct{ phase, ruleID, predicate string }{
		{"completed", "autoresearch_origin_approved_to_coordinator", "autoresearch.reply.approved"},
		{"failed", "autoresearch_origin_failed_to_coordinator", "autoresearch.reply.failed"},
	} {
		f := newReplyFixture(rig, tc.phase)
		rig.settled(tc.ruleID, f.origin, rig.set(f.origin, tc.predicate, f.source))
		tasks := rig.drainTasks()
		require.Len(t, tasks, 1, tc.phase)
		handler := agenticloop.NewMessageHandler(agenticloop.DefaultConfig())
		admitted, err := handler.HandleTask(rig.ctx, *tasks[0])
		require.NoError(t, err)
		require.True(t, admitted.Created)
		var requests int
		for _, pub := range admitted.PublishedMessages {
			if strings.HasPrefix(pub.Subject, "agent.request") {
				requests++
			}
		}
		require.Equal(t, 1, requests, tc.phase)
		loop, err := handler.GetLoop(admitted.LoopID)
		require.NoError(t, err)
		require.Equal(t, f.root, loop.RunID)
		require.Equal(t, f.root, loop.ParentLoopID)
		run := rig.getRun(f.run)
		require.Equal(t, tc.phase, run.PhaseField)
		require.Equal(t, f.origin, run.OriginEntityID)
	}
}
