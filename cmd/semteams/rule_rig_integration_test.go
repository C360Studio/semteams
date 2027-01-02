//go:build integration

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/config"
	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/pkg/lifecycle"
	rulepkg "github.com/c360studio/semengine/processor/rule"
	"github.com/c360studio/semengine/service"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/cmd/semteams/vocab"
	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/internal/agentic/agentrun"
	agenticdispatch "github.com/c360studio/semteams/internal/agentic/dispatch"
	"github.com/c360studio/semteams/internal/agentic/graphmutation"
	agvocab "github.com/c360studio/semteams/internal/agentic/vocab"
	"github.com/c360studio/semteams/internal/natstest"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/assert"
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
	t         *testing.T
	ctx       context.Context
	broker    *natstest.Broker
	rt        *composedRuntime
	mutation  *graphmutation.Client
	reader    *graph.ExactEntityReader
	state     jetstream.KeyValue
	tasks     jetstream.Consumer
	payloads  *message.Decoder
	lifecycle *lifecycle.Manager
	rules     []string
	edit      func(map[string]any)
	modelURL  string
	status    jetstream.KeyValue
	ports     func(*testing.T) (int, int) // freePorts, unless a test forces a taken port
	cancel    context.CancelFunc          // ends the current boot's context
	signal    context.CancelFunc          // sends the current boot its stop signal
	compose   func(*composedRuntime)      // changes the composition before StartAll, when set
	services  types.ServiceConfigs        // more services for the next boot, when set
	done      chan error
	org       string
	platform  string
}

// startRuleRig boots the rig with rules, paths relative to configs/rules.
// edit, when set, changes the rule processor's configuration before boot.
func startRuleRig(t *testing.T, rules []string, edit func(map[string]any)) *ruleRig {
	t.Helper()
	return startRig(t, rules, edit, "")
}

// startComposedRig boots the rig with the composed E2E components
// (composedRigComponents) beside graph-ingest and the rule processor, the
// model endpoints pointing at modelURL in place of the mock-llm service.
func startComposedRig(t *testing.T, rules []string, modelURL string) *ruleRig {
	t.Helper()
	return startRig(t, rules, nil, modelURL)
}

func startRig(t *testing.T, rules []string, edit func(map[string]any), modelURL string) *ruleRig {
	t.Helper()
	agvocab.Register()
	vocab.Register()
	broker := natstest.New(t)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 2*time.Minute)
	t.Cleanup(cancel)
	r := &ruleRig{t: t, ctx: ctx, broker: broker, rules: rules, edit: edit, modelURL: modelURL, ports: freePorts}
	r.boot()
	t.Cleanup(func() {
		if r.rt != nil {
			r.stop()
		}
		agenticdispatch.ClearGlobalCommands()
	})

	js, err := broker.Client.JetStream()
	require.NoError(t, err)
	agentStream, err := js.Stream(ctx, "AGENT")
	require.NoError(t, err)
	r.tasks, err = agentStream.CreateOrUpdateConsumer(ctx, jetstream.ConsumerConfig{
		Durable: "rule-rig-tasks", FilterSubject: "agent.task.>", AckPolicy: jetstream.AckExplicitPolicy,
	})
	require.NoError(t, err)
	payloads, err := buildPayloadRegistry()
	require.NoError(t, err)
	r.payloads = message.NewDecoder(payloads)
	r.mutation, err = graphmutation.NewClient(broker.Client, 5*time.Second)
	require.NoError(t, err)
	r.reader, err = graph.NewExactEntityReader(broker.Client, 5*time.Second)
	require.NoError(t, err)
	r.state, err = js.KeyValue(ctx, "RULE_STATE")
	require.NoError(t, err)
	r.lifecycle = lifecycle.NewManager(broker.Client, quietLogger())
	require.NoError(t, agentrun.Register(r.lifecycle))
	return r
}

// boot composes the runtime on the rig's broker and runs it through
// runUntilShutdown, the function run() hands it to, so StartAll and the
// shutdown order are production's. It returns once the rule processor has
// started and, for a pack with an entity input, has dealt with every stored
// entity: its GRAPH_STATUS envelope (rule.<pack_id>) reports
// bootstrap_complete at a revision no earlier process wrote
// (processor/rule docs/entity-watching.md, "Readiness"; the flag resets on
// restart, graph/index_status.go). Streams, KV buckets and the configuration
// bucket persist across boots, as across a process restart.
func (r *ruleRig) boot() {
	r.t.Helper()
	require.NoError(r.t, r.tryBoot())
}

// maxBootAttempts bounds tryBoot's retries after a lost port.
const maxBootAttempts = 3

