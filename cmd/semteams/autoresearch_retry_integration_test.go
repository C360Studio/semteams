//go:build integration

package main

import (
	"context"
	"fmt"
	"testing"

	"github.com/c360studio/semengine/pkg/errs"
	rulepkg "github.com/c360studio/semengine/processor/rule"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/cmd/semteams/chainpause"
	"github.com/c360studio/semteams/cmd/semteams/tools/emitautoresearchbaseline"
	"github.com/c360studio/semteams/internal/agentic"
	agentictools "github.com/c360studio/semteams/internal/agentic/tools"
	"github.com/stretchr/testify/require"
)

// An operator retry of a failed autoresearch loop runs on the rule rig with
// the shipped agent-run and autoresearch rules, the real chainpause decision
// handler and the real baseline tool. agentic-loop is not in the rig, so the
// test stands in for it by writing the retry loop's spawn facts
// (loop_execution_entity.go:129-140) and by running the baseline tool with the
// published task's own metadata, as the loop passes it to the tool call.
// openspec/changes/chainpause-retry-run, design.md D1-D4 and § Round-limit read.

// retryRigRules are the rules the retry path crosses: run handoff and terminal
// transitions, the autoresearch seed and driver, the descendant outcome stamps,
// and both the ordinary and the retry reply rules.
var retryRigRules = []string{
	"agent-run/02-dispatched-to-executing.json",
	"agent-run/03-executing-to-completed.json",
	"agent-run/04-executing-to-failed.json",
	"autoresearch/02-baseline-seed-run-state.json",
	"autoresearch/05-iteration-dispatch.json",
	"autoresearch/08-reviewer-approved-to-coordinator.json",
	"autoresearch/10b-descended-needs-clarification-replan.json",
	"autoresearch/12-baseline-loop-failed-run-outcome.json",
	"autoresearch/13-loop-failed-run-outcome.json",
	"autoresearch/14-completed-result-to-origin.json",
	"autoresearch/15-origin-approved-result-to-coordinator.json",
	"autoresearch/15b-retry-origin-approved-to-coordinator.json",
	"autoresearch/16-clarification-result-to-origin.json",
	"autoresearch/17-origin-clarification-to-coordinator.json",
	"autoresearch/17b-retry-origin-clarification-to-coordinator.json",
	"autoresearch/18-failed-result-to-origin.json",
	"autoresearch/19-origin-failed-to-coordinator.json",
	"autoresearch/19b-retry-origin-failed-to-coordinator.json",
}

// rigSpawnRules serves the shipped spawn rules to the decision handler, decoded
// as the rule processor decodes them.
type rigSpawnRules struct{ t *testing.T }

func (r rigSpawnRules) GetRule(_ context.Context, id string) (*rulepkg.Definition, error) {
	files := map[string]string{
		"autoresearch_coordinator_spawn_baseline": "autoresearch/01-coordinator-autoresearch-spawn.json",
		"research_coordinator_spawn_plan":         "research/01-coordinator-research-spawn.json",
	}
	file, ok := files[id]
	if !ok {
		return nil, fmt.Errorf("rule %s not served", id)
	}
	def := decodeRigRule(r.t, file)
	return &def, nil
}

// rigEntities reads entities through graph-ingest's exact-read responder: the
// plain rig runs no graph-query, so graph.query.entity has no responder. An
// absent entity (graph-ingest classifies it invalid) reads as an empty map, as
// chain.NATSEntityReader returns it.
type rigEntities struct{ rig *ruleRig }

func (e rigEntities) ReadEntityAll(ctx context.Context, id string) (map[string][]any, error) {
	exact, err := e.rig.reader.ReadExactEntity(ctx, id)
	if errs.IsInvalid(err) {
		return map[string][]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string][]any{}
	for _, tr := range exact.Entity.Triples {
		out[tr.Predicate] = append(out[tr.Predicate], tr.Object)
	}
	return out, nil
}

type rigToolNames struct{}

func (rigToolNames) ListTools() []agentic.ToolDefinition {
	var out []agentic.ToolDefinition
	for _, n := range []string{"read_loop_result", "bash", "emit_autoresearch_baseline", "scratchpad", "decide", "emit_plan"} {
		out = append(out, agentic.ToolDefinition{Name: n})
	}
	return out
}

