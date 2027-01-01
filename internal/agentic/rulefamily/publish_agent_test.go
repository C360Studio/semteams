package rulefamily_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/pkg/lifecycle"
	"github.com/c360studio/semengine/processor/rule"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/internal/agentic/agentrun"
	"github.com/c360studio/semteams/internal/agentic/rulefamily"
	"github.com/stretchr/testify/require"
)

const (
	firingLoop  = "acme.ops.agentic-loop.agent.execution.3f2b7c18-91a4-4f0e-8b2d-6c5a0e7d1f34"
	answeredRun = "acme.ops.chain.agent.execution.b6a4d0c2-5e18-4a7b-9f31-2d8c47e6b501"
)

// runStore holds runs by entity ID; a run it does not hold cannot be read.
type runStore map[string]*agentrun.AgentRun

func (s runStore) Get(_ context.Context, _, id string) (lifecycle.Participant, error) {
	if run, ok := s[id]; ok {
		return run, nil
	}
	return nil, errors.New("run store unavailable")
}

func (s runStore) Create(_ context.Context, p lifecycle.Participant) error {
	s[p.EntityID()] = p.(*agentrun.AgentRun)
	return nil
}

type discardOutputs struct{ published int }

func (o *discardOutputs) Publish(context.Context, string, []byte) error { o.published++; return nil }
func (o *discardOutputs) AddTriple(context.Context, string, string, any) error {
	return nil
}

// TestRunScopeNewCarriesTheWorkItem covers where a new run's work item comes
// from: the firing loop's own reference, else that of the run the loop is in
// (a replan or an answer). A run that cannot be read costs the link, never the
// work, and says so in one error.
//
// spec: observable-work / A run started for a work item records the item
func TestRunScopeNewCarriesTheWorkItem(t *testing.T) {
	const ownRun = "acme.ops.chain.agent.execution.3f2b7c18-91a4-4f0e-8b2d-6c5a0e7d1f34"
	for _, tc := range []struct {
		name   string
		facts  map[string]any
		stored *agentrun.AgentRun
		want   string
		errors int
	}{
		{name: "from the firing loop", facts: map[string]any{"run.issue.ref": "acme/widgets#7"}, want: "acme/widgets#7"},
		{
			name:   "the loop's own before its run's",
			facts:  map[string]any{"run.issue.ref": "acme/widgets#7", "agent.run.entity-id": answeredRun},
			stored: &agentrun.AgentRun{EntityIDField: answeredRun, IssueRef: "acme/other#8"},
			want:   "acme/widgets#7",
		},
		{
			name:   "from the run the loop is in",
			facts:  map[string]any{"agent.run.entity-id": answeredRun},
			stored: &agentrun.AgentRun{EntityIDField: answeredRun, IssueRef: "acme/other#8"},
			want:   "acme/other#8",
		},
		{
			name:   "that run has none",
			facts:  map[string]any{"agent.run.entity-id": answeredRun},
			stored: &agentrun.AgentRun{EntityIDField: answeredRun},
		},
		{name: "no reference and no run", facts: map[string]any{"agent.loop.role": "coordinator"}},
		{name: "that run cannot be read", facts: map[string]any{"agent.run.entity-id": answeredRun}, errors: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runs := runStore{}
			if tc.stored != nil {
				runs[tc.stored.EntityIDField] = tc.stored
			}
			var logs bytes.Buffer
			handler := rulefamily.NewPublishAgentHandler(rulefamily.Config{
				Platform: types.PlatformMeta{Org: "acme", Platform: "ops"}, Lifecycle: runs,
				Logger: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelError})),
			})
			entity := &graph.EntityState{ID: firingLoop}
			for predicate, object := range tc.facts {
				entity.Triples = append(entity.Triples, message.Triple{Subject: firingLoop, Predicate: predicate, Object: object})
			}
			body, err := json.Marshal(map[string]any{
				"subject": "agent.task.research", "role": "researcher-research-plan", "model": "mock",
				"prompt": "Plan it", "run_scope": "new", "loop_max_iterations": "3",
			})
			require.NoError(t, err)
			action := rule.Action{Type: rulefamily.ActionTypePublishAgent, Body: body}
			require.NoError(t, handler.Check(action))
			out := &discardOutputs{}
			require.NoError(t, handler.Run(t.Context(), action, &rule.ExecutionContext{EntityID: firingLoop, Entity: entity}, out))

			require.Equal(t, 1, out.published, "the work starts either way")
			require.Contains(t, runs, ownRun)
			require.Equal(t, tc.want, runs[ownRun].IssueRef)
			require.Equal(t, tc.errors, strings.Count(logs.String(), "level=ERROR"), logs.String())
		})
	}
}
