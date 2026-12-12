//go:build integration

package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/service"
	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/test/e2e/mock"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
)

// TestComposedStackRestartRecoversState stops the composed product (loop,
// dispatch, model on an in-process mock model, tools, graph-query, graph-ingest
// and rule) and boots a fresh composition on the same broker store. Boot 1
// stores an override of a shipped rule and completes one loop and its run.
// After the restart the first loop's record in the configured loop bucket and
// the loop and run facts read back unchanged, the stored override (not the
// file's action) fires, every component starts without a stream or consumer
// conflict, and a new loop reaches the loop state complete. Synchronization is
// the rig's bootstrap_complete wait, loop-bucket watches, rule records and
// entity reads; no sleeps.
//
// spec: openspec/changes/semengine-workload-qualification/specs/runtime-composition/spec.md#Requirement: Composed stack restart keeps state on the same store
func TestComposedStackRestartRecoversState(t *testing.T) {
	const (
		respondDirectID = "coordinator_respond_direct"
		overrideReply   = "stored override reply"
		fileReason      = "file default reply"
		runToken        = "77777777-7777-4777-8777-777777777771"
	)
	model := mock.NewOpenAIServer().WithCompletionContent("composed restart answer")
	require.NoError(t, model.Start("127.0.0.1:0"))
	t.Cleanup(func() { require.NoError(t, model.Stop()) })

	rig := startComposedRig(t, []string{
		"agent-run/02-dispatched-to-executing.json",
		"agent-run/03-executing-to-completed.json",
		"coordinator/03b-respond-direct.json",
	}, model.URL())
	requireComposedStarted(t, rig)
	loops := rig.loopBucket()

	// Boot 1: an operator's stored copy of the respond_direct rule replies
	// with a fixed text where the file copies the decision's reason.
	require.NoError(t, rig.rt.rules.SaveRule(rig.ctx, respondDirectID,
		storedRuleEdit(t, "coordinator/03b-respond-direct.json", func(f map[string]any) {
			f["on_enter"].([]any)[0].(map[string]any)["object"] = overrideReply
		})))

	// One loop inside one run, both to their terminal state.
	runID := rig.run(runToken, "dispatched", "")
	first := rig.submitLoop(loops, "restart-first", runToken)
	require.Equal(t, "complete", first.state, "the first loop's own state")
	rig.set(runID, "agent.run.handoff", "restart-first")
	require.Eventually(t, func() bool { return rig.getRun(runID).Phase() == "executing" },
		20*time.Second, 20*time.Millisecond, "agent-run/02 never moved the run to executing")
	rig.set(runID, "agent.run.outcome", "success")
	require.Eventually(t, func() bool { return rig.getRun(runID).Phase() == "completed" },
		20*time.Second, 20*time.Millisecond, "agent-run/03 never completed the run")

	firstRecord, err := loops.Get(rig.ctx, first.loopID)
	require.NoError(t, err)
	loopID := rig.loopID(first.loopID)
	loopFacts := rig.read(loopID)
	runFacts := rig.read(runID)

	rig.restart()
	requireComposedStarted(t, rig)

	// The first loop's persisted record, and the loop and run facts.
	afterRecord, err := loops.Get(rig.ctx, first.loopID)
	require.NoError(t, err, "the first loop's record is gone from the loop bucket after restart")
	require.Equal(t, firstRecord.Revision(), afterRecord.Revision())
	require.JSONEq(t, string(firstRecord.Value()), string(afterRecord.Value()))
	var record struct {
		State  string `json:"state"`
		TaskID string `json:"task_id"`
		RunID  string `json:"run_id"`
	}
	require.NoError(t, json.Unmarshal(afterRecord.Value(), &record))
	require.Equal(t, "complete", record.State)
	require.Equal(t, "restart-first", record.TaskID)
	require.Equal(t, runToken, record.RunID)
	requireSameFacts(t, loopFacts, rig.read(loopID))
	requireSameFacts(t, runFacts, rig.read(runID))
	require.Equal(t, "completed", rig.getRun(runID).Phase())

	// The stored rule, not the file's, is the one in effect.
	coordinator := rig.loopID("77777777-7777-4777-8777-777777777772")
	revision := rig.seed(coordinator, map[string]any{
		"agent.loop.role": "coordinator", "coordinator.decision.next-action": "respond_direct",
		"coordinator.decision.reason": fileReason,
	})
	require.True(t, rig.settled(respondDirectID, coordinator, revision).IsMatching)
	require.Equal(t, []string{overrideReply}, rig.values(coordinator, "coordinator.clarification.reply"))

	// New work completes on the restarted composition.
	second := rig.submitLoop(loops, "restart-second", "")
	require.NotEqual(t, first.loopID, second.loopID)
	require.Equal(t, string(agentic.LoopStateComplete), second.state, "the new loop's own state")
}

