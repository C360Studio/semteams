package contract

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/payloadregistry"
	"github.com/c360studio/semengine/processor/rule"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/cmd/semteams/research"
	"github.com/c360studio/semteams/cmd/semteams/tools/emitplan"
	"github.com/c360studio/semteams/cmd/semteams/tools/researchdecide"
	"github.com/c360studio/semteams/internal/agentic"
	agenticloop "github.com/c360studio/semteams/internal/agentic/loop"
	"github.com/c360studio/semteams/internal/agentic/rulefamily"
	agentictools "github.com/c360studio/semteams/internal/agentic/tools"
	"github.com/c360studio/semteams/internal/runtimecatalog"
	"github.com/stretchr/testify/require"
)

// Literal pack policy, independent of the production decoder and cap resolver.
var researchRoleBudgets = map[string]int{
	"researcher-research-plan": 12, "researcher-research-gather": 20,
	"researcher-research-synthesize": 24, "reviewer-research": 8, "coordinator": 8,
	"autoresearch-baseline": 20, "autoresearch-propose": 20, "autoresearch-execute": 20,
	"autoresearch-synthesize": 30, "reviewer-autoresearch": 8,
}

func TestResearchSpawnLoopBudgets(t *testing.T) {
	registry := payloadregistry.New()
	require.NoError(t, runtimecatalog.RegisterPayloads(registry))
	decoder := message.NewDecoder(registry)
	for _, pack := range []string{"research", "autoresearch"} {
		paths, err := filepath.Glob(filepath.Join("../../configs/rules", pack, "*.json"))
		require.NoError(t, err)
		require.NotEmpty(t, paths)
		spawns := 0
		for _, path := range paths {
			definition := decodeRuleFile(t, path)
			for phase, actions := range map[string][]rule.Action{"on_enter": definition.OnEnter, "on_exit": definition.OnExit, "actions": definition.Actions} {
				for i, action := range actions {
					if action.Type != rulefamily.ActionTypePublishAgent {
						continue
					}
					spawns++
					fields := publishAgentBody(t, action)
					t.Run(fmt.Sprintf("%s/%s/%s/%d", pack, filepath.Base(path), phase, i), func(t *testing.T) {
						budget, known := researchRoleBudgets[fields.Role]
						require.True(t, known, "new role needs a reviewed iteration budget")
						require.Equal(t, strconv.Itoa(budget), fields.LoopMaxIterations, "every live spawn must declare its role budget")
						// Execute the unchanged decoded action, but on a non-loop fixture entity.
						// This deliberately excludes condition evaluation, run mint/inheritance,
						// tool resolution and transport. Fanout substitution is real handler code.
						publisher := &ruleFamilyPublisher{}
						entityID := "c360.budget-test.rule.fixture.entity.input"
						entity := &graph.EntityState{ID: entityID, Triples: []message.Triple{{
							Subject: entityID, Predicate: "coordinator.decision.subtopics", Object: `["primary evidence","conflicting evidence","remaining gaps"]`,
						}}}
						require.NoError(t, runPublishAgent(t, types.PlatformMeta{Org: "c360", Platform: "budget-test"}, action,
							&rule.ExecutionContext{EntityID: entityID, Entity: entity}, publisher))
						count := 1
						if fields.ForEach != "" {
							count = 3
						}
						require.Len(t, publisher.messages, count)
						for child, wire := range publisher.messages {
							envelope, err := decoder.Decode(wire)
							require.NoError(t, err)
							task, ok := envelope.Payload().(*agentic.TaskMessage)
							require.True(t, ok)
							require.NoError(t, task.Validate())
							require.NotNil(t, task.MaxIterations)
							require.Equal(t, budget, *task.MaxIterations, "fanout child %d lost budget", child)
							require.Equal(t, fields.Subject, publisher.subjects[child])
							for _, ceiling := range []int{50, 5} {
								cfg := agenticloop.DefaultConfig()
								cfg.MaxIterations = ceiling
								handler := agenticloop.NewMessageHandler(cfg)
								handler.SetLogger(discardLogger())
								result, err := handler.HandleTask(t.Context(), *task)
								require.NoError(t, err)
								entity, err := handler.GetLoop(result.LoopID)
								require.NoError(t, err)
								require.Equal(t, min(budget, ceiling), entity.MaxIterations, "public intake must narrow to the component ceiling")
							}
						}
					})
				}
			}
		}
		require.Positive(t, spawns, "pack must exercise actual spawns")
	}
}

