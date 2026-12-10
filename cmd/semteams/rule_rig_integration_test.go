//go:build integration

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/c360studio/semengine/config"
	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/message"
	rulepkg "github.com/c360studio/semengine/processor/rule"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/cmd/semteams/vocab"
	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/internal/agentic/graphmutation"
	agvocab "github.com/c360studio/semteams/internal/agentic/vocab"
	"github.com/c360studio/semteams/internal/natstest"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
)

// rigSource is the provenance of every fact the rig writes. graph-ingest
// refuses a statement without a source, and a reconcile replaces only its own
// source's statements, so one source keeps every rig write replaceable.
const rigSource = "rule-rig"

// ruleRig runs the production composition (composeRuntime, then StartAll)
// with graph-ingest and the rule processor only, over a test broker, and a
// chosen subset of the shipped rule files. Facts are written through
// graph-ingest, so rules evaluate exactly as they do in production: the rule
// processor watches ENTITY_STATES and runs SemEngine's own evaluation, firing
// caps, cooldown and lifecycle handlers. SemEngine exports no evaluator outside
// a running processor (processor/rule/doc.go, "Firing and state").
type ruleRig struct {
	t        *testing.T
	ctx      context.Context
	broker   *natstest.Broker
	rt       *composedRuntime
	mutation *graphmutation.Client
	reader   *graph.ExactEntityReader
	state    jetstream.KeyValue
	tasks    jetstream.Consumer
	payloads *message.Decoder
	org      string
	platform string
}

// startRuleRig boots the rig with rules, paths relative to configs/rules.
// edit, when set, changes the rule processor's configuration before boot.
func startRuleRig(t *testing.T, rules []string, edit func(map[string]any)) *ruleRig {
	t.Helper()
	agvocab.Register()
	vocab.Register()
	broker := natstest.New(t)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 2*time.Minute)
	t.Cleanup(cancel)

	cfg := ruleRigConfig(t, broker.URL, rules, edit)
	rt, err := composeRuntime(ctx, cfg, broker.Client, quietLogger(), "", "")
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, shutdown(rt.manager, rt.rules, 10*time.Second))
		require.NoError(t, configStop(rt.configManager))
	})

	js, err := broker.Client.JetStream()
	require.NoError(t, err)
	agentStream, err := js.Stream(ctx, "AGENT")
	require.NoError(t, err)
	tasks, err := agentStream.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
		Durable: "rule-rig-tasks", FilterSubject: "agent.task.>", AckPolicy: jetstream.AckExplicitPolicy,
	})
	require.NoError(t, err)

	require.NoError(t, rt.manager.StartAll(ctx))
	payloads, err := buildPayloadRegistry()
	require.NoError(t, err)
	mutation, err := graphmutation.NewClient(broker.Client, 5*time.Second)
	require.NoError(t, err)
	reader, err := graph.NewExactEntityReader(broker.Client, 5*time.Second)
	require.NoError(t, err)
	state, err := js.KeyValue(ctx, "RULE_STATE")
	require.NoError(t, err)
	return &ruleRig{
		t: t, ctx: ctx, broker: broker, rt: rt, mutation: mutation, reader: reader, state: state, tasks: tasks,
		payloads: message.NewDecoder(payloads), org: rt.platform.Org, platform: rt.platform.Platform,
	}
}

// ruleRigConfig is the shipped e2e bootstrap reduced to graph-ingest and the
// rule processor, with the processor reading host paths of the chosen rules.
func ruleRigConfig(t *testing.T, natsURL string, rules []string, edit func(map[string]any)) *config.Config {
	t.Helper()
	data, err := os.ReadFile("../../configs/e2e-flow-bootstrap.json")
	require.NoError(t, err)
	cfg, err := config.NewLoader().LoadFromBytes(data)
	require.NoError(t, err)
	root, err := filepath.Abs("../../configs/rules")
	require.NoError(t, err)
	files := make([]any, 0, len(rules))
	for _, r := range rules {
		files = append(files, filepath.Join(root, r))
	}
	ruleComponent := editComponentConfig(t, cfg.Components["rule"], func(c map[string]any) {
		c["rules_files"] = files
		if edit != nil {
			edit(c)
		}
	})
	cfg.Components = config.ComponentConfigs{"graph-ingest": cfg.Components["graph-ingest"], "rule": ruleComponent}
	cfg.Services = types.ServiceConfigs{"component-manager": {Enabled: true, Config: json.RawMessage(`{}`)}}
	cfg.NATS.URLs = []string{natsURL}
	return cfg
}