// tryBoot is boot that returns the boot's error instead of failing. Another
// process can take a port between freePorts closing its probe and the runtime
// binding it (#463), so a boot that lost a port is tried again on fresh ones.
// StartAll binds both ports before it starts any service
// (semengine@v0.1.0-alpha.16 service/service_manager.go:359-364), so such a
// boot started no component. Every other error is returned at once.
func (r *ruleRig) tryBoot() error {
	r.t.Helper()
	for attempt := 1; ; attempt++ {
		err := r.bootOnce()
		if attempt == maxBootAttempts || !lostPort(err) {
			return err
		}
		r.t.Logf("boot attempt %d of %d lost a port, trying fresh ones: %v", attempt, maxBootAttempts, err)
	}
}

// lostPort reports whether err is only a listen on a taken port. An error
// joined with another at any depth is not: StartAll joins a failed rollback and
// runUntilShutdown a failed shutdown, and such a boot may still hold something.
func lostPort(err error) bool {
	for err != nil {
		if joined, ok := err.(interface{ Unwrap() []error }); ok {
			if len(joined.Unwrap()) != 1 {
				return false
			}
			err = joined.Unwrap()[0]
			continue
		}
		if op, ok := err.(*net.OpError); ok {
			return op.Op == "listen" && errors.Is(op.Err, syscall.EADDRINUSE)
		}
		err = errors.Unwrap(err)
	}
	return false
}

// bootOnce is one boot on fresh ports. When it returns an error, r.rt is nil,
// every service is stopped and the boot's context has ended, on which its pause
// subscribers unsubscribe.
func (r *ruleRig) bootOnce() error {
	r.t.Helper()
	before := r.statusRevision()
	// A restart is a new process: the process-global command registry starts
	// empty, as composeRuntime's registerProductCommands expects.
	agenticdispatch.ClearGlobalCommands()
	cfg := ruleRigConfig(r.t, r.broker.URL, r.modelURL, r.rules, r.edit)
	r.setPorts(cfg)
	// The pause subscribers composeRuntime starts live until its context ends.
	ctx, cancel := context.WithCancel(r.ctx)
	rt, err := composeRuntime(ctx, cfg, r.broker.Client, quietLogger(), "", "")
	if err != nil {
		cancel()
		return err
	}
	// Looked up before the launch: a failed StartAll clears the service map.
	svc, ok := rt.manager.GetService("component-manager")
	require.True(r.t, ok)
	components, ok := svc.(*service.ComponentManager)
	require.True(r.t, ok, "component-manager is %T", svc)
	r.rt, r.cancel = rt, cancel
	if r.compose != nil {
		r.compose(rt)
	}
	// The signal's context descends from the boot's, as in runWithSignalHandling,
	// so the signal leaves the pause subscribers to the boot's own cancel.
	signalCtx, signal := context.WithCancel(ctx)
	r.signal, r.done = signal, make(chan error, 1)
	go func(done chan<- error) {
		done <- runUntilShutdown(signalCtx, rt.manager, rt.rules, 10*time.Second)
	}(r.done)

	returned, bootErr := false, error(nil)
	require.Eventually(r.t, func() bool {
		select {
		case bootErr = <-r.done:
			returned = true
			return true
		default:
		}
		status, ok := components.GetComponentStatus()["rule"]
		return ok && status.State == component.StateStarted
	}, 20*time.Second, 20*time.Millisecond, "the rule processor never started")
	if returned {
		// runUntilShutdown already stopped the rules and every service.
		cancel()
		r.rt = nil
		require.NoError(r.t, configStop(rt.configManager), "after a failed boot: %v", bootErr)
		require.Error(r.t, bootErr, "runUntilShutdown returned during boot without a shutdown signal")
		return fmt.Errorf("runUntilShutdown returned during boot: %w", bootErr)
	}
	if r.entityPack() {
		require.Eventually(r.t, func() bool {
			if r.statusRevision() <= before {
				return false
			}
			entry, err := r.status.Get(r.ctx, ruleStatusKey)
			require.NoError(r.t, err)
			var envelope graph.IndexStatusResponse
			require.NoError(r.t, json.Unmarshal(entry.Value(), &envelope))
			return entry.Revision() > before && envelope.BootstrapComplete
		}, 20*time.Second, 20*time.Millisecond, "the rule processor never completed its bootstrap")
	}
	if r.org != "" {
		require.Equal(r.t, r.platform, rt.platform.Platform, "a restart keeps the stored platform ID")
	}
	r.org, r.platform = rt.platform.Org, rt.platform.Platform
	return nil
}