// retryFixture is an original coordinator C whose run F failed at loop L, and
// the retry run R the decision creates.
type retryFixture struct {
	coord, coordLoop, failedRun, failedLoop string
	retry, retryLoop, retryRun              string
}

var retryFixtureCount int

// newRetryFixture seeds C (decided autoresearch, already told of F's failure),
// F (failed, origin C) and the failed loop with facts.
func newRetryFixture(rig *ruleRig, failedFacts func(failedRun string) map[string]any) retryFixture {
	rig.t.Helper()
	retryFixtureCount++
	token := func(k int) string { return fmt.Sprintf("%08d-0000-4000-8000-%012d", 900+retryFixtureCount, k) }
	f := retryFixture{coord: token(1)}
	f.coordLoop = rig.loopID(f.coord)
	f.failedLoop = token(2)
	f.failedRun = rig.run(f.coord, "failed", f.coordLoop)
	rig.seed(f.coordLoop, map[string]any{
		"agent.loop.role": "coordinator", "coordinator.decision.next-action": "autoresearch",
		"autoresearch.reply.failed": rig.loopID(f.failedLoop),
	})
	rig.seed(rig.loopID(f.failedLoop), failedFacts(f.failedRun))
	// F's own failure already answered on C through 19; that earlier message
	// is drained here so each later assertion sees only the retry's work.
	settleOn(rig, "autoresearch_origin_failed_to_coordinator", f.coordLoop)
	earlier := rig.drainTasks()
	require.Len(rig.t, earlier, 1)
	require.Equal(rig.t, "autoresearch_failed", earlier[0].Metadata["wakeup_mode"])
	return f
}

func newRetryHandler(rig *ruleRig) *chainpause.DecisionHandler {
	return chainpause.NewDecisionHandler(chainpause.DecisionDeps{
		Publisher: agentictools.NewNATSTriplePublisher(rig.broker.Client),
		Tasks:     chainpause.NewNATSTaskPublisher(rig.broker.Client),
		Entities:  rigEntities{rig},
		Runs:      rig.lifecycle,
		Rules:     rigSpawnRules{rig.t},
		Tools:     rigToolNames{},
		Platform:  types.PlatformMeta{Org: rig.org, Platform: rig.platform},
		Logger:    quietLogger(),
	})
}