type contractTripleRecorder struct {
	mu      sync.Mutex
	triples []message.Triple
}

func (r *contractTripleRecorder) Create(_ context.Context, _ string, _ message.Type, triples []message.Triple) error {
	return r.Append(context.Background(), triples)
}

func (r *contractTripleRecorder) Append(_ context.Context, triples []message.Triple) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.triples = append(r.triples, triples...)
	return nil
}

func (r *contractTripleRecorder) snapshot() []message.Triple {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]message.Triple, len(r.triples))
	copy(out, r.triples)
	return out
}

func makeSubtopicSlice(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = fmt.Sprintf("subtopic-%d: verify boundary %d", i+1, i+1)
	}
	return out
}

// TestResearchPlannerFanOutSchemasAndEnforcement verifies the #272 planner
// fan-out containment budget (1..4 subtopics):
//  1. Both emit_plan.epics and decide.subtopics schemas declare minItems=1, maxItems=4.
//  2. Valid N=1 and N=4 planner decide(action="gather") calls stamp subtopics,
//     rule 02-plan-to-gather dispatches N gatherers, and rule 03b joins when all N complete.
//  3. Invalid missing, N=0, N=5, and N=15 planner decide calls (even when emit_plan
//     was skipped) fail pre-mutation with ToolErrorInvalidArgs and StopLoop=false,
//     write zero triples, and dispatch zero gatherers.
//  4. Rule 02-plan-to-gather's 1..4 element JSON string-array regex condition rejects
//     out-of-bounds subtopics in graph state as defense-in-depth.
//  5. Same-loop correction: N=5 rejected pre-mutation followed by N=4 accepted.
func TestResearchPlannerFanOutSchemasAndEnforcement(t *testing.T) {
	platform := types.PlatformMeta{Org: "c360", Platform: "budget-test"}
	registry := payloadregistry.New()
	require.NoError(t, runtimecatalog.RegisterPayloads(registry))
	decoder := message.NewDecoder(registry)

	t.Run("schemas_declare_min1_max4", func(t *testing.T) {
		planExec := emitplan.NewExecutor(&contractTripleRecorder{}, &ruleFamilyPublisher{}, platform, discardLogger(), t.TempDir())
		planDefs := planExec.ListTools()
		require.Len(t, planDefs, 1)
		planProps := planDefs[0].Parameters["properties"].(map[string]any)
		epicsSchema := planProps["epics"].(map[string]any)
		require.Equal(t, research.MinSubtopics, epicsSchema["minItems"])
		require.Equal(t, research.MaxSubtopics, epicsSchema["maxItems"])

		decideInner := agentictools.NewDecideExecutor(&contractTripleRecorder{}, platform, nil)
		decideExec := researchdecide.NewExecutor(decideInner, nil, discardLogger())
		decideDefs := decideExec.ListTools()
		require.Len(t, decideDefs, 1)
		decideProps := decideDefs[0].Parameters["properties"].(map[string]any)
		subtopicsSchema := decideProps["subtopics"].(map[string]any)
		require.Equal(t, research.MinSubtopics, subtopicsSchema["minItems"])
		require.Equal(t, research.MaxSubtopics, subtopicsSchema["maxItems"])
		required := decideDefs[0].Parameters["required"].([]string)
		require.NotContains(t, required, "subtopics", "subtopics must stay optional for non-fan-out roles")
	})

	rule02Def := decodeRuleFile(t, "../../configs/rules/research/02-plan-to-gather.json")
	rule02 := loadContractRule(t, platform, rule02Def, "02-plan-to-gather.json")

	rule03bDef := decodeRuleFile(t, "../../configs/rules/research/03b-synthesize-when-all-gathers-complete.json")
	rule03b := loadContractRule(t, platform, rule03bDef, "03b-synthesize-when-all-gathers-complete.json")

	for _, count := range []int{1, 4} {
		t.Run(fmt.Sprintf("valid_fanout_N=%d_dispatches_and_joins", count), func(t *testing.T) {
			recorder := &contractTripleRecorder{}
			decideExec := researchdecide.NewExecutor(
				agentictools.NewDecideExecutor(recorder, platform, nil),
				nil,
				discardLogger(),
			)
			loopID := fmt.Sprintf("11111111-1111-1111-1111-00000000000%d", count)
			res, err := decideExec.Execute(t.Context(), agentic.ToolCall{
				ID:     "call-plan",
				Name:   agentic.DecideToolName,
				LoopID: loopID,
				Arguments: map[string]any{
					"action":    "gather",
					"reason":    "decomposed research plan",
					"subtopics": makeSubtopicSlice(count),
				},
				Metadata: map[string]any{
					agentic.MetadataKeyAgentRole:             research.PlannerRole,
					agentic.MetadataKeyDecideActionAllowlist: []string{"gather", "emit", "needs_clarification"},
				},
			})
			require.NoError(t, err)
			require.Empty(t, res.Error)
			require.True(t, res.StopLoop)

			loopEntityID := agentic.LoopExecutionEntityID(platform.Org, platform.Platform, loopID)
			triples := append([]message.Triple{{
				Subject:   loopEntityID,
				Predicate: "agent.loop.role",
				Object:    research.PlannerRole,
			}}, recorder.snapshot()...)
			planEntity := &graph.EntityState{ID: loopEntityID, Triples: triples}

			require.True(t, ruleMatches(t, rule02, planEntity), "rule 02 must match valid N=%d planner decision", count)

			pub02 := &ruleFamilyPublisher{}
			require.NoError(t, runPublishAgent(t, platform, rule02Def.OnEnter[0], &rule.ExecutionContext{
				EntityID: loopEntityID,
				Entity:   planEntity,
			}, pub02))
			require.Len(t, pub02.messages, count, "rule 02 must dispatch %d gatherers", count)
			for i, wire := range pub02.messages {
				env, err := decoder.Decode(wire)
				require.NoError(t, err)
				task, ok := env.Payload().(*agentic.TaskMessage)
				require.True(t, ok)
				require.Equal(t, "researcher-research-gather", task.Role)
				require.NotNil(t, task.MaxIterations)
				require.Equal(t, 20, *task.MaxIterations, "gatherer %d must carry loop_max_iterations=20", i)
			}

			// Verify rule 03b join: does not fire before all N gatherers stamp completion; fires when Nth stamps.
			for g := 1; g <= count; g++ {
				if g < count {
					require.False(t, ruleMatches(t, rule03b, planEntity), "rule 03b must not join before %d/%d gatherers complete", g-1, count)
				}
				planEntity.Triples = append(planEntity.Triples, message.Triple{
					Subject:   loopEntityID,
					Predicate: "research.gather.completed-subtopic",
					Object:    fmt.Sprintf("gather-loop-%d", g),
				})
			}
			require.True(t, ruleMatches(t, rule03b, planEntity), "rule 03b must join once all %d gatherers complete", count)
		})
	}

	for _, tc := range []struct {
		name      string
		subtopics any
		hasField  bool
	}{
		{name: "missing_subtopics", hasField: false},
		{name: "empty_N=0", subtopics: []any{}, hasField: true},
		{name: "over_limit_N=5", subtopics: makeSubtopicSlice(5), hasField: true},
		{name: "over_limit_N=15", subtopics: makeSubtopicSlice(15), hasField: true},
	} {
		t.Run("rejected_"+tc.name, func(t *testing.T) {
			recorder := &contractTripleRecorder{}
			decideExec := researchdecide.NewExecutor(
				agentictools.NewDecideExecutor(recorder, platform, nil),
				nil,
				discardLogger(),
			)
			loopID := "22222222-2222-2222-2222-222222222222"
			args := map[string]any{
				"action": "gather",
				"reason": "attempting invalid subtopic fan-out without calling emit_plan",
			}
			if tc.hasField {
				args["subtopics"] = tc.subtopics
			}
			res, err := decideExec.Execute(t.Context(), agentic.ToolCall{
				ID:        "call-bad",
				Name:      agentic.DecideToolName,
				LoopID:    loopID,
				Arguments: args,
				Metadata: map[string]any{
					agentic.MetadataKeyAgentRole:             research.PlannerRole,
					agentic.MetadataKeyDecideActionAllowlist: []string{"gather", "emit", "needs_clarification"},
				},
			})
			require.NoError(t, err)
			require.Equal(t, agentic.ToolErrorInvalidArgs, res.ErrorKind)
			require.False(t, res.StopLoop, "planner loop must stay alive to self-correct")
			require.Empty(t, recorder.snapshot(), "zero triples may be written on rejected subtopics")

			loopEntityID := agentic.LoopExecutionEntityID(platform.Org, platform.Platform, loopID)
			planEntity := &graph.EntityState{
				ID: loopEntityID,
				Triples: []message.Triple{{
					Subject:   loopEntityID,
					Predicate: "agent.loop.role",
					Object:    research.PlannerRole,
				}},
			}
			require.False(t, ruleMatches(t, rule02, planEntity), "rule 02 must not match when decide rejected pre-mutation")
		})
	}

	t.Run("rule02_defense_in_depth_rejects_unbounded_triples", func(t *testing.T) {
		for _, count := range []int{0, 5, 15} {
			raw, err := json.Marshal(makeSubtopicSlice(count))
			require.NoError(t, err)
			entityID := "c360.budget-test.agentic-loop.agent.execution.33333333-3333-3333-3333-333333333333"
			entity := &graph.EntityState{
				ID: entityID,
				Triples: []message.Triple{
					{Subject: entityID, Predicate: "agent.loop.role", Object: research.PlannerRole},
					{Subject: entityID, Predicate: "coordinator.decision.next-action", Object: "gather"},
					{Subject: entityID, Predicate: "coordinator.decision.subtopics", Object: string(raw)},
				},
			}
			require.False(t, ruleMatches(t, rule02, entity), "rule 02 must reject synthetic subtopics count=%d via regex condition", count)
		}
	})

	t.Run("same_loop_correction_N5_rejected_then_N4_dispatched", func(t *testing.T) {
		recorder := &contractTripleRecorder{}
		decideExec := researchdecide.NewExecutor(
			agentictools.NewDecideExecutor(recorder, platform, nil),
			nil,
			discardLogger(),
		)
		loopID := "44444444-4444-4444-4444-444444444444"

		res1, err := decideExec.Execute(t.Context(), agentic.ToolCall{
			ID:     "call-1",
			Name:   agentic.DecideToolName,
			LoopID: loopID,
			Arguments: map[string]any{
				"action":    "gather",
				"reason":    "5 subtopics too wide",
				"subtopics": makeSubtopicSlice(5),
			},
		})
		require.NoError(t, err)
		require.Equal(t, agentic.ToolErrorInvalidArgs, res1.ErrorKind)
		require.False(t, res1.StopLoop)
		require.Empty(t, recorder.snapshot())

		res2, err := decideExec.Execute(t.Context(), agentic.ToolCall{
			ID:     "call-2",
			Name:   agentic.DecideToolName,
			LoopID: loopID,
			Arguments: map[string]any{
				"action":    "gather",
				"reason":    "consolidated to 4 subtopics",
				"subtopics": makeSubtopicSlice(4),
			},
		})
		require.NoError(t, err)
		require.Empty(t, res2.Error)
		require.True(t, res2.StopLoop)
		require.Len(t, recorder.snapshot(), 3)

		loopEntityID := agentic.LoopExecutionEntityID(platform.Org, platform.Platform, loopID)
		planEntity := &graph.EntityState{
			ID: loopEntityID,
			Triples: append([]message.Triple{{
				Subject:   loopEntityID,
				Predicate: "agent.loop.role",
				Object:    research.PlannerRole,
			}}, recorder.snapshot()...),
		}
		require.True(t, ruleMatches(t, rule02, planEntity))
	})
}