// ruleStatusKey is the rig pack's readiness key on GRAPH_STATUS.
const ruleStatusKey = "rule.semteams"

// statusRevision is the rig pack's last readiness revision, 0 before any.
// The rig never creates GRAPH_STATUS: graph-ingest owns it.
func (r *ruleRig) statusRevision() uint64 {
	r.t.Helper()
	if r.status == nil {
		js, err := r.broker.Client.JetStream()
		require.NoError(r.t, err)
		r.status, err = js.KeyValue(r.ctx, "GRAPH_STATUS")
		if errors.Is(err, jetstream.ErrBucketNotFound) {
			r.status = nil
			return 0
		}
		require.NoError(r.t, err)
	}
	entry, err := r.status.Get(r.ctx, ruleStatusKey)
	if errors.Is(err, jetstream.ErrKeyNotFound) {
		return 0
	}
	require.NoError(r.t, err)
	return entry.Revision()
}

// entityPack reports whether the rig's rule processor has an entity input; a
// pack of cron rules alone has none and publishes no readiness.
func (r *ruleRig) entityPack() bool {
	r.t.Helper()
	cfg := ruleRigConfig(r.t, r.broker.URL, r.modelURL, r.rules, r.edit)
	var c struct {
		Ports struct {
			Inputs []any `json:"inputs"`
		} `json:"ports"`
	}
	require.NoError(r.t, json.Unmarshal(cfg.Components["rule"].Config, &c))
	return len(c.Ports.Inputs) > 0
}

// stop ends runUntilShutdown as a shutdown signal does (rules first, then
// every service) and stops the configuration manager after it, as run() does.
func (r *ruleRig) stop() {
	r.t.Helper()
	r.signal()
	select {
	case err := <-r.done:
		require.NoError(r.t, err)
	case <-time.After(30 * time.Second):
		require.Fail(r.t, "runUntilShutdown did not return after the shutdown signal")
	}
	r.cancel()
	require.NoError(r.t, configStop(r.rt.configManager))
	r.rt = nil
}

// restart stops the runtime and boots it again on the same broker and
// storage, returning once the new processor has dealt with every stored
// entity (boot).
func (r *ruleRig) restart() {
	r.t.Helper()
	r.stop()
	r.boot()
}

// composedRigComponents are the shipped e2e components a composed rig keeps
// beside graph-ingest and the rule processor: the HTTP gateways and the
// object store are left out.
var composedRigComponents = []string{"graph-query", "teams-loop", "agentic-model", "agentic-tools", "teams-dispatch"}

// e2eModelURL is the mock-llm service address the shipped e2e bootstrap names.
const e2eModelURL = "http://mock-llm:8080"

// ruleRigConfig is the shipped e2e bootstrap reduced to graph-ingest and the
// rule processor, with the processor reading host paths of the chosen rules.
// A non-empty modelURL also keeps composedRigComponents and points the
// model endpoints at it.
func ruleRigConfig(t *testing.T, natsURL, modelURL string, rules []string, edit func(map[string]any)) *config.Config {
	t.Helper()
	data, err := os.ReadFile("../../configs/e2e-flow-bootstrap.json")
	require.NoError(t, err)
	if modelURL != "" {
		require.Contains(t, string(data), e2eModelURL)
		data = []byte(strings.ReplaceAll(string(data), e2eModelURL, modelURL))
	}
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
	kept := config.ComponentConfigs{"graph-ingest": cfg.Components["graph-ingest"], "rule": ruleComponent}
	if modelURL != "" {
		for _, name := range composedRigComponents {
			instance, ok := cfg.Components[name]
			require.True(t, ok && instance.Enabled, "the e2e bootstrap enables %s", name)
			kept[name] = instance
		}
	}
	cfg.Components = kept
	cfg.Services = types.ServiceConfigs{"component-manager": {Enabled: true, Config: json.RawMessage(`{}`)}}
	cfg.NATS.URLs = []string{natsURL}
	return cfg
}

