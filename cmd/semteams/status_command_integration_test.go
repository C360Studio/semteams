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

// TestStatusCommandStartsResearch sends /status through the composed product,
// with and without a request, and follows it to the research planner. The mock
// model answers every loop with decide(research), which is the coordinator's
// part; the planner's allowlist refuses that answer, so nothing runs past it.
// Whether a real model routes the hint this way is not tested here.
//
// spec: openspec/specs/status-report-github-read/spec.md#Requirement: Status report execution via the research pack and `/status` operator command
func TestStatusCommandStartsResearch(t *testing.T) {
	model := mock.NewOpenAIServer().WithFixture(&mock.Fixture{
		Name: "status-command",
		Responses: []mock.FixtureResponse{{ToolCall: &mock.FixtureToolCall{
			Name: "decide", ArgumentsJSON: `{"action":"research","reason":"A status report was asked for."}`,
		}}},
	})
	require.NoError(t, model.Start("127.0.0.1:0"))
	t.Cleanup(func() { require.NoError(t, model.Stop()) })

	rig := startComposedRig(t, []string{"research/01-coordinator-research-spawn.json"}, model.URL())
	requireComposedStarted(t, rig)

	for _, tc := range []struct{ name, content, prompt string }{
		{"bare", "/status", "@status Report the status of all configured projects."},
		{"request", "/status semteams since Monday", "@status semteams since Monday"},
	} {
		msg := &agentic.UserMessage{
			MessageID: "status-" + tc.name, ChannelType: "web", ChannelID: "status-" + tc.name,
			UserID: "operator", Content: tc.content, Timestamp: time.Now().UTC(),
		}
		require.NoError(t, msg.Validate())
		wire, err := json.Marshal(message.NewBaseMessage(msg.Schema(), msg, "status-command-test"))
		require.NoError(t, err)
		require.NoError(t, rig.broker.Client.PublishToStream(rig.ctx, "user.message.web", wire))

		var prompts, planners []string
		require.Eventually(t, func() bool {
			for _, task := range rig.drainTasks() {
				switch task.Role {
				case "researcher-research-plan":
					planners = append(planners, task.Prompt)
				default:
					prompts = append(prompts, strings.TrimSpace(task.Prompt))
				}
			}
			return len(prompts) > 0 && len(planners) > 0
		}, 30*time.Second, 50*time.Millisecond, "%s never reached both the coordinator and the planner", tc.content)
		require.Equal(t, []string{tc.prompt}, prompts)
		require.Len(t, planners, 1)
	}
}