// loopID and runID are canonical entity IDs on the rig's effective platform.
func (r *ruleRig) loopID(token string) string {
	return agentic.LoopExecutionEntityID(r.org, r.platform, token)
}

func (r *ruleRig) runID(token string) string {
	return fmt.Sprintf("%s.%s.chain.agent.execution.%s", r.org, r.platform, token)
}

func (r *ruleRig) triple(id, predicate string, object any) message.Triple {
	return message.Triple{Subject: id, Predicate: predicate, Object: object, Source: rigSource, Timestamp: time.Now().UTC()}
}

// seed creates id with facts and returns the revision graph-ingest committed.
func (r *ruleRig) seed(id string, facts map[string]any) uint64 {
	r.t.Helper()
	triples := make([]message.Triple, 0, len(facts))
	for p, v := range facts {
		triples = append(triples, r.triple(id, p, v))
	}
	resp, err := r.mutation.Create(r.ctx, graph.CreateEntityRequest{
		Entity:  &graph.EntityState{ID: id, MessageType: agentic.LoopExecutionMessageType()},
		Triples: triples,
	})
	require.NoError(r.t, err)
	return resp.KVRevision
}

// set makes the rig's statements of predicate on id equal values (none clears
// them) and returns the committed revision.
func (r *ruleRig) set(id, predicate string, values ...any) uint64 {
	r.t.Helper()
	current := r.read(id)
	desired := make([]message.Triple, 0, len(values))
	for _, v := range values {
		desired = append(desired, r.triple(id, predicate, v))
	}
	resp, err := r.mutation.Reconcile(r.ctx, graph.ReconcilePredicatesRequest{
		EntityID: id, ExpectedRevision: current.KVRevision, Source: rigSource,
		Predicates: []string{predicate}, Desired: desired,
	})
	require.NoError(r.t, err)
	return resp.KVRevision
}

func (r *ruleRig) read(id string) *graph.ExactEntity {
	r.t.Helper()
	exact, err := r.reader.ReadExactEntity(r.ctx, id)
	require.NoError(r.t, err)
	return exact
}

// ruleRecord is the subset of a RULE_STATE record (processor/rule
// docs/state-tracking.md, "The record") the rig reads.
type ruleRecord struct {
	IsMatching       bool           `json:"is_matching"`
	SourceRevision   uint64         `json:"source_revision"`
	Iteration        int            `json:"iteration"`
	ActionIterations map[string]int `json:"action_iterations"`
	FiredAt          *time.Time     `json:"fired_at"`
}

// settled waits until ruleID has evaluated id at revision or later, which is
// when that evaluation's actions have run: the processor saves the record once,
// after the actions. It is the rig's synchronization point: no sleeps.
func (r *ruleRig) settled(ruleID, id string, revision uint64) ruleRecord {
	r.t.Helper()
	key := "semteams." + ruleID + "." + id
	var rec ruleRecord
	require.Eventually(r.t, func() bool {
		entry, err := r.state.Get(r.ctx, key)
		if errors.Is(err, jetstream.ErrKeyNotFound) {
			return false
		}
		require.NoError(r.t, err)
		rec = ruleRecord{}
		require.NoError(r.t, json.Unmarshal(entry.Value(), &rec))
		return rec.SourceRevision >= revision
	}, 20*time.Second, 20*time.Millisecond, "rule %s never evaluated %s at revision %d", ruleID, id, revision)
	return rec
}

// drainTasks returns every task published so far. Call it after settled, so
// the evaluations it should see have saved their records.
func (r *ruleRig) drainTasks() []*agentic.TaskMessage {
	r.t.Helper()
	var out []*agentic.TaskMessage
	for {
		batch, err := r.tasks.FetchNoWait(64)
		require.NoError(r.t, err)
		n := 0
		for msg := range batch.Messages() {
			n++
			env, err := r.payloads.Decode(msg.Data())
			require.NoError(r.t, err)
			task, ok := env.Payload().(*agentic.TaskMessage)
			require.True(r.t, ok, "agent.task payload %T", env.Payload())
			out = append(out, task)
			require.NoError(r.t, msg.Ack())
		}
		require.NoError(r.t, batch.Error())
		if n == 0 {
			return out
		}
	}
}

// decodeRigRule decodes a shipped rule file as the rule processor does.
func decodeRigRule(t *testing.T, file string) rulepkg.Definition {
	t.Helper()
	path := filepath.Join("../../configs/rules", file)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	def, err := rulepkg.DecodeDefinition(data, path)
	require.NoError(t, err)
	return def
}