// TestLiveCronRulesHaveCooldownAndLoopBudget enforces that any cron rule in
// configs/rules/**/*.json (plus the canonical scheduled pulse cron shape from
// ADR-060 §7 / #272) declares a positive cooldown duration and a positive
// loop_max_iterations on every publish_agent action.
func TestLiveCronRulesHaveCooldownAndLoopBudget(t *testing.T) {
	paths, err := filepath.Glob("../../configs/rules/*/*.json")
	require.NoError(t, err)
	require.NotEmpty(t, paths)

	platform := types.PlatformMeta{Org: "c360", Platform: "cron-test"}
	validateCronDef := func(t *testing.T, label string, def rule.Definition) {
		t.Helper()
		_, err := rule.Load(def, label, contractRuleHandlers(t, platform))
		require.NoError(t, err, "%s: rule.Load failed", label)
		cooldown, err := time.ParseDuration(def.Cooldown)
		require.NoError(t, err, "%s: cooldown must be a duration", label)
		require.Positive(t, cooldown, "%s: cron rule must configure a positive cooldown to prevent overlapping/restart storms", label)
		for i, action := range def.Actions {
			if action.Type != rulefamily.ActionTypePublishAgent {
				continue
			}
			budget, err := strconv.Atoi(publishAgentBody(t, action).LoopMaxIterations)
			require.NoError(t, err, "%s: action[%d] loop_max_iterations must be an integer", label, i)
			require.Positive(t, budget, "%s: action[%d] loop_max_iterations must be > 0", label, i)
		}
	}

	for _, path := range paths {
		def := decodeRuleFile(t, path)
		if def.Type != "cron" {
			continue
		}
		t.Run(filepath.Base(path), func(t *testing.T) {
			validateCronDef(t, path, def)
		})
	}

	// Pin the ADR-060 §7 / #272 scheduled pulse cron contract shape so the
	// validator is always exercised even while no file-backed cron rule is
	// enabled by default in flow-bootstrap.json.
	t.Run("canonical_scheduled_pulse_cron_shape", func(t *testing.T) {
		def, err := rule.DecodeDefinition([]byte(`{
			"id": "scheduled_program_pulse",
			"type": "cron",
			"name": "Scheduled Program Pulse",
			"enabled": true,
			"schedule": "0 */6 * * *",
			"cooldown": "4h",
			"actions": [{
				"type": "publish_agent",
				"max_iterations": 0,
				"subject": "agent.task.coordinator",
				"role": "coordinator",
				"loop_max_iterations": "8",
				"model": "fast",
				"prompt": "Run scheduled portfolio pulse check."
			}]
		}`), "canonical_scheduled_pulse")
		require.NoError(t, err)
		validateCronDef(t, "canonical_scheduled_pulse", def)
	})
}