// retryAndStartBaseline posts the retry, checks the baseline task it publishes,
// writes the retry loop's spawn facts, and runs the baseline tool with the
// task's metadata. It returns once the driver has dispatched iteration 1.
func retryAndStartBaseline(t *testing.T, rig *ruleRig, f *retryFixture) {
	t.Helper()
	h := newRetryHandler(rig)
	require.NoError(t, h.HandleDecision(rig.ctx, chainpause.DecisionRequest{FailedLoopID: f.failedLoop, Verb: "retry"}, "op"))

	tasks := rig.drainTasks()
	require.Len(t, tasks, 1)
	task := tasks[0]
	require.Equal(t, "autoresearch-baseline", task.Role)
	f.retry = task.LoopID
	f.retryLoop = rig.loopID(f.retry)
	f.retryRun = rig.runID(f.retry)
	require.Equal(t, f.retry, task.RunID)
	require.Equal(t, f.coord, task.ParentLoopID, "C is the retry baseline's parent loop")
	require.Contains(t, task.Prompt, "read_loop_result(loop_id="+f.coord+")", "C is the baseline prompt's read target")

	// The handoff stamp moves R to executing (agent-run/02); R is self-origin
	// and linked to F.
	rig.settled("agent_run_dispatched_to_executing", f.retryRun, rig.read(f.retryRun).KVRevision)
	run := rig.getRun(f.retryRun)
	require.Equal(t, "executing", run.PhaseField)
	require.Equal(t, f.retryLoop, run.OriginEntityID)
	require.Equal(t, []string{f.failedRun}, rig.values(f.retryRun, "agent.run.parent-entity-id"))
	require.Equal(t, []string{f.coord}, rig.values(f.retryRun, "agent.run.handoff"))

	// agentic-loop's spawn facts for the retry loop.
	rig.seed(f.retryLoop, map[string]any{
		"agent.loop.role": "autoresearch-baseline", "agent.loop.run": f.retry, "agent.run.entity-id": f.retryRun,
	})

	baseline := emitautoresearchbaseline.NewExecutor(agentictools.NewNATSTriplePublisher(rig.broker.Client),
		types.PlatformMeta{Org: rig.org, Platform: rig.platform}, quietLogger())
	res, err := baseline.Execute(rig.ctx, agentic.ToolCall{
		ID: "retry-baseline", Name: emitautoresearchbaseline.ToolName,
		Arguments: map[string]any{
			"command": "task test", "surface": "test/", "cap": float64(3), "metric_parser": "seconds",
			"baseline_value": 1.2, "baseline_pass": true,
		},
		Metadata: map[string]any{agentic.MetadataKeyRelatedLoops: task.Metadata[agentic.MetadataKeyRelatedLoops]},
	})
	require.NoError(t, err)
	require.Empty(t, res.Error)

	// Cap and baseline land on R, never on F; 02 seeds and 05 dispatches on R.
	quiesce(rig, f.retryRun, "autoresearch_baseline_seed_run_state", "autoresearch_iteration_dispatch")
	require.Equal(t, []string{"3"}, rig.values(f.retryRun, "autoresearch.run.cap"))
	require.Empty(t, rig.values(f.failedRun, "autoresearch.run.cap"), "the retry must not write run state to the failed run")
	requireRunState(t, rig, f.retryRun, "active", fmt.Sprint(1.2), "baseline")
	tasks = rig.drainTasks()
	require.Len(t, tasks, 1, "the seeded retry run starts iteration 1")
	propose := tasks[0]
	require.Equal(t, "autoresearch-propose", propose.Role)
	related := propose.Metadata[agentic.MetadataKeyRelatedLoops].(map[string]any)
	require.Equal(t, f.retry, related["autoresearch-run"])
	require.Equal(t, f.retryRun, related["run-loop-entity-id"])
}

// seedDescendant writes a descendant loop of R with facts and returns its id
// and revision.
func seedDescendant(rig *ruleRig, f retryFixture, k int, facts map[string]any) (string, uint64) {
	rig.t.Helper()
	id := rig.loopID(fmt.Sprintf("%08d-0000-4000-8000-%012d", 900+retryFixtureCount, 100+k))
	all := map[string]any{"agent.lineage.run-loop-entity-id": f.retryRun, "agent.lineage.autoresearch-run": f.retry}
	for p, v := range facts {
		all[p] = v
	}
	return id, rig.seed(id, all)
}

// requireRetryReply checks the one published reply coordinator: parent and run
// are R, its source is the descendant, and C and F gained no return fact.
func requireRetryReply(t *testing.T, rig *ruleRig, f retryFixture, kind, source string) {
	t.Helper()
	tasks := rig.drainTasks()
	require.Len(t, tasks, 1)
	task := tasks[0]
	require.Equal(t, "coordinator", task.Role)
	require.Equal(t, f.retry, task.ParentLoopID)
	require.Equal(t, f.retry, task.RunID)
	related := task.Metadata[agentic.MetadataKeyRelatedLoops].(map[string]any)
	require.Equal(t, source, related[kind])
	require.Equal(t, f.retryLoop, rig.getRun(f.retryRun).OriginEntityID, "the reply's run_scope=new reuses R")
	for _, pred := range []string{"autoresearch.reply.approved", "autoresearch.reply.clarification"} {
		require.Empty(t, rig.values(f.coordLoop, pred), "no return fact on C")
		require.Empty(t, rig.values(f.failedRun, pred), "no return fact on F")
	}
	// C holds only F's failure: the seeded fact and, for a lineage-only
	// fixture, the same fact again from 13 → 18 on F. Never the retry's.
	for _, v := range rig.values(f.coordLoop, "autoresearch.reply.failed") {
		require.Equal(t, rig.loopID(f.failedLoop), v, "C keeps only F's failure")
	}
	require.Equal(t, "failed", rig.getRun(f.failedRun).PhaseField, "F stays failed")
}

