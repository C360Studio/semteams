//go:build integration

package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/config"
	"github.com/c360studio/semengine/metric"
	rulepkg "github.com/c360studio/semengine/processor/rule"
	"github.com/c360studio/semengine/service"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/internal/agentic/rulefamily"
	"github.com/c360studio/semteams/internal/natstest"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
)

// cronTestRule is a cron rule with the shipped status report action's shape, ticking
// every second so a test sees several ticks.
func cronTestRule(t *testing.T, id string, enabled bool, cooldown string) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"id": id, "type": "cron", "name": id, "enabled": enabled, "schedule": "@every 1s", "cooldown": cooldown,
		"actions": []any{map[string]any{
			"type": "publish_agent", "max_iterations": 0, "subject": "agent.task.coordinator", "role": "coordinator",
			"loop_max_iterations": "8", "model": "coordinator", "prompt": "Scheduled status report check.",
		}},
	})
	require.NoError(t, err)
	return raw
}

// statusReportRule is the shipped scheduled status report with only its schedule and
// cooldown shortened and its enabled flag set, decoded as the rule processor
// decodes it.
func statusReportRule(t *testing.T, enabled bool) rulepkg.Definition {
	t.Helper()
	const path = "../../configs/rules/research/10-scheduled-status-report.json"
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(data, &fields))
	fields["enabled"], fields["schedule"], fields["cooldown"] = enabled, "@every 1s", "1ms"
	edited, err := json.Marshal(fields)
	require.NoError(t, err)
	def, err := rulepkg.DecodeDefinition(edited, path)
	require.NoError(t, err)
	return def
}

// cronOnlyPack drops the entity input and the run-projection contract: a pack
// of cron rules alone needs no input port, and the processor refuses an entity
// input no rule watches (processor/rule docs/configuration.md, "Cron rules").
func cronOnlyPack(c map[string]any) {
	c["ports"].(map[string]any)["inputs"] = []any{}
	delete(c, "projection_contracts")
}

// gatedPublishAgent wraps SemTeams's publish_agent handler: Run blocks until
// release closes, so a test can hold a tick's work open.
type gatedPublishAgent struct {
	rulepkg.ActionHandler
	calls   atomic.Int64
	started chan struct{}
	once    sync.Once
	release chan struct{}
}

func (g *gatedPublishAgent) Run(ctx context.Context, a rulepkg.Action, ec *rulepkg.ExecutionContext, out rulepkg.Outputs) error {
	g.calls.Add(1)
	g.once.Do(func() { close(g.started) })
	select {
	case <-g.release:
	case <-ctx.Done():
		return ctx.Err()
	}
	return g.ActionHandler.Run(ctx, a, ec, out)
}

// cronTickCount reads semengine_rule_cron_ticks_total for one rule and status
// (processor/rule/metrics.go).
func cronTickCount(t *testing.T, registry *metric.MetricsRegistry, ruleID, status string) float64 {
	t.Helper()
	families, err := registry.PrometheusRegistry().Gather()
	require.NoError(t, err)
	for _, family := range families {
		if family.GetName() != "semengine_rule_cron_ticks_total" {
			continue
		}
		for _, m := range family.GetMetric() {
			labels := map[string]string{}
			for _, l := range m.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			if labels["rule_id"] == ruleID && labels["status"] == status {
				return m.GetCounter().GetValue()
			}
		}
	}
	return 0
}

