//go:build integration

package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/c360studio/semengine/config"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/cmd/semteams/vocab"
	agenticdispatch "github.com/c360studio/semteams/internal/agentic/dispatch"
	agvocab "github.com/c360studio/semteams/internal/agentic/vocab"
	"github.com/c360studio/semteams/internal/natstest"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"
)

// Seeded values the stored configuration carries and the file does not. The
// test's oracle is these literals, never the configuration manager's view.
const (
	bootOrderStoredStream          = "BOOT_ORDER_STORED"
	bootOrderStoredLoopsBucket     = "BOOT_ORDER_LOOPS"
	bootOrderStoredFailedSubject   = "bootorder.failed.*"
	bootOrderStoredApprovalSubject = "agent.approval_pending.stored.*"
)

// TestComposeRuntimeBootsFromStoredConfiguration seeds a configuration bucket
// whose stored services and components differ from the file at the same
// version, then runs the production composition (composeRuntime). Every
// post-Start consumer must see the stored values: a step handed the file
// configuration instead runs the file's services, misses the stored
// component's stream, or wires tools and pause subscribers from file ports.
//
// spec: openspec/specs/runtime-composition/spec.md#Requirement: Boot runs on the effective configuration
func TestComposeRuntimeBootsFromStoredConfiguration(t *testing.T) {
	// run() registers boot vocabularies before composeRuntime (step 0).
	agvocab.Register()
	vocab.Register()
	tc := natstest.New(t)
	// Owner Stop runs before this cancel; t.Context alone would cancel Start
	// authority before t.Cleanup.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), 60*time.Second)
	t.Cleanup(cancel)
	logger := quietLogger()
	file := bootOrderFileConfig(t, tc.URL)

	// Seed: a first boot pushes the file, then the operator's stored edits
	// land at the same version. No stream is created here.
	seed, err := config.NewConfigManager(file.Clone(), tc.Client, logger)
	require.NoError(t, err)
	require.NoError(t, seed.Start(ctx))
	require.NoError(t, seed.PutComponentToKV(ctx, "agentic-tools", storedToolsComponent(t, file.Components["agentic-tools"])))
	require.NoError(t, seed.PutComponentToKV(ctx, "teams-loop", storedLoopComponent(t, file.Components["teams-loop"])))
	require.NoError(t, seed.Stop(ctx))

	js, err := tc.Client.JetStream()
	require.NoError(t, err)
	bucket, err := config.BucketName(file.Platform.Org, file.Platform.ID)
	require.NoError(t, err)
	kv, err := js.KeyValue(ctx, bucket)
	require.NoError(t, err)
	messageLogger, err := json.Marshal(types.ServiceConfig{Enabled: true, Config: json.RawMessage(`{"max_entries":100,"monitor_subjects":["agent.>"]}`)})
	require.NoError(t, err)
	_, err = kv.Put(ctx, "services.message-logger", messageLogger)
	require.NoError(t, err)
	require.NoError(t, kv.Delete(ctx, "services.log-forwarder"))
	_, err = js.Stream(ctx, bootOrderStoredStream)
	require.ErrorIs(t, err, jetstream.ErrStreamNotFound, "seeding must not create the stored component's stream")
	_, err = tc.CreateKVBucket(ctx, bootOrderStoredLoopsBucket)
	require.NoError(t, err)

	// composeRuntime registers product commands in a process-global registry,
	// which a process boots once; other tests in this binary compose too.
	agenticdispatch.ClearGlobalCommands()
	t.Cleanup(agenticdispatch.ClearGlobalCommands)
	rt, err := composeRuntime(ctx, file, tc.Client, logger, "", "")
	require.NoError(t, err)
	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer stopCancel()
		require.NoError(t, rt.rules.Stop(stopCtx))
		require.NoError(t, rt.configManager.Stop(stopCtx))
	})

	// Services: the stored map, plus the in-memory defaults on the map passed.
	_, running := rt.manager.GetService("message-logger")
	require.True(t, running, "stored service must run")
	_, running = rt.manager.GetService("log-forwarder")
	require.False(t, running, "file-only service must not run")
	for _, name := range []string{"service-manager", "metrics"} {
		require.Contains(t, rt.effective.Services, name, "%s default must be applied to what is passed", name)
	}

	// Streams: the stored component's port declares a stream the file lacks.
	_, err = js.Stream(ctx, bootOrderStoredStream)
	require.NoError(t, err, "stream declared by a stored component must exist after boot")

	// Tool and pause wiring: stored component settings.
	require.Equal(t, []string{"ask_user"}, rt.wiring.restrictedDecideActions)
	require.Equal(t, bootOrderStoredLoopsBucket, rt.wiring.loopsBucket)
	require.Equal(t, bootOrderStoredFailedSubject, rt.wiring.loopFailedSubject)
	require.Equal(t, bootOrderStoredApprovalSubject, rt.wiring.approvalPendingSubject)

	// Platform: the minted ID, not the declared stem.
	require.Equal(t, file.Platform.Org, rt.platform.Org)
	require.True(t, strings.HasPrefix(rt.platform.Platform, file.Platform.ID+"-"), "platform must be minted from the stem, got %q", rt.platform.Platform)

	// Defaults stay in memory: boot writes no default service to the bucket.
	for _, key := range []string{"services.service-manager", "services.metrics"} {
		_, err := kv.Get(ctx, key)
		require.ErrorIs(t, err, jetstream.ErrKeyNotFound, "boot persisted default %s", key)
	}
}