// TestAutoresearchRetryRunsOnTheRetryRun covers a failed baseline and a failed
// (lineage-only) propose: each retry seeds and iterates on R, and an approved
// result, a descendant clarification and a second failure each reach C's
// channel through R's own entry step (15b/17b/19b), never through C.
//
// spec: openspec/changes/chainpause-retry-run/specs/runtime-composition/spec.md#Requirement: Operator retry continues in a linked run
func TestAutoresearchRetryRunsOnTheRetryRun(t *testing.T) {
	rig := startRuleRig(t, retryRigRules, nil)
	failures := map[string]func(failedRun string) map[string]any{
		"failed baseline": func(run string) map[string]any {
			return map[string]any{"agent.loop.role": "autoresearch-baseline", "agent.loop.outcome": "failed", "agent.run.entity-id": run}
		},
		"failed propose (lineage only)": func(run string) map[string]any {
			return map[string]any{"agent.loop.role": "autoresearch-propose", "agent.loop.outcome": "failed", "agent.lineage.run-loop-entity-id": run}
		},
	}
	for name, facts := range failures {
		t.Run(name+"/approved", func(t *testing.T) {
			f := newRetryFixture(rig, facts)
			retryAndStartBaseline(t, rig, &f)
			reviewer, rev := seedDescendant(rig, f, 1, map[string]any{
				"agent.loop.role": "reviewer-autoresearch", "agent.loop.outcome": "success", "coordinator.decision.next-action": "approved",
			})
			rig.settled("autoresearch_reviewer_approved_to_coordinator", reviewer, rev)
			rig.settled("agent_run_executing_to_completed", f.retryRun, rig.read(f.retryRun).KVRevision)
			require.Equal(t, "completed", rig.getRun(f.retryRun).PhaseField)
			settleOn(rig, "autoresearch_completed_result_to_origin", f.retryRun)
			require.Equal(t, []string{reviewer}, rig.values(f.retryLoop, "autoresearch.reply.approved"))
			settleOn(rig, "autoresearch_retry_origin_approved_to_coordinator", f.retryLoop)
			requireRetryReply(t, rig, f, "terminal", reviewer)
		})
	}

	t.Run("descendant clarification", func(t *testing.T) {
		f := newRetryFixture(rig, failures["failed propose (lineage only)"])
		retryAndStartBaseline(t, rig, &f)
		propose, rev := seedDescendant(rig, f, 2, map[string]any{
			"agent.loop.role": "autoresearch-propose", "agent.loop.outcome": "success", "coordinator.decision.next-action": "needs_clarification",
		})
		rig.settled("autoresearch_descended_needs_clarification_replan", propose, rev)
		settleOn(rig, "autoresearch_clarification_result_to_origin", f.retryRun)
		require.Equal(t, []string{propose}, rig.values(f.retryLoop, "autoresearch.reply.clarification"))
		settleOn(rig, "autoresearch_retry_origin_clarification_to_coordinator", f.retryLoop)
		requireRetryReply(t, rig, f, "rejecting", propose)
	})

	t.Run("retry fails again", func(t *testing.T) {
		f := newRetryFixture(rig, failures["failed baseline"])
		retryAndStartBaseline(t, rig, &f)
		synth, rev := seedDescendant(rig, f, 3, map[string]any{"agent.loop.role": "autoresearch-synthesize", "agent.loop.outcome": "failed"})
		rig.settled("autoresearch_loop_failed_run_outcome", synth, rev)
		rig.settled("agent_run_executing_to_failed", f.retryRun, rig.read(f.retryRun).KVRevision)
		require.Equal(t, "failed", rig.getRun(f.retryRun).PhaseField)
		settleOn(rig, "autoresearch_failed_result_to_origin", f.retryRun)
		require.Equal(t, []string{synth}, rig.values(f.retryLoop, "autoresearch.reply.failed"))
		settleOn(rig, "autoresearch_retry_origin_failed_to_coordinator", f.retryLoop)
		requireRetryReply(t, rig, f, "failed", synth)
	})

	// The retry baseline itself fails (12 → agent-run/04 → 18 → 19b), and the
	// operator retries that baseline: a new run links to R under C, and a
	// repeat on the original failed loop is refused because R has left
	// dispatched.
	t.Run("failed retry baseline is retried", func(t *testing.T) {
		f := newRetryFixture(rig, failures["failed propose (lineage only)"])
		retryAndStartBaseline(t, rig, &f)
		rig.settled("autoresearch_baseline_loop_failed_run_outcome", f.retryLoop, rig.set(f.retryLoop, "agent.loop.outcome", "failed"))
		rig.settled("agent_run_executing_to_failed", f.retryRun, rig.read(f.retryRun).KVRevision)
		settleOn(rig, "autoresearch_failed_result_to_origin", f.retryRun)
		settleOn(rig, "autoresearch_retry_origin_failed_to_coordinator", f.retryLoop)
		requireRetryReply(t, rig, f, "failed", f.retryLoop)

		h := newRetryHandler(rig)
		require.NoError(t, h.HandleDecision(rig.ctx, chainpause.DecisionRequest{FailedLoopID: f.retry, Verb: "retry"}, "op"))
		tasks := rig.drainTasks()
		require.Len(t, tasks, 1)
		second := tasks[0]
		require.Equal(t, "autoresearch-baseline", second.Role)
		require.NotEqual(t, f.retry, second.RunID)
		require.Equal(t, second.LoopID, second.RunID)
		require.Equal(t, f.coord, second.ParentLoopID, "C stays the parent of the second retry")
		require.Equal(t, []string{f.retryRun}, rig.values(rig.runID(second.RunID), "agent.run.parent-entity-id"))

		err := h.HandleDecision(rig.ctx, chainpause.DecisionRequest{FailedLoopID: f.failedLoop, Verb: "retry"}, "op")
		require.ErrorIs(t, err, chainpause.ErrRetryStarted)
		require.Empty(t, rig.drainTasks())
	})
}