// TestReviewerRejectedRetry_PerEntityCounterScope mechanically pins the
// partial-containment boundary of rule 05-reviewer-rejected-retry.json
// (max_iterations: 3):
//   - For a single reviewer loop entity ID, StatefulEvaluator caps OnEnter
//     executions at 3 across re-entries.
//   - Across distinct reviewer loop entity IDs (each review pass in a live
//     research chain runs as a fresh reviewer-research loop entity), the
//     per-entity counter starts at 1 for each new entity. Total-run retry
//     caps across fresh loop identities remain tracked upstream
//     (semstreams#383, semstreams#1005, semengine#24).
func TestReviewerRejectedRetry_PerEntityCounterScope(t *testing.T) {
	t.Skip("phase B: task 2.5 replaces this (#404)")
}

// loadedRuleFile is the raw shape of a wired rule file, decoded without the
// frozen rule package so the firing-cap checks hold for any engine.
type loadedRuleFile struct {
	MaxIterations *int             `json:"max_iterations"`
	OnEnter       []map[string]any `json:"on_enter"`
	OnExit        []map[string]any `json:"on_exit"`
	WhileTrue     []map[string]any `json:"while_true"`
	OnRecovery    []map[string]any `json:"on_recovery"` // frozen and SemEngine
	OnDeadline    []map[string]any `json:"on_deadline"` // SemEngine alpha.16
	Actions       []map[string]any `json:"actions"`
}

