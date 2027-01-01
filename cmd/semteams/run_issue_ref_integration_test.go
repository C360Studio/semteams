//go:build integration

package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/test/e2e/mock"
	"github.com/stretchr/testify/require"
)

// TestWorkItemMessageStampsTheRun sends a message that opens with the Work item
// header through the composed product. The mock coordinator decides research, a
// shipped rule starts the run, and both the loop and the run hold the item. The
// planner's allowlist refuses the same mock answer, so nothing runs past it.
//
// spec: observable-work / A run started for a work item records the item
func TestWorkItemMessageStampsTheRun(t *testing.T) {
	rig := startIssueRefRig(t, 0)
	sendIssueRefMessage(t, rig, "stamp", "", "[Work item: C360Studio/SemTeams#464 — Stamp the run]")

	loop := firstCoordinatorLoop(t, rig)
	require.Eventually(t, func() bool {
		_, err := rig.reader.ReadExactEntity(rig.ctx, rig.runID(loop))
		return err == nil
	}, 30*time.Second, 50*time.Millisecond, "the research decision started no run")
	require.Equal(t, []string{"c360studio/semteams#464"}, rig.values(rig.loopID(loop), "run.issue.ref"))
	require.Equal(t, []string{"c360studio/semteams#464"}, rig.values(rig.runID(loop), "run.issue.ref"))
}

// TestContinuedLoopKeepsItsWorkItem: a message for another item that joins a
// working loop changes nothing, because the reference is a birth fact. The mock
// holds its first answer until the second message has joined.
//
// spec: observable-work / A run started for a work item records the item
func TestContinuedLoopKeepsItsWorkItem(t *testing.T) {
	rig := startIssueRefRig(t, 3*time.Second)
	sendIssueRefMessage(t, rig, "first", "", "[Work item: acme/widgets#7 — Ship it]")
	loop := firstCoordinatorLoop(t, rig)
	sendIssueRefMessage(t, rig, "second", loop, "[Work item: acme/other#8 — Another]")

	var joined bool
	require.Eventually(t, func() bool {
		for _, task := range rig.drainTasks() {
			joined = joined || task.LoopID == loop && strings.Contains(task.Prompt, "acme/other#8")
		}
		return joined
	}, 20*time.Second, 50*time.Millisecond, "the second message never reached the loop")
	require.Eventually(t, func() bool {
		_, err := rig.reader.ReadExactEntity(rig.ctx, rig.runID(loop))
		return err == nil
	}, 30*time.Second, 50*time.Millisecond, "the continued loop started no run")
	require.Equal(t, []string{"acme/widgets#7"}, rig.values(rig.loopID(loop), "run.issue.ref"))
	require.Equal(t, []string{"acme/widgets#7"}, rig.values(rig.runID(loop), "run.issue.ref"))
}

func startIssueRefRig(t *testing.T, delay time.Duration) *ruleRig {
	t.Helper()
	model := mock.NewOpenAIServer().WithRequestDelay(delay).WithFixture(&mock.Fixture{
		Name: "run-issue-ref",
		Responses: []mock.FixtureResponse{{ToolCall: &mock.FixtureToolCall{
			Name: "decide", ArgumentsJSON: `{"action":"research","reason":"The work item needs research."}`,
		}}},
	})
	require.NoError(t, model.Start("127.0.0.1:0"))
	t.Cleanup(func() { require.NoError(t, model.Stop()) })
	rig := startComposedRig(t, []string{"research/01-coordinator-research-spawn.json"}, model.URL())
	requireComposedStarted(t, rig)
	return rig
}

func sendIssueRefMessage(t *testing.T, rig *ruleRig, id, replyTo, content string) {
	t.Helper()
	msg := &agentic.UserMessage{
		MessageID: "issue-ref-" + id, ChannelType: "web", ChannelID: "issue-ref-" + id,
		UserID: "operator", Content: content, ReplyTo: replyTo, Timestamp: time.Now().UTC(),
	}
	require.NoError(t, msg.Validate())
	wire, err := json.Marshal(message.NewBaseMessage(msg.Schema(), msg, "run-issue-ref-test"))
	require.NoError(t, err)
	require.NoError(t, rig.broker.Client.PublishToStream(rig.ctx, "user.message.web", wire))
}

// firstCoordinatorLoop returns the loop dispatch created, once it is in the graph.
func firstCoordinatorLoop(t *testing.T, rig *ruleRig) string {
	t.Helper()
	var loop string
	require.Eventually(t, func() bool {
		for _, task := range rig.drainTasks() {
			if loop == "" && task.Role == "coordinator" {
				loop = task.LoopID
			}
		}
		if loop == "" {
			return false
		}
		_, err := rig.reader.ReadExactEntity(rig.ctx, rig.loopID(loop))
		return err == nil
	}, 20*time.Second, 50*time.Millisecond, "the message started no coordinator loop")
	return loop
}
