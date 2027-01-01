package chainpause

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/pkg/lifecycle"
	rulepkg "github.com/c360studio/semengine/processor/rule"
	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/internal/agentic/agentrun"
	agvocab "github.com/c360studio/semteams/internal/agentic/vocab"
	"github.com/google/uuid"
)

// Test identities. Loop tokens are canonical UUIDs (agentrun.Mint refuses others).
const (
	coordLoop   = "11111111-1111-4111-8111-111111111111"
	failedLoop  = "22222222-2222-4222-8222-222222222222"
	earlierLoop = "33333333-3333-4333-8333-333333333333"
)

func loopEnt(id string) string { return agentic.LoopExecutionEntityID("c360", "test", id) }
func runEnt(id string) string  { return testChainEntityID(id) }

// events records publishes and triple writes in one order, so tests can assert
// that the handoff lands after the publish.
type events struct {
	mu  sync.Mutex
	log []string
}

func (e *events) add(s string) { e.mu.Lock(); e.log = append(e.log, s); e.mu.Unlock() }

type orderedTasks struct {
	ev    *events
	calls []publishCall
	err   error
}

type publishCall struct {
	subject string
	task    *agentic.TaskMessage
}

func (o *orderedTasks) PublishTask(_ context.Context, subject string, task *agentic.TaskMessage) error {
	if o.err != nil {
		return o.err
	}
	o.calls = append(o.calls, publishCall{subject: subject, task: task})
	o.ev.add("publish")
	return nil
}

// orderedTriples records triples; failOn names a predicate whose write fails.
type orderedTriples struct {
	ev      *events
	triples []message.Triple
	failOn  string
}

func (o *orderedTriples) Append(_ context.Context, triples []message.Triple) error {
	for _, tr := range triples {
		if tr.Predicate == o.failOn {
			return errors.New("triple write refused")
		}
	}
	o.triples = append(o.triples, triples...)
	for _, tr := range triples {
		o.ev.add("triple:" + tr.Predicate)
	}
	return nil
}

func (o *orderedTriples) find(subject, predicate string) []string {
	var out []string
	for _, tr := range o.triples {
		if tr.Subject == subject && tr.Predicate == predicate {
			out = append(out, fmt.Sprint(tr.Object))
		}
	}
	return out
}

// fakeGraph serves ReadEntityAll from a fixed map; absent entities read empty.
type fakeGraph struct {
	entities map[string]map[string][]any
	err      error
}

func (g *fakeGraph) ReadEntityAll(_ context.Context, id string) (map[string][]any, error) {
	if g.err != nil {
		return nil, g.err
	}
	if e, ok := g.entities[id]; ok {
		return e, nil
	}
	return map[string][]any{}, nil
}

// fakeRuns is an in-memory agent-run lifecycle store.
type fakeRuns struct {
	runs      map[string]*agentrun.AgentRun
	createErr error
	minted    []*agentrun.AgentRun
}

func (f *fakeRuns) Get(_ context.Context, _, id string) (lifecycle.Participant, error) {
	r, ok := f.runs[id]
	if !ok {
		return nil, errors.New("not found")
	}
	return r, nil
}

func (f *fakeRuns) Create(_ context.Context, initial lifecycle.Participant) error {
	if f.createErr != nil {
		return f.createErr
	}
	run := initial.(*agentrun.AgentRun)
	if _, ok := f.runs[run.EntityID()]; ok {
		return lifecycle.ErrAlreadyExists
	}
	f.runs[run.EntityID()] = run
	f.minted = append(f.minted, run)
	return nil
}

// fileRules serves the repository's spawn rules as written, so every
// first-step assertion compares against the real rule (task 2.2).
type fileRules struct{ t *testing.T }

func (f fileRules) GetRule(_ context.Context, id string) (*rulepkg.Definition, error) {
	files := map[string]string{
		researchRetry.spawnRuleID:     "research/01-coordinator-research-spawn.json",
		autoresearchRetry.spawnRuleID: "autoresearch/01-coordinator-autoresearch-spawn.json",
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "configs", "rules", files[id]))
	if err != nil {
		f.t.Fatalf("read rule %s: %v", id, err)
	}
	var def rulepkg.Definition
	if err := json.Unmarshal(data, &def); err != nil {
		f.t.Fatalf("decode rule %s: %v", id, err)
	}
	return &def, nil
}