func readLoadedRuleFile(t *testing.T, path string) loadedRuleFile {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // test-controlled config path
	require.NoError(t, err)
	var f loadedRuleFile
	require.NoError(t, json.Unmarshal(data, &f), path)
	return f
}

func (f loadedRuleFile) allActions() []map[string]any {
	out := append([]map[string]any{}, f.OnEnter...)
	out = append(out, f.OnExit...)
	out = append(out, f.WhileTrue...)
	out = append(out, f.OnRecovery...)
	out = append(out, f.OnDeadline...)
	return append(out, f.Actions...)
}

// TestLoadedRuleFileEnumeratesEveryActionList is the sensitivity pair for the
// firing-cap checks: an action in any list either engine runs (on_enter,
// on_exit, while_true, on_recovery, on_deadline, cron actions) must reach
// allActions, or an uncapped action there would pass unseen.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Engine-portable loaded rule corpus
func TestLoadedRuleFileEnumeratesEveryActionList(t *testing.T) {
	lists := []string{"on_enter", "on_exit", "while_true", "on_recovery", "on_deadline", "actions"}
	for _, list := range lists {
		var f loadedRuleFile
		raw := fmt.Sprintf(`{%q: [{"type": "add_triple", "predicate": "chain.paused.marker"}]}`, list)
		require.NoError(t, json.Unmarshal([]byte(raw), &f))
		require.Len(t, f.allActions(), 1, "an uncapped action in %s must be enumerated", list)
	}
}