// bootOrderFileConfig is the file configuration: the shipped bootstrap's
// streams and composition less the rule processor (the component manager
// validates the flow graph when it is constructed), with file-only services. The stored component stream is admitted as archival so only the
// stored port, not the file, declares it.
func bootOrderFileConfig(t *testing.T, natsURL string) *config.Config {
	t.Helper()
	data, err := os.ReadFile("../../configs/flow-bootstrap.json")
	require.NoError(t, err)
	cfg, err := config.NewLoader().LoadFromBytes(data)
	require.NoError(t, err)
	for _, name := range []string{"teams-loop", "agentic-tools", "teams-dispatch"} {
		require.Contains(t, cfg.Components, name)
	}
	// The rule processor reads container rule paths (/app/configs/rules) at
	// construction, so it runs with none; boot wiring reads none of its
	// settings, but the rule manager starts on exactly one rule processor
	// (SemEngine processor/rule/config_manager.go:115-135). With no rule, the
	// processor refuses an entity input (no rule has an entity pattern), so the
	// pack drops it as a cron-only pack does.
	cfg.Components["rule"] = editComponentConfig(t, cfg.Components["rule"], func(c map[string]any) {
		c["rules_files"] = []any{}
		cronOnlyPack(c)
	})
	cfg.Platform.ID = "boot-order"
	cfg.NATS.URLs = []string{natsURL}
	cfg.Services = types.ServiceConfigs{
		"component-manager": {Enabled: true, Config: json.RawMessage(`{}`)},
		"log-forwarder":     {Enabled: true, Config: json.RawMessage(`{"min_level":"INFO","exclude_sources":[]}`)},
	}
	cfg.ArchivalStreams = config.ArchivalStreams{
		bootOrderStoredStream: {Owner: "boot-order-test", Reason: "declared only by a stored component port"},
	}
	return cfg
}

func storedToolsComponent(t *testing.T, file types.ComponentConfig) types.ComponentConfig {
	t.Helper()
	return editComponentConfig(t, file, func(c map[string]any) {
		c["restricted_decide_actions"] = []any{"ask_user"}
		ports := c["ports"].(map[string]any)
		ports["inputs"] = append(ports["inputs"].([]any), map[string]any{
			"name": "agent_loops", "config": map[string]any{"kind": "kv-read", "bucket": bootOrderStoredLoopsBucket},
		})
	})
}

func storedLoopComponent(t *testing.T, file types.ComponentConfig) types.ComponentConfig {
	t.Helper()
	return editComponentConfig(t, file, func(c map[string]any) {
		for _, raw := range c["ports"].(map[string]any)["outputs"].([]any) {
			port := raw.(map[string]any)
			switch port["name"] {
			case "agent.failed":
				// Moved onto a stream only the stored configuration declares.
				port["config"].(map[string]any)["stream_name"] = bootOrderStoredStream
				port["config"].(map[string]any)["subjects"] = []any{bootOrderStoredFailedSubject}
			case "agent.approval_pending":
				port["config"].(map[string]any)["subjects"] = []any{bootOrderStoredApprovalSubject}
			}
		}
	})
}

func editComponentConfig(t *testing.T, file types.ComponentConfig, edit func(map[string]any)) types.ComponentConfig {
	t.Helper()
	var c map[string]any
	require.NoError(t, json.Unmarshal(file.Config, &c))
	edit(c)
	raw, err := json.Marshal(c)
	require.NoError(t, err)
	file.Config = raw
	return file
}

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// configStop stops a configuration manager under a fresh bounded context.
func configStop(m *config.Manager) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return m.Stop(ctx)
}