// spawnBody returns the rule file's publish_agent action as a generic map.
func spawnBody(t *testing.T, id string) map[string]any {
	t.Helper()
	def, _ := fileRules{t}.GetRule(context.Background(), id)
	var body map[string]any
	if err := json.Unmarshal(def.OnEnter[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	return body
}

type namedTools struct{}

func (namedTools) ListTools() []agentic.ToolDefinition {
	names := []string{"read_loop_result", "emit_plan", "scratchpad", "decide", "bash", "emit_autoresearch_baseline"}
	out := make([]agentic.ToolDefinition, 0, len(names))
	for _, n := range names {
		out = append(out, agentic.ToolDefinition{Name: n})
	}
	return out
}

type harness struct {
	h       *DecisionHandler
	ev      *events
	tasks   *orderedTasks
	triples *orderedTriples
	graph   *fakeGraph
	runs    *fakeRuns
}

// newHarness builds a graph with a coordinator C that decided category, a
// root run keyed by C, and a failed loop L of role whose anchor is that run.
func newHarness(t *testing.T, role, category string) *harness {
	t.Helper()
	ev := &events{}
	g := &fakeGraph{entities: map[string]map[string][]any{
		loopEnt(coordLoop): {
			agvocab.LoopRole:              {"coordinator"},
			agvocab.CoordinatorNextAction: {category},
		},
		runEnt(coordLoop): {
			agvocab.RunOriginEntityID: {loopEnt(coordLoop)},
		},
		loopEnt(failedLoop): {
			agvocab.LoopRole:        {role},
			agvocab.LoopOutcome:     {"failed"},
			agvocab.LoopRunEntityID: {runEnt(coordLoop)},
		},
	}}
	hs := &harness{
		ev:      ev,
		tasks:   &orderedTasks{ev: ev},
		triples: &orderedTriples{ev: ev},
		graph:   g,
		runs:    &fakeRuns{runs: map[string]*agentrun.AgentRun{}},
	}
	hs.h = NewDecisionHandler(DecisionDeps{
		Publisher: hs.triples, Tasks: hs.tasks, Entities: g, Runs: hs.runs,
		Rules: fileRules{t}, Tools: namedTools{}, Platform: testPlatform(),
	})
	return hs
}

func (hs *harness) retry() error {
	return hs.h.HandleDecision(context.Background(), DecisionRequest{FailedLoopID: failedLoop, Verb: "retry"}, "op")
}

func (hs *harness) assertNothingWritten(t *testing.T) {
	t.Helper()
	if len(hs.tasks.calls) != 0 || len(hs.triples.triples) != 0 || len(hs.runs.minted) != 0 {
		t.Fatalf("refused retry wrote state: %d publishes, %d triples, %d mints",
			len(hs.tasks.calls), len(hs.triples.triples), len(hs.runs.minted))
	}
}

// expectedRetryLoop is the UUIDv5 of the failed loop under the retry namespace,
// computed with the uuid package directly rather than through planRetry.
func expectedRetryLoop() string {
	return uuid.NewSHA1(uuid.MustParse("8f0b6c4e-2d7a-4e1b-9c35-6a0d4f2e7b19"), []byte(failedLoop)).String()
}

func toolNames(defs []agentic.ToolDefinition) []any {
	out := make([]any, 0, len(defs))
	for _, d := range defs {
		out = append(out, d.Name)
	}
	return out
}

func jsonEqual(t *testing.T, label string, got, want any) {
	t.Helper()
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	if string(g) != string(w) {
		t.Errorf("%s = %s, want %s", label, g, w)
	}
}

// assertFirstStep checks the published task against the spawn rule file:
// every structural field as written, C where the rule's $entity.instance
// names the coordinator, R where it names the run (task 2.2).
func assertFirstStep(t *testing.T, call publishCall, ruleID string, runFields map[string]bool) {
	t.Helper()
	body := spawnBody(t, ruleID)
	r := expectedRetryLoop()
	task := call.task
	if call.subject != body["subject"] {
		t.Errorf("subject = %q, want %q", call.subject, body["subject"])
	}
	if task.Role != body["role"] || task.Model != body["model"] {
		t.Errorf("role/model = %q/%q, want %v/%v", task.Role, task.Model, body["role"], body["model"])
	}
	if task.MaxIterations == nil || fmt.Sprint(*task.MaxIterations) != body["loop_max_iterations"] {
		t.Errorf("max iterations = %v, want %v", task.MaxIterations, body["loop_max_iterations"])
	}
	jsonEqual(t, "tools", toolNames(task.Tools), body["tools"])
	jsonEqual(t, "tool_choice", task.ToolChoice, body["tool_choice"])
	jsonEqual(t, "action allowlist", task.Metadata[agentic.MetadataKeyDecideActionAllowlist], body["action_allowlist"])
	for key, value := range body["properties"].(map[string]any) {
		want := value
		if s, ok := value.(string); ok {
			instance := coordLoop
			if runFields[key] {
				instance = r
			}
			want = strings.ReplaceAll(s, "$entity.instance", instance)
		}
		if task.Metadata[key] != want {
			t.Errorf("property %s = %v, want %v", key, task.Metadata[key], want)
		}
	}
	if related, ok := body["related_loops"].(map[string]any); ok {
		got, _ := task.Metadata[agentic.MetadataKeyRelatedLoops].(map[string]any)
		for label := range related {
			if got[label] != r {
				t.Errorf("related_loops[%s] = %v, want the retry loop %s", label, got[label], r)
			}
		}
	}
	wantPrompt := strings.ReplaceAll(body["prompt"].(string), "$entity.instance", coordLoop)
	if !strings.HasSuffix(task.Prompt, wantPrompt) || strings.Contains(task.Prompt, "$entity") {
		t.Errorf("prompt does not carry the rule prompt with the coordinator substituted:\n%s", task.Prompt)
	}
	if task.LoopID != r || task.RunID != r || task.ParentLoopID != coordLoop {
		t.Errorf("LoopID/RunID/ParentLoopID = %q/%q/%q, want %q/%q/%q", task.LoopID, task.RunID, task.ParentLoopID, r, r, coordLoop)
	}
}

// TestRetry_ResearchPlannerStartsSelfOriginLinkedRun covers the planner path:
// the retry mints a run keyed by R whose origin is loop(R), links it to the
// failed run, publishes the planner, and stamps the handoff only afterwards.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Operator retry continues in a linked run
func TestRetry_ResearchPlannerStartsSelfOriginLinkedRun(t *testing.T) {
	hs := newHarness(t, "researcher-research-plan", "research")
	if err := hs.retry(); err != nil {
		t.Fatalf("retry: %v", err)
	}
	r := expectedRetryLoop()
	if len(hs.tasks.calls) != 1 {
		t.Fatalf("published %d tasks, want 1", len(hs.tasks.calls))
	}
	assertFirstStep(t, hs.tasks.calls[0], researchRetry.spawnRuleID, nil)

	if len(hs.runs.minted) != 1 {
		t.Fatalf("minted %d runs, want 1", len(hs.runs.minted))
	}
	minted := hs.runs.minted[0]
	if minted.EntityID() != runEnt(r) || minted.OriginEntityID != loopEnt(r) {
		t.Errorf("minted run %q origin %q, want %q origin %q", minted.EntityID(), minted.OriginEntityID, runEnt(r), loopEnt(r))
	}
	if got := hs.triples.find(runEnt(r), "agent.run.parent-entity-id"); len(got) != 1 || got[0] != runEnt(coordLoop) {
		t.Errorf("parent link = %v, want [%s]", got, runEnt(coordLoop))
	}
	if got := hs.triples.find(runEnt(r), "agent.run.handoff"); len(got) != 1 || got[0] != coordLoop {
		t.Errorf("handoff = %v, want [%s]", got, coordLoop)
	}
	order := strings.Join(hs.ev.log, ",")
	if !strings.Contains(order, "triple:agent.run.parent-entity-id") ||
		strings.Index(order, "triple:agent.run.parent-entity-id") > strings.Index(order, "publish") ||
		strings.Index(order, "publish") > strings.Index(order, "triple:agent.run.handoff") {
		t.Errorf("order = %s, want parent link < publish < handoff", order)
	}
	if got := hs.triples.find(runEnt(coordLoop), "chain.decision.resumed-task-id"); len(got) != 1 || got[0] != hs.tasks.calls[0].task.TaskID {
		t.Errorf("resumed-task-id on failed run = %v", got)
	}
}

// TestRetry_ResearchLaterRolesRestartFromPlanning covers gather, synthesis and
// review failures: each restarts at the planner so the fan-out and join belong
// to the retry run.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Operator retry continues in a linked run
func TestRetry_ResearchLaterRolesRestartFromPlanning(t *testing.T) {
	for _, role := range []string{"researcher-research-gather", "researcher-research-synthesize", "reviewer-research"} {
		t.Run(role, func(t *testing.T) {
			hs := newHarness(t, role, "research")
			if err := hs.retry(); err != nil {
				t.Fatalf("retry: %v", err)
			}
			if len(hs.tasks.calls) != 1 || hs.tasks.calls[0].task.Role != "researcher-research-plan" {
				t.Fatalf("published %+v, want one planner", hs.tasks.calls)
			}
		})
	}
}

// TestRetry_AutoresearchLineageOnlyStartsBaselineOnRetryRun covers a failed
// propose that carries only the lineage anchor: the retry starts the baseline
// with R as its run lineage and run_loop_id (so cap and baseline land on R)
// and C as its parent and read target.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Operator retry continues in a linked run
func TestRetry_AutoresearchLineageOnlyStartsBaselineOnRetryRun(t *testing.T) {
	hs := newHarness(t, "autoresearch-propose", "autoresearch")
	failed := hs.graph.entities[loopEnt(failedLoop)]
	delete(failed, agvocab.LoopRunEntityID)
	failed["agent.lineage.run-loop-entity-id"] = []any{runEnt(coordLoop)}
	if err := hs.retry(); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if len(hs.tasks.calls) != 1 {
		t.Fatalf("published %d tasks, want 1", len(hs.tasks.calls))
	}
	assertFirstStep(t, hs.tasks.calls[0], autoresearchRetry.spawnRuleID, map[string]bool{"run_loop_id": true})
	related := hs.tasks.calls[0].task.Metadata[agentic.MetadataKeyRelatedLoops].(map[string]any)
	if related["autoresearch-run"] == coordLoop {
		t.Error("autoresearch-run lineage names the coordinator; the baseline would write cap and baseline to the failed run")
	}
}

// TestRetry_WalksParentRunsToRootCoordinator covers a retry of a loop inside an
// earlier retry run: the root coordinator is found through the parent link.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Operator retry continues in a linked run
func TestRetry_WalksParentRunsToRootCoordinator(t *testing.T) {
	hs := newHarness(t, "researcher-research-gather", "research")
	hs.graph.entities[runEnt(earlierLoop)] = map[string][]any{
		agvocab.RunOriginEntityID:    {loopEnt(earlierLoop)},
		"agent.run.parent-entity-id": {runEnt(coordLoop)},
	}
	hs.graph.entities[loopEnt(failedLoop)][agvocab.LoopRunEntityID] = []any{runEnt(earlierLoop)}
	if err := hs.retry(); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if got := hs.tasks.calls[0].task.ParentLoopID; got != coordLoop {
		t.Errorf("ParentLoopID = %q, want root coordinator %q", got, coordLoop)
	}
	if got := hs.triples.find(runEnt(expectedRetryLoop()), "agent.run.parent-entity-id"); len(got) != 1 || got[0] != runEnt(earlierLoop) {
		t.Errorf("parent link = %v, want the failed (earlier retry) run", got)
	}
}

// TestRetry_KeepsTheFailedRunsWorkItem: the retry run is started for the item
// the failed run was started for, and for none when that run has none.
//
// spec: observable-work / A run started for a work item records the item
func TestRetry_KeepsTheFailedRunsWorkItem(t *testing.T) {
	for _, want := range []string{"acme/widgets#7", ""} {
		hs := newHarness(t, "researcher-research-gather", "research")
		// The failed run is itself a retry: its own reference counts, not the root's.
		failed := map[string][]any{
			agvocab.RunOriginEntityID:    {loopEnt(earlierLoop)},
			"agent.run.parent-entity-id": {runEnt(coordLoop)},
		}
		if want != "" {
			failed["run.issue.ref"] = []any{want}
		}
		hs.graph.entities[runEnt(earlierLoop)] = failed
		hs.graph.entities[runEnt(coordLoop)]["run.issue.ref"] = []any{"acme/root#1"}
		hs.graph.entities[loopEnt(failedLoop)][agvocab.LoopRunEntityID] = []any{runEnt(earlierLoop)}
		if err := hs.retry(); err != nil {
			t.Fatalf("retry: %v", err)
		}
		if got := hs.runs.minted[0].IssueRef; got != want {
			t.Errorf("retry run issue ref = %q, want %q", got, want)
		}
	}
}

// TestRetry_InvalidInputPublishesNothing covers every refused input: each maps
// to HTTP 400 and leaves no publish, triple or mint behind.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Operator retry continues in a linked run
func TestRetry_InvalidInputPublishesNothing(t *testing.T) {
	cases := map[string]func(hs *harness){
		"non-retryable role": func(hs *harness) { hs.graph.entities[loopEnt(failedLoop)][agvocab.LoopRole] = []any{"dispatch"} },
		"successful loop":    func(hs *harness) { hs.graph.entities[loopEnt(failedLoop)][agvocab.LoopOutcome] = []any{"success"} },
		"no anchor":          func(hs *harness) { delete(hs.graph.entities[loopEnt(failedLoop)], agvocab.LoopRunEntityID) },
		"two anchors": func(hs *harness) {
			hs.graph.entities[loopEnt(failedLoop)][agvocab.LoopRunEntityID] = []any{runEnt(coordLoop), runEnt(earlierLoop)}
		},
		"direct and lineage anchors disagree": func(hs *harness) {
			hs.graph.entities[loopEnt(failedLoop)]["agent.lineage.run-loop-entity-id"] = []any{runEnt(earlierLoop)}
		},
		"empty anchor": func(hs *harness) {
			hs.graph.entities[loopEnt(failedLoop)][agvocab.LoopRunEntityID] = []any{""}
		},
		"origin not a coordinator": func(hs *harness) {
			hs.graph.entities[loopEnt(coordLoop)][agvocab.LoopRole] = []any{"reviewer-research"}
		},
		"coordinator decided another pack": func(hs *harness) {
			hs.graph.entities[loopEnt(coordLoop)][agvocab.CoordinatorNextAction] = []any{"autoresearch"}
		},
		"foreign origin": func(hs *harness) {
			hs.graph.entities[runEnt(coordLoop)][agvocab.RunOriginEntityID] = []any{agentic.LoopExecutionEntityID("c360", "other", coordLoop)}
		},
		"parent-link-only run without origin": func(hs *harness) {
			delete(hs.graph.entities[runEnt(coordLoop)], agvocab.RunOriginEntityID)
		},
		"two parent links": func(hs *harness) {
			hs.graph.entities[runEnt(coordLoop)]["agent.run.parent-entity-id"] = []any{runEnt(earlierLoop), runEnt(failedLoop)}
		},
		"parent cycle": func(hs *harness) {
			hs.graph.entities[runEnt(coordLoop)]["agent.run.parent-entity-id"] = []any{runEnt(coordLoop)}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			hs := newHarness(t, "researcher-research-plan", "research")
			mutate(hs)
			err := hs.retry()
			if !errors.Is(err, ErrInvalidDecision) || decisionErrorStatus(err) != http.StatusBadRequest {
				t.Fatalf("err = %v (status %d), want ErrInvalidDecision / 400", err, decisionErrorStatus(err))
			}
			hs.assertNothingWritten(t)
		})
	}
}

// TestRetry_FailedSetupPublishesNothing covers a mint failure and a parent-link
// failure: the retry returns an error and publishes no task.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Operator retry continues in a linked run
func TestRetry_FailedSetupPublishesNothing(t *testing.T) {
	t.Run("mint", func(t *testing.T) {
		hs := newHarness(t, "researcher-research-plan", "research")
		hs.runs.createErr = errors.New("lifecycle store down")
		if err := hs.retry(); err == nil || decisionErrorStatus(err) != http.StatusInternalServerError {
			t.Fatalf("err = %v, want a 500 error", err)
		}
		if len(hs.tasks.calls) != 0 {
			t.Fatal("published a task after a failed mint")
		}
	})
	t.Run("parent link", func(t *testing.T) {
		hs := newHarness(t, "researcher-research-plan", "research")
		hs.triples.failOn = "agent.run.parent-entity-id"
		if err := hs.retry(); err == nil {
			t.Fatal("want an error when the parent link cannot be written")
		}
		if len(hs.tasks.calls) != 0 {
			t.Fatal("published a task without a parent link")
		}
	})
	t.Run("handoff after publish", func(t *testing.T) {
		hs := newHarness(t, "researcher-research-plan", "research")
		hs.triples.failOn = "agent.run.handoff"
		if err := hs.retry(); err == nil || !strings.Contains(err.Error(), "repeat the decision") {
			t.Fatalf("err = %v, want the handoff error naming the repeat", err)
		}
		if len(hs.tasks.calls) != 1 {
			t.Fatalf("published %d tasks, want 1", len(hs.tasks.calls))
		}
	})
}

// TestRetry_RepeatedDecision covers the repeat matrix: a retry run that left
// "dispatched" is refused with 409; in "dispatched" the task is published only
// when the retry loop does not exist yet, otherwise only the handoff is stamped.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Operator retry continues in a linked run
func TestRetry_RepeatedDecision(t *testing.T) {
	r := expectedRetryLoop()
	seed := func(hs *harness, phase string) {
		hs.runs.runs[runEnt(r)] = &agentrun.AgentRun{EntityIDField: runEnt(r), PhaseField: phase, OriginEntityID: loopEnt(r)}
	}
	for _, phase := range []string{"executing", "completed", "failed", "awaiting_approval"} {
		t.Run(phase, func(t *testing.T) {
			hs := newHarness(t, "researcher-research-plan", "research")
			seed(hs, phase)
			err := hs.retry()
			if !errors.Is(err, ErrRetryStarted) || decisionErrorStatus(err) != http.StatusConflict {
				t.Fatalf("err = %v, want ErrRetryStarted / 409", err)
			}
			if len(hs.tasks.calls) != 0 {
				t.Fatal("published into a started retry run")
			}
		})
	}
	t.Run("dispatched without loop", func(t *testing.T) {
		hs := newHarness(t, "researcher-research-plan", "research")
		seed(hs, "dispatched")
		if err := hs.retry(); err != nil {
			t.Fatalf("retry: %v", err)
		}
		if len(hs.tasks.calls) != 1 {
			t.Fatalf("published %d tasks, want 1", len(hs.tasks.calls))
		}
	})
	t.Run("dispatched with loop", func(t *testing.T) {
		hs := newHarness(t, "researcher-research-plan", "research")
		seed(hs, "dispatched")
		hs.graph.entities[loopEnt(r)] = map[string][]any{agvocab.LoopRole: {"researcher-research-plan"}}
		if err := hs.retry(); err != nil {
			t.Fatalf("retry: %v", err)
		}
		if len(hs.tasks.calls) != 0 {
			t.Fatal("republished although the retry loop exists")
		}
		if got := hs.triples.find(runEnt(r), "agent.run.handoff"); len(got) != 1 {
			t.Errorf("handoff = %v, want one stamp", got)
		}
	})
}

// TestDecision_KillAndDeferUseLineageAnchor covers kill and defer on a
// lineage-only loop: their audit triples land on the run the lineage names.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Operator retry continues in a linked run
func TestDecision_KillAndDeferUseLineageAnchor(t *testing.T) {
	for verb, pred := range map[string]string{"kill": "chain.decision.killed-at", "defer": "chain.decision.deferred-at"} {
		t.Run(verb, func(t *testing.T) {
			hs := newHarness(t, "autoresearch-propose", "autoresearch")
			failed := hs.graph.entities[loopEnt(failedLoop)]
			delete(failed, agvocab.LoopRunEntityID)
			failed["agent.lineage.run-loop-entity-id"] = []any{runEnt(coordLoop)}
			if err := hs.h.HandleDecision(context.Background(), DecisionRequest{FailedLoopID: failedLoop, Verb: verb}, "op"); err != nil {
				t.Fatalf("%s: %v", verb, err)
			}
			if len(hs.triples.find(runEnt(coordLoop), pred)) != 1 {
				t.Errorf("%s triple missing on the lineage run", pred)
			}
			if len(hs.tasks.calls) != 0 {
				t.Error("kill/defer published a task")
			}
		})
	}
}

// TestDecision_InputErrors covers verb validation, a malformed loop id and a
// graph read failure, with their HTTP statuses.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Operator retry continues in a linked run
func TestDecision_InputErrors(t *testing.T) {
	cases := []struct {
		name, loop, verb string
		graphErr         error
		status           int
	}{
		{"unknown verb", failedLoop, "rewind", nil, http.StatusBadRequest},
		{"reserved verb", failedLoop, "apply_fix_and_retry", nil, http.StatusBadRequest},
		{"malformed loop id", "c360.test.agentic-loop.agent.execution.x", "retry", nil, http.StatusBadRequest},
		{"graph down", failedLoop, "retry", errors.New("graph KV unavailable"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hs := newHarness(t, "researcher-research-plan", "research")
			hs.graph.err = tc.graphErr
			err := hs.h.HandleDecision(context.Background(), DecisionRequest{FailedLoopID: tc.loop, Verb: tc.verb}, "op")
			if err == nil || decisionErrorStatus(err) != tc.status {
				t.Fatalf("err = %v (status %d), want status %d", err, decisionErrorStatus(err), tc.status)
			}
			hs.assertNothingWritten(t)
		})
	}
}

// TestRetry_RestatedAnchorRetriesTheRetryRun covers a failed retry baseline:
// agentic-loop anchors it to the retry run and a later run_scope "new" publish
// states the same anchor again from another source. The repeated statement is
// one run, so a second retry starts from it: a new run linked to the retry run,
// under the root coordinator.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Operator retry continues in a linked run
func TestRetry_RestatedAnchorRetriesTheRetryRun(t *testing.T) {
	hs := newHarness(t, "autoresearch-baseline", "autoresearch")
	hs.graph.entities[runEnt(earlierLoop)] = map[string][]any{
		agvocab.RunOriginEntityID:    {loopEnt(earlierLoop)},
		"agent.run.parent-entity-id": {runEnt(coordLoop)},
	}
	hs.graph.entities[loopEnt(failedLoop)][agvocab.LoopRunEntityID] = []any{runEnt(earlierLoop), runEnt(earlierLoop)}
	hs.graph.entities[loopEnt(failedLoop)]["agent.lineage.run-loop-entity-id"] = []any{runEnt(earlierLoop)}
	if err := hs.retry(); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if len(hs.tasks.calls) != 1 || hs.tasks.calls[0].task.ParentLoopID != coordLoop {
		t.Fatalf("want one task under the root coordinator, got %d", len(hs.tasks.calls))
	}
	if got := hs.triples.find(runEnt(expectedRetryLoop()), "agent.run.parent-entity-id"); len(got) != 1 || got[0] != runEnt(earlierLoop) {
		t.Errorf("parent link = %v, want the retry run %q", got, runEnt(earlierLoop))
	}
}

// editedRules serves the spawn rules with one extra publish_agent field, as
// after an operator edits the stored rule; the retry cannot decode it.
type editedRules struct{ t *testing.T }

func (e editedRules) GetRule(ctx context.Context, id string) (*rulepkg.Definition, error) {
	def, _ := fileRules(e).GetRule(ctx, id)
	var body map[string]any
	if err := json.Unmarshal(def.OnEnter[0].Body, &body); err != nil {
		e.t.Fatal(err)
	}
	body["filesystem_policy"] = "read_only"
	raw, err := json.Marshal(body)
	if err != nil {
		e.t.Fatal(err)
	}
	def.OnEnter[0].Body = raw
	return def, nil
}

// TestRetry_RepeatedDecisionIgnoresTheCurrentRule covers repeats after the
// spawn rule changed: a started retry run still answers 409 and a dispatched
// one with its loop still gets only the handoff, because neither needs a task.
// A first publish still fails closed on the field it cannot decode.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Operator retry continues in a linked run
func TestRetry_RepeatedDecisionIgnoresTheCurrentRule(t *testing.T) {
	r := expectedRetryLoop()
	setup := func(t *testing.T, phase string) *harness {
		hs := newHarness(t, "researcher-research-plan", "research")
		hs.h.rules = editedRules{t}
		if phase != "" {
			hs.runs.runs[runEnt(r)] = &agentrun.AgentRun{EntityIDField: runEnt(r), PhaseField: phase, OriginEntityID: loopEnt(r)}
		}
		return hs
	}
	t.Run("completed", func(t *testing.T) {
		hs := setup(t, "completed")
		if err := hs.retry(); !errors.Is(err, ErrRetryStarted) || decisionErrorStatus(err) != http.StatusConflict {
			t.Fatalf("err = %v, want ErrRetryStarted / 409", err)
		}
	})
	t.Run("dispatched with loop", func(t *testing.T) {
		hs := setup(t, "dispatched")
		hs.graph.entities[loopEnt(r)] = map[string][]any{agvocab.LoopRole: {"researcher-research-plan"}}
		if err := hs.retry(); err != nil {
			t.Fatalf("retry: %v", err)
		}
		if got := hs.triples.find(runEnt(r), "agent.run.handoff"); len(got) != 1 || len(hs.tasks.calls) != 0 {
			t.Errorf("handoff = %v, publishes = %d; want one handoff and no publish", got, len(hs.tasks.calls))
		}
	})
	t.Run("first publish", func(t *testing.T) {
		hs := setup(t, "")
		err := hs.retry()
		if err == nil || !strings.Contains(err.Error(), "filesystem_policy") {
			t.Fatalf("err = %v, want the undecodable field named", err)
		}
		if len(hs.tasks.calls) != 0 || len(hs.runs.minted) != 0 {
			t.Fatalf("an undecodable first step published %d tasks and minted %d runs", len(hs.tasks.calls), len(hs.runs.minted))
		}
	})
}

// TestRetry_ParentWalkBound covers the 32-edge ancestry bound: a root 32
// parent links up is reached, one more is refused.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Operator retry continues in a linked run
func TestRetry_ParentWalkBound(t *testing.T) {
	for edges, ok := range map[int]bool{31: true, 32: true, 33: false} {
		t.Run(fmt.Sprint(edges), func(t *testing.T) {
			hs := newHarness(t, "researcher-research-plan", "research")
			// runs[0] is the failed loop's run, runs[edges] the root keyed by C.
			runs := make([]string, edges+1)
			runs[edges] = coordLoop
			for i := 0; i < edges; i++ {
				runs[i] = uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprint(i))).String()
			}
			for i := 0; i < edges; i++ {
				hs.graph.entities[runEnt(runs[i])] = map[string][]any{
					agvocab.RunOriginEntityID:    {loopEnt(runs[i])},
					"agent.run.parent-entity-id": {runEnt(runs[i+1])},
				}
			}
			hs.graph.entities[loopEnt(failedLoop)][agvocab.LoopRunEntityID] = []any{runEnt(runs[0])}
			err := hs.retry()
			if ok && err != nil {
				t.Fatalf("retry over %d parent links: %v", edges, err)
			}
			if !ok && (!errors.Is(err, ErrInvalidDecision) || len(hs.tasks.calls) != 0) {
				t.Fatalf("err = %v, want ErrInvalidDecision and no publish", err)
			}
		})
	}
}