// TestAutoresearchRetryReplyRejectsOtherShapes covers the shapes 15b must not
// answer for: a linked run whose origin is C (14's same-instance guard keeps
// its approval off every loop) and an ordinary baseline whose loop run is C.
//
// spec: openspec/changes/chainpause-retry-run/specs/framework-adoption/spec.md#Requirement: Autoresearch returns use the run's authoritative origin
func TestAutoresearchRetryReplyRejectsOtherShapes(t *testing.T) {
	rig := startRuleRig(t, retryRigRules, nil)
	token := func(k int) string { return fmt.Sprintf("%08d-0000-4000-8000-%012d", 990, k) }
	coord, other := token(1), token(2)
	coordLoop := rig.loopID(coord)
	rig.seed(coordLoop, map[string]any{"agent.loop.role": "coordinator", "coordinator.decision.next-action": "autoresearch"})

	// A parent-linked run keyed by other but rooted at C, as the rejected
	// origin=C design would mint it.
	linked := rig.run(other, "completed", coordLoop)
	rig.set(linked, "agent.run.parent-entity-id", rig.runID(coord))
	rig.seed(rig.loopID(other), map[string]any{
		"agent.loop.role": "autoresearch-baseline", "agent.loop.run": other, "agent.run.entity-id": linked,
	})
	rig.settled("autoresearch_completed_result_to_origin", linked, rig.set(linked, "autoresearch.reply.approved", rig.loopID(token(3))))
	require.Empty(t, rig.values(coordLoop, "autoresearch.reply.approved"), "a parent link alone never authorizes forwarding")
	require.Empty(t, rig.values(rig.loopID(other), "autoresearch.reply.approved"))

	// An ordinary rule-01 baseline: its loop run is C, not its own instance.
	ordinary := rig.loopID(token(4))
	rig.seed(ordinary, map[string]any{
		"agent.loop.role": "autoresearch-baseline", "agent.loop.run": coord, "agent.run.entity-id": rig.runID(coord),
		"autoresearch.reply.approved": rig.loopID(token(5)),
	})
	settleOn(rig, "autoresearch_retry_origin_approved_to_coordinator", ordinary)
	require.Empty(t, rig.drainTasks(), "15b must not answer for a non-self-rooted baseline")
}