// TestScheduledCronInflightAndCooldownContainment verifies the two cron
// containment guards required by ADR-060 §7 / #272 on SemEngine's rule
// processor: a tick is skipped while the rule's previous tick still runs
// (inflight_skipped, processor/rule/cron.go), and a cron rule's cooldown holds
// later ticks, kept in the rule's RULE_STATE schedule record so a restart does
// not reopen it (docs/state-tracking.md).
//
// spec: openspec/specs/research-containment/spec.md#Requirement: Scheduled cron inflight, cooldown, and Pattern-B kill-switch containment
func TestScheduledCronInflightAndCooldownContainment(t *testing.T) {
	t.Run("inflight_skips_overlapping_ticks", func(t *testing.T) {
		const ruleID = "scheduled_status_report_inflight_test"
		broker := natstest.New(t)
		ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), time.Minute)
		t.Cleanup(cancel)
		logger := quietLogger()

		data, err := os.ReadFile("../../configs/e2e-flow-bootstrap.json")
		require.NoError(t, err)
		cfg, err := config.NewLoader().LoadFromBytes(data)
		require.NoError(t, err)
		ruleComponent := editComponentConfig(t, cfg.Components["rule"], func(c map[string]any) {
			cronOnlyPack(c)
			// No graph-ingest runs here, so the rule processor declares no
			// graph-mutation output either.
			ports := c["ports"].(map[string]any)
			var outputs []any
			for _, raw := range ports["outputs"].([]any) {
				if out := raw.(map[string]any); out["name"] != "graph_mutations" {
					outputs = append(outputs, out)
				}
			}
			ports["outputs"] = outputs
			c["enable_graph_integration"] = false
			c["rules_files"] = []any{}
			c["inline_rules"] = []json.RawMessage{cronTestRule(t, ruleID, true, "0s")}
		})
		cfg.Components = config.ComponentConfigs{"rule": ruleComponent}
		cfg.Services = types.ServiceConfigs{}
		cfg.NATS.URLs = []string{broker.URL}
		require.NoError(t, config.NewStreamsManager(broker.Client, logger).EnsureStreams(ctx, cfg))
		configManager, err := config.NewConfigManager(cfg, broker.Client, logger)
		require.NoError(t, err)
		require.NoError(t, configManager.Start(ctx))
		t.Cleanup(func() { require.NoError(t, configStop(configManager)) })
		// The rule processor registered with SemTeams's publish_agent behind a
		// gate; SemEngine exports no evaluator outside a running processor.
		platform := extractPlatformMeta(configManager.GetConfig().Get())
		gate := &gatedPublishAgent{
			ActionHandler: rulefamily.NewPublishAgentHandler(rulefamily.Config{Platform: platform, Logger: logger}),
			started:       make(chan struct{}), release: make(chan struct{}),
		}
		t.Cleanup(func() {
			select {
			case <-gate.release:
			default:
				close(gate.release)
			}
		})
		registry := component.NewRegistry()
		require.NoError(t, rulepkg.RegisterWith(registry, rulepkg.Extensions{
			Handlers: map[string]rulepkg.ActionHandler{rulefamily.ActionTypePublishAgent: gate},
		}))

		payloads, err := buildPayloadRegistry()
		require.NoError(t, err)
		metrics := metric.NewMetricsRegistry()
		svc, err := service.NewComponentManager(json.RawMessage(`{}`), &service.Dependencies{
			NATSClient: broker.Client, Manager: configManager, ComponentRegistry: registry, PayloadRegistry: payloads,
			MetricsRegistry: metrics, Logger: logger, Platform: platform,
		})
		require.NoError(t, err)
		components := svc.(*service.ComponentManager)
		t.Cleanup(func() {
			stopCtx, stopCancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer stopCancel()
			require.NoError(t, components.Stop(stopCtx))
		})
		require.NoError(t, components.Start(ctx))

		select {
		case <-gate.started:
		case <-ctx.Done():
			t.Fatal("the cron rule never ran its first tick")
		}
		// Explicit synchronization: wait until the processor reports a tick it
		// skipped because the held one was still running.
		require.Eventually(t, func() bool {
			return cronTickCount(t, metrics, ruleID, "inflight_skipped") >= 1
		}, 10*time.Second, 50*time.Millisecond, "an overlapping tick must be counted as inflight_skipped")
		require.Equal(t, int64(1), gate.calls.Load(), "an overlapping tick must not run while the first is in flight")
		close(gate.release)
		require.Eventually(t, func() bool {
			return cronTickCount(t, metrics, ruleID, "success") >= 1
		}, 10*time.Second, 50*time.Millisecond, "the released tick completes")
	})

	t.Run("cooldown_suppresses_subsequent_ticks_across_a_restart", func(t *testing.T) {
		const ruleID = "scheduled_status_report_cooldown_test"
		rig := startRuleRig(t, nil, func(c map[string]any) {
			cronOnlyPack(c)
			c["inline_rules"] = []json.RawMessage{cronTestRule(t, ruleID, true, "1h")}
		})
		var tasks []*agentic.TaskMessage
		require.Eventually(t, func() bool {
			tasks = append(tasks, rig.drainTasks()...)
			return len(tasks) > 0
		}, 10*time.Second, 50*time.Millisecond, "the first tick must publish a coordinator task")
		require.Len(t, tasks, 1, "one tick inside the cooldown window")
		require.NotNil(t, tasks[0].MaxIterations)
		require.Equal(t, 8, *tasks[0].MaxIterations)

		entry, err := rig.state.Get(rig.ctx, "semteams."+ruleID+".schedule")
		require.NoError(t, err, "the cron rule's schedule record holds its fired_at")
		var record struct {
			FiredAt *time.Time `json:"fired_at"`
		}
		require.NoError(t, json.Unmarshal(entry.Value(), &record))
		require.NotNil(t, record.FiredAt)

		// Ticks keep coming every second; a quiet window over several of them
		// is the only observation of an absent publish. Restarting proves the
		// window lives in storage, not in the process.
		rig.restart()
		require.Zero(t, countTasksWithin(t, rig, 2500*time.Millisecond), "a 1h cooldown must hold every later tick, across a restart")
	})
}

