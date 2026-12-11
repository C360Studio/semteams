package contract

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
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

// The fidelity fixture is the frozen SemStreams executor's recorded output
// for every live expression-rule publish_agent action: cases.json is the
// input (rule, action, firing entity), expected.json is what frozen
// rule.ActionExecutor.Execute (processor/rule/actions.go:1683 at 8b99efe9)
// published, wrote through its TripleMutator, and minted, with only the
// time-derived task_id removed. The recorder program is in
// openspec/changes/archive/2026-12-11-semengine-swap/notes/3.2.md; it imports the frozen module
// and so lives outside this repository.
const publishAgentFidelityDir = "../fixtures/publish-agent-fidelity"

type fidelityCases struct {
	Org      string `json:"org"`
	Platform string `json:"platform"`
	Cases    []struct {
		Name     string `json:"name"`
		RuleFile string `json:"rule_file"`
		List     string `json:"list"`
		Index    int    `json:"index"`
		EntityID string `json:"entity_id"`
		Triples  []struct {
			Predicate string `json:"predicate"`
			Object    any    `json:"object"`
		} `json:"triples"`
	} `json:"cases"`
}

// fidelityOutput is one action's observable effects, decoded into plain JSON
// values on both sides so no production type shapes the comparison.
type fidelityOutput struct {
	Error     bool             `json:"error"`
	Published []map[string]any `json:"published"`
	Triples   []map[string]any `json:"triples"`
	Mints     []map[string]any `json:"mints"`
}

// fidelityRecorder is the Outputs stand-in and the lifecycle manager: it
// records what the handler publishes, the triples it adds and the runs it
// mints, as the frozen recorder did. Create succeeds, so run_scope=new takes
// the mint-and-stamp path.
type fidelityRecorder struct {
	out fidelityOutput
}

func (r *fidelityRecorder) Publish(_ context.Context, subject string, data []byte) error {
	var env map[string]any
	if err := json.Unmarshal(data, &env); err != nil {
		return err
	}
	payload, _ := env["payload"].(map[string]any)
	delete(payload, "task_id")
	r.out.Published = append(r.out.Published, map[string]any{"subject": subject, "type": env["type"], "payload": payload})
	return nil
}

func (r *fidelityRecorder) AddTriple(_ context.Context, subject, predicate string, object any) error {
	r.out.Triples = append(r.out.Triples, map[string]any{"subject": subject, "predicate": predicate, "object": object})
	return nil
}

func (r *fidelityRecorder) Create(_ context.Context, p lifecycle.Participant) error {
	run, ok := p.(*agentrun.AgentRun)
	if !ok {
		return fmt.Errorf("unexpected participant %T", p)
	}
	r.out.Mints = append(r.out.Mints, map[string]any{"entity_id": run.EntityIDField, "phase": run.PhaseField, "origin": run.OriginEntityID})
	return nil
}

func (r *fidelityRecorder) Get(context.Context, string, string) (lifecycle.Participant, error) {
	return nil, fmt.Errorf("unexpected Get")
}

// spawnedTaskID is the time-derived task ID both executors build
// (rule-<entity>-<unix nanos>) and stamp as rule.task.spawned.
var spawnedTaskID = regexp.MustCompile(`^rule-(.+)-[0-9]+$`)

// normalizeFidelity round-trips out through JSON so both sides compare as the
// same plain values, and replaces the nanosecond part of each
// rule.task.spawned object, after checking its shape, with a fixed marker.
func normalizeFidelity(t *testing.T, out fidelityOutput) any {
	t.Helper()
	for _, tr := range out.Triples {
		if tr["predicate"] != "rule.task.spawned" {
			continue
		}
		object, _ := tr["object"].(string)
		m := spawnedTaskID.FindStringSubmatch(object)
		require.NotNil(t, m, "rule.task.spawned object %q is not rule-<entity>-<nanos>", object)
		require.Equal(t, tr["subject"], m[1], "the spawned task ID names the firing entity")
		tr["object"] = "rule-" + m[1] + "-<nanos>"
	}
	data, err := json.Marshal(out)
	require.NoError(t, err)
	var plain any
	require.NoError(t, json.Unmarshal(data, &plain))
	return plain
}

// runFidelityCase runs one case through SemTeams's publish_agent handler.
func runFidelityCase(t *testing.T, in fidelityCases, index int, handler *rulefamily.PublishAgentHandler, rec *fidelityRecorder) fidelityOutput {
	t.Helper()
	c := in.Cases[index]
	def := decodeRuleFile(t, filepath.Join("../../configs/rules", c.RuleFile))
	lists := map[string][]rule.Action{"on_enter": def.OnEnter, "on_exit": def.OnExit, "while_true": def.WhileTrue}
	action := lists[c.List][c.Index]
	entity := &graph.EntityState{ID: c.EntityID}
	for _, tr := range c.Triples {
		entity.Triples = append(entity.Triples, message.Triple{Subject: c.EntityID, Predicate: tr.Predicate, Object: tr.Object})
	}
	var err error
	if err = handler.Check(action); err == nil {
		err = handler.Run(t.Context(), action, &rule.ExecutionContext{EntityID: c.EntityID, Entity: entity}, rec)
	}
	out := rec.out
	out.Error = err != nil
	sort.SliceStable(out.Triples, func(i, j int) bool { return fmt.Sprint(out.Triples[i]) < fmt.Sprint(out.Triples[j]) })
	for _, field := range []*[]map[string]any{&out.Published, &out.Triples, &out.Mints} {
		if *field == nil {
			*field = []map[string]any{}
		}
	}
	return out
}