// setPorts gives cfg fresh HTTP and metrics ports. Setting them here also keeps
// ensureServiceManagerConfig and ensureMetricsConfig from adding the fixed
// :8080 and :9090 defaults (#463). After a first boot, even a failed one, the
// configuration bucket holds that boot's ports and wins over a file of the same
// version (semengine@v0.1.0-alpha.16 config/doc.go:102-107), so the stored
// entries are replaced too.
func (r *ruleRig) setPorts(cfg *config.Config) {
	r.t.Helper()
	httpPort, metricsPort := r.ports(r.t)
	ports := types.ServiceConfigs{
		"service-manager": {Enabled: true, Config: json.RawMessage(fmt.Sprintf(`{"http_port":%d}`, httpPort))},
		"metrics":         {Enabled: true, Config: json.RawMessage(fmt.Sprintf(`{"port":%d,"path":"/metrics"}`, metricsPort))},
	}
	maps.Copy(ports, r.services)
	bucket, err := config.BucketName(cfg.Platform.Org, cfg.Platform.ID)
	require.NoError(r.t, err)
	js, err := r.broker.Client.JetStream()
	require.NoError(r.t, err)
	stored, err := js.KeyValue(r.ctx, bucket)
	firstBoot := errors.Is(err, jetstream.ErrBucketNotFound)
	if !firstBoot {
		require.NoError(r.t, err)
	}
	for name, service := range ports {
		cfg.Services[name] = service
		if firstBoot {
			continue
		}
		raw, err := json.Marshal(service)
		require.NoError(r.t, err)
		_, err = stored.Put(r.ctx, "services."+name, raw)
		require.NoError(r.t, err)
	}
}

// freePorts returns two distinct loopback ports the kernel reported free. Both
// probes stay open until both ports are chosen, so the two cannot match.
// shortcut: another process can take a port between the probe's close and the
// runtime's bind, which tryBoot answers by booting again; upgrade to a native
// ephemeral bind once SemEngine offers one (http_port 0 and metrics port 0 map
// to 8080 and 9090 at semengine@v0.1.0-alpha.16
// service/service_manager.go:165-166 and service/metrics.go:77-78).
func freePorts(t *testing.T) (int, int) {
	t.Helper()
	first, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer first.Close()
	second, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer second.Close()
	return first.Addr().(*net.TCPAddr).Port, second.Addr().(*net.TCPAddr).Port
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

// seed creates id with facts (a []any value is one statement per element) and returns the revision graph-ingest committed.
func (r *ruleRig) seed(id string, facts map[string]any) uint64 {
	r.t.Helper()
	triples := make([]message.Triple, 0, len(facts))
	for p, v := range facts {
		if many, ok := v.([]any); ok {
			for _, one := range many {
				triples = append(triples, r.triple(id, p, one))
			}
			continue
		}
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
	return r.setAs(rigSource, id, predicate, values...)
}

// setAs is set under another writer's source, for a fact production writes
// under that source (graph.SourceRule for a rule-maintained marker), so the
// rule that later reconciles it replaces it as it does in production.
func (r *ruleRig) setAs(source, id, predicate string, values ...any) uint64 {
	r.t.Helper()
	current := r.read(id)
	desired := make([]message.Triple, 0, len(values))
	for _, v := range values {
		tr := r.triple(id, predicate, v)
		tr.Source = source
		desired = append(desired, tr)
	}
	resp, err := r.mutation.Reconcile(r.ctx, graph.ReconcilePredicatesRequest{
		EntityID: id, ExpectedRevision: current.KVRevision, Source: source,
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
	var last []byte
	ok := assert.Eventually(r.t, func() bool {
		entry, err := r.state.Get(r.ctx, key)
		if errors.Is(err, jetstream.ErrKeyNotFound) {
			return false
		}
		require.NoError(r.t, err)
		last = entry.Value()
		rec = ruleRecord{}
		require.NoError(r.t, json.Unmarshal(last, &rec))
		return rec.SourceRevision >= revision
	}, 20*time.Second, 20*time.Millisecond)
	require.True(r.t, ok, "rule %s never evaluated %s at revision %d; last record %s", ruleID, id, revision, last)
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

// run creates a run through the agent-run workflow, as Mint does, in phase
// with origin (empty for none), and returns its entity ID.
func (r *ruleRig) run(token, phase, origin string) string {
	r.t.Helper()
	id := r.runID(token)
	require.NoError(r.t, r.lifecycle.Create(r.ctx, &agentrun.AgentRun{EntityIDField: id, PhaseField: phase, OriginEntityID: origin}))
	return id
}

// getRun reads a run through the agent-run workflow.
func (r *ruleRig) getRun(id string) *agentrun.AgentRun {
	r.t.Helper()
	p, err := r.lifecycle.Get(r.ctx, agentrun.WorkflowName, id)
	require.NoError(r.t, err)
	run, ok := p.(*agentrun.AgentRun)
	require.True(r.t, ok, "run %T", p)
	return run
}

// values returns the object of every statement of predicate on id, as text.
func (r *ruleRig) values(id, predicate string) []string {
	r.t.Helper()
	var out []string
	for _, tr := range r.read(id).Entity.Triples {
		if tr.Predicate == predicate {
			out = append(out, fmt.Sprint(tr.Object))
		}
	}
	return out
}