// TestLoadedRuleActionsDeclareFiringCap requires an explicit max_iterations on
// every action of every wired rule (#405, D2). Both engines keep the
// per-action count for the life of a rule and entity (frozen: semstreams
// stateful_evaluator.go:188-207 at 8b99efe9) and default it to 3, so an action
// left on the default stops silently on its fourth firing for one entity, today
// and after the swap. The value and its reason come
// from the cap audit on PR #450; this test only makes leaving it out fail.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Engine-portable loaded rule corpus
func TestLoadedRuleActionsDeclareFiringCap(t *testing.T) {
	paths := bootstrapLoadedRules(t)
	require.NotEmpty(t, paths)
	for _, path := range paths {
		for i, action := range readLoadedRuleFile(t, path).allActions() {
			raw, ok := action["max_iterations"]
			if !ok {
				t.Errorf("%s: action[%d] (%v) has no max_iterations — state the firing cap: 0 when it must "+
					"keep firing, 3 when the default suits, or the rule's own bound", path, i, action["type"])
				continue
			}
			n, isNumber := raw.(float64)
			if !isNumber || n < 0 || n != float64(int(n)) {
				t.Errorf("%s: action[%d] max_iterations %v is not a non-negative integer", path, i, raw)
			}
		}
	}
}

// TestRuleLevelBoundsStatedOnAction pins D3 of #405 after the swap: a
// rule-level max_iterations is only $state.max_iterations at SemEngine
// (processor/rule/definition.go, Definition.MaxIterations), never a cap, so no
// wired rule carries one, and each formerly bounded rule states its bound on
// its one action.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Engine-portable loaded rule corpus
func TestRuleLevelBoundsStatedOnAction(t *testing.T) {
	// Literal policy, independent of the files: rule file → action bound.
	want := map[string]float64{
		"research/05-reviewer-rejected-retry.json":                   3,
		"research/06-needs-clarification-replan.json":                3,
		"autoresearch/09-reviewer-rejected-resynthesize.json":        2,
		"autoresearch/10-needs-clarification-replan.json":            3,
		"autoresearch/10b-descended-needs-clarification-replan.json": 3,
	}
	got := map[string]float64{}
	for _, path := range bootstrapLoadedRules(t) {
		f := readLoadedRuleFile(t, path)
		name := filepath.Base(filepath.Dir(path)) + "/" + filepath.Base(path)
		require.Nil(t, f.MaxIterations, "%s: a rule-level max_iterations is no cap on SemEngine; state it on the action", name)
		if _, bounded := want[name]; !bounded {
			continue
		}
		actions := f.allActions()
		require.Len(t, actions, 1, "%s: a bounded rule has exactly one action to carry its bound", name)
		bound, ok := actions[0]["max_iterations"].(float64)
		require.True(t, ok, "%s: action max_iterations missing", name)
		got[name] = bound
	}
	require.Equal(t, want, got, "bounded wired rules and their action caps")
}

// TestFrozenCapRoundsBeyondDefault qualifies the behaviour #405 changes on the
// frozen pin. The frozen StatefulEvaluator carries ActionIterations across
// match exits (semstreams processor/rule/stateful_evaluator.go:188-207 at
// 8b99efe9), so an action left on the default stops after its third entry for
// one rule and entity. The explicit 0 on the pause/resume and clarification
// forwarding actions lifts that: a fourth and fifth round on one run proceeds.
// The control rule keeps an explicit 3 and still stops at 3.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Engine-portable loaded rule corpus
func TestFrozenCapRoundsBeyondDefault(t *testing.T) {
	t.Skip("phase B: task 2.5 replaces this (#404)")
}

// ruleMatches answers whether r's conditions hold for entity (SemEngine
// rule.Rule.Matches); an unanswerable match fails the test.
func ruleMatches(t *testing.T, r *rule.Rule, entity *graph.EntityState) bool {
	t.Helper()
	matched, err := r.Matches(t.Context(), entity)
	require.NoError(t, err)
	return matched
}