// TestScheduledCronPatternBKillSwitch verifies that disabling a scheduled
// cron rule through the rule ConfigManager (SaveRule with enabled false)
// reaches the running rule processor without a restart and stops its ticks
// (processor/rule docs/configuration.md, "Cron": a running processor takes a
// new rule set). The shipped status report rule is disabled by default.
//
// spec: openspec/specs/research-containment/spec.md#Requirement: Scheduled cron inflight, cooldown, and Pattern-B kill-switch containment
func TestScheduledCronPatternBKillSwitch(t *testing.T) {
	const ruleID = "scheduled_status_report"
	require.False(t, decodeRigRule(t, "research/10-scheduled-status-report.json").Enabled,
		"shipped 10-scheduled-status-report.json must be disabled by default")
	rig := startRuleRig(t, []string{"research/10-scheduled-status-report.json"}, cronOnlyPack)

	require.NoError(t, rig.rt.rules.SaveRule(rig.ctx, ruleID, statusReportRule(t, true)))
	fetch, fetchCancel := context.WithTimeout(rig.ctx, 10*time.Second)
	defer fetchCancel()
	msg, err := rig.tasks.Next(jetstream.FetchContext(fetch))
	require.NoError(t, err, "the enabled stored rule must tick and publish")
	env, err := rig.payloads.Decode(msg.Data())
	require.NoError(t, err)
	require.NoError(t, msg.Ack())
	task, ok := env.Payload().(*agentic.TaskMessage)
	require.True(t, ok, "payload %T", env.Payload())
	require.NotNil(t, task.MaxIterations)
	require.Equal(t, 8, *task.MaxIterations)
	require.Contains(t, task.Prompt, "@status")

	require.NoError(t, rig.rt.rules.SaveRule(rig.ctx, ruleID, statusReportRule(t, false)))
	// The rule manager applies the save asynchronously and ticks come every
	// second, so the absence of a tick is observed over windows: the first may
	// hold the one tick admitted before the apply, the second must hold none.
	require.LessOrEqual(t, countTasksWithin(t, rig, 2500*time.Millisecond), 1, "at most one tick races the disable")
	require.Zero(t, countTasksWithin(t, rig, 2500*time.Millisecond), "the disabled rule kept ticking")
}

// countTasksWithin counts agent tasks published within window.
func countTasksWithin(t *testing.T, rig *ruleRig, window time.Duration) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(rig.ctx, window)
	defer cancel()
	n := 0
	for {
		msg, err := rig.tasks.Next(jetstream.FetchContext(ctx))
		if err != nil {
			// nats.go ends a context-bounded fetch with its own timeout just
			// before the deadline; any other error is a failure.
			if !errors.Is(err, nats.ErrTimeout) && !errors.Is(err, context.DeadlineExceeded) {
				require.NoError(t, err)
			}
			return n
		}
		require.NoError(t, msg.Ack())
		n++
	}
}