// engineSubstitutionChanges are the declared places where the recorded
// frozen output differs because template substitution, which the engine owns
// (rule.ExecutionContext.SubstituteVariables), changed meaning, not the
// handler. Frozen `.length` read only the predicate's first statement and,
// finding a scalar, wrote an error sentinel; SemEngine counts every value of
// the predicate (processor/rule/docs/syntax.md:176). The fixture holds two
// autoresearch.experiment.completed statements, one per completed
// iteration as rule 04a writes them, so the frozen prompt carried the
// sentinel where SemEngine's carries 2. Each entry must still occur in the
// recorded output, so a re-recorded fixture cannot leave a stale exception.
var engineSubstitutionChanges = map[string]struct{ frozen, engine string }{
	"autoresearch/05-iteration-dispatch.json#on_enter[1]": {"[ERROR_LENGTH_NOT_LIST:autoresearch.experiment.completed]", "2"},
	"autoresearch/05-iteration-dispatch.json#on_enter[2]": {"[ERROR_LENGTH_NOT_LIST:autoresearch.experiment.completed]", "2"},
}

func applyEngineSubstitutionChange(t *testing.T, name string, want fidelityOutput) fidelityOutput {
	t.Helper()
	change, ok := engineSubstitutionChanges[name]
	if !ok {
		return want
	}
	require.Len(t, want.Published, 1, "%s: the declared change is for one published task", name)
	payload := want.Published[0]["payload"].(map[string]any)
	prompt, _ := payload["prompt"].(string)
	require.Contains(t, prompt, change.frozen, "%s: declared frozen text is no longer in the recording", name)
	payload["prompt"] = strings.ReplaceAll(prompt, change.frozen, change.engine)
	return want
}

// TestPublishAgentHandlerMatchesFrozenExecutor runs every live expression-rule
// publish_agent action through SemTeams's handler and compares what it
// publishes, the triples it stamps through Outputs.AddTriple and the runs it
// mints with the frozen executor's recorded output for the same action and
// firing entity (design D3 risk: handler fidelity is tested against recorded
// outputs, not assumptions).
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Engine-portable loaded rule corpus
func TestPublishAgentHandlerMatchesFrozenExecutor(t *testing.T) {
	var in fidelityCases
	ruleFamilyReadJSON(t, filepath.Join(publishAgentFidelityDir, "cases.json"), &in)
	var expected map[string]fidelityOutput
	ruleFamilyReadJSON(t, filepath.Join(publishAgentFidelityDir, "expected.json"), &expected)
	require.Len(t, in.Cases, 18, "every live expression-rule publish_agent action")
	require.Len(t, expected, len(in.Cases))
	contractRuleHandlers(t, types.PlatformMeta{Org: in.Org, Platform: in.Platform}) // registers the vocabularies

	for i, c := range in.Cases {
		t.Run(c.Name, func(t *testing.T) {
			rec := &fidelityRecorder{}
			handler := rulefamily.NewPublishAgentHandler(rulefamily.Config{
				Platform: types.PlatformMeta{Org: in.Org, Platform: in.Platform}, Lifecycle: rec, Logger: discardLogger(),
			})
			got := runFidelityCase(t, in, i, handler, rec)
			want, ok := expected[c.Name]
			require.True(t, ok, "no recorded frozen output for %s", c.Name)
			want = applyEngineSubstitutionChange(t, c.Name, want)
			require.Equal(t, normalizeFidelity(t, want), normalizeFidelity(t, got))
		})
	}
}

// TestPublishAgentFidelityFixtureCoversLiveActions keeps cases.json honest: it
// names exactly the live expression-rule publish_agent actions of the shipped
// bootstrap, so a new or removed action cannot pass unrecorded.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Engine-portable loaded rule corpus
func TestPublishAgentFidelityFixtureCoversLiveActions(t *testing.T) {
	var in fidelityCases
	ruleFamilyReadJSON(t, filepath.Join(publishAgentFidelityDir, "cases.json"), &in)
	got := map[string]bool{}
	for _, c := range in.Cases {
		got[c.Name] = true
	}
	want := map[string]bool{}
	for _, path := range bootstrapLoadedRules(t) {
		def := decodeRuleFile(t, path)
		if def.Type != "expression" {
			continue // cron fires carry $schedule tokens and no firing entity; out of this fixture
		}
		rel := filepath.Base(filepath.Dir(path)) + "/" + filepath.Base(path)
		for list, actions := range map[string][]rule.Action{"on_enter": def.OnEnter, "on_exit": def.OnExit, "while_true": def.WhileTrue} {
			for i, a := range actions {
				if a.Type == rulefamily.ActionTypePublishAgent {
					want[fmt.Sprintf("%s#%s[%d]", rel, list, i)] = true
				}
			}
		}
	}
	require.True(t, reflect.DeepEqual(want, got), "fixture cases %v, live actions %v", got, want)
	_, err := os.Stat(filepath.Join(publishAgentFidelityDir, "expected.json"))
	require.NoError(t, err)
}