// requireComposedStarted requires every composed component to be started
// with no error: a stream or consumer conflict fails a component's start.
func requireComposedStarted(t *testing.T, rig *ruleRig) {
	t.Helper()
	svc, ok := rig.rt.manager.GetService("component-manager")
	require.True(t, ok)
	components, ok := svc.(*service.ComponentManager)
	require.True(t, ok, "component-manager is %T", svc)
	want := append([]string{"graph-ingest", "rule"}, composedRigComponents...)
	require.Eventually(t, func() bool {
		statuses := components.GetComponentStatus()
		for _, name := range want {
			status, ok := statuses[name]
			require.True(t, ok, "component %s was not composed", name)
			require.NoError(t, status.LastError, "component %s", name)
			require.NotEqual(t, component.StateFailed, status.State, "component %s", name)
			if status.State != component.StateStarted {
				return false
			}
		}
		return true
	}, 20*time.Second, 20*time.Millisecond, "the composed components never all started")
}

// loopBucket opens the loop bucket the configured loop component writes,
// read from its kv-write "loops" output.
func (r *ruleRig) loopBucket() jetstream.KeyValue {
	r.t.Helper()
	cfg := ruleRigConfig(r.t, r.broker.URL, r.modelURL, r.rules, r.edit)
	var c struct {
		Ports struct {
			Outputs []struct {
				Name   string `json:"name"`
				Config struct {
					Kind   string `json:"kind"`
					Bucket string `json:"bucket"`
				} `json:"config"`
			} `json:"outputs"`
		} `json:"ports"`
	}
	require.NoError(r.t, json.Unmarshal(cfg.Components["teams-loop"].Config, &c))
	var bucket string
	for _, out := range c.Ports.Outputs {
		if out.Name == "loops" && out.Config.Kind == "kv-write" {
			bucket = out.Config.Bucket
		}
	}
	require.NotEmpty(r.t, bucket, "teams-loop declares no loops kv-write output")
	js, err := r.broker.Client.JetStream()
	require.NoError(r.t, err)
	kv, err := js.KeyValue(r.ctx, bucket)
	require.NoError(r.t, err)
	return kv
}

// submittedLoop is a loop's key in the loop bucket and its terminal state.
type submittedLoop struct {
	loopID string
	state  string
}

// submitLoop publishes a task (in run runToken when set) and watches the loop
// bucket until the loop born for it records a terminal state.
func (r *ruleRig) submitLoop(loops jetstream.KeyValue, taskID, runToken string) submittedLoop {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(r.ctx, 30*time.Second)
	defer cancel()
	watcher, err := loops.WatchAll(ctx)
	require.NoError(r.t, err)
	defer func() { require.NoError(r.t, watcher.Stop()) }()

	task := &agentic.TaskMessage{
		TaskID: taskID, Role: "general", Model: "general", RunID: runToken,
		Prompt: "Answer once.", Tools: []agentic.ToolDefinition{},
	}
	require.NoError(r.t, task.Validate())
	wire, err := json.Marshal(message.NewBaseMessage(task.Schema(), task, "composed-restart"))
	require.NoError(r.t, err)
	require.NoError(r.t, r.broker.Client.PublishToStream(ctx, "agent.task."+task.Role, wire))

	for {
		select {
		case entry := <-watcher.Updates():
			if entry == nil || entry.Operation() != jetstream.KeyValuePut {
				continue
			}
			var rec struct {
				TaskID string `json:"task_id"`
				State  string `json:"state"`
			}
			require.NoError(r.t, json.Unmarshal(entry.Value(), &rec))
			if rec.TaskID == taskID && agentic.LoopState(rec.State).IsTerminal() {
				return submittedLoop{loopID: entry.Key(), state: rec.State}
			}
		case <-ctx.Done():
			require.Fail(r.t, "no terminal loop record", "task %s: %v", taskID, ctx.Err())
		}
	}
}

// requireSameFacts requires an entity to read back at the same revision with
// the same statements.
func requireSameFacts(t *testing.T, before, after *graph.ExactEntity) {
	t.Helper()
	require.Equal(t, before.KVRevision, after.KVRevision, "entity %s was rewritten", before.Entity.ID)
	want, err := json.Marshal(before.Entity.Triples)
	require.NoError(t, err)
	got, err := json.Marshal(after.Entity.Triples)
	require.NoError(t, err)
	require.JSONEq(t, string(want), string(got))
	require.NotEmpty(t, before.Entity.Triples)
}
