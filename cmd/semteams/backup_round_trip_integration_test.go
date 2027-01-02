//go:build integration

package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"

	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/pkg/lifecycle"

	"github.com/c360studio/semteams/cmd/semteams/backup"
	"github.com/c360studio/semteams/internal/agentic/agentrun"
	"github.com/c360studio/semteams/internal/agentic/graphmutation"
	"github.com/c360studio/semteams/internal/natstest"
	"github.com/c360studio/semteams/test/e2e/mock"
)

// telemetry is what a backup leaves out, written out here so that the test does
// not take the list from the code it checks.
var telemetry = []string{"FLOWS", "HEALTH", "KV_GRAPH_STATUS", "LOGS", "METRICS"}

// moveTo starts the product on another broker. What the rig read from the
// first broker is opened again.
func (r *ruleRig) moveTo(broker *natstest.Broker) {
	r.t.Helper()
	r.broker, r.status = broker, nil
	r.boot()
	js, err := broker.Client.JetStream()
	require.NoError(r.t, err)
	r.state, err = js.KeyValue(r.ctx, "RULE_STATE")
	require.NoError(r.t, err)
	r.mutation, err = graphmutation.NewClient(broker.Client, 5*time.Second)
	require.NoError(r.t, err)
	r.reader, err = graph.NewExactEntityReader(broker.Client, 5*time.Second)
	require.NoError(r.t, err)
	r.lifecycle = lifecycle.NewManager(broker.Client, quietLogger())
	require.NoError(r.t, agentrun.Register(r.lifecycle))
}

// keptRecords reads every message of every stream that never expires, one line
// each with its sequence and time, and names the streams that do expire.
func keptRecords(rig *ruleRig, broker *natstest.Broker) (map[string][]string, []string) {
	rig.t.Helper()
	js, err := broker.Client.JetStream()
	require.NoError(rig.t, err)
	kept, expiring := map[string][]string{}, []string{}
	streams := js.ListStreams(rig.ctx)
	for info := range streams.Info() {
		name := info.Config.Name
		if slices.Contains(telemetry, name) {
			continue
		}
		if info.Config.MaxAge > 0 || info.Config.AllowMsgTTL {
			expiring = append(expiring, name)
			continue
		}
		kept[name] = []string{}
		stream, err := js.Stream(rig.ctx, name)
		require.NoError(rig.t, err)
		for seq := max(info.State.FirstSeq, 1); seq <= info.State.LastSeq; seq++ {
			msg, err := stream.GetMsg(rig.ctx, seq)
			if errors.Is(err, jetstream.ErrMsgNotFound) {
				continue
			}
			require.NoError(rig.t, err)
			line, err := json.Marshal([]any{msg.Sequence, msg.Time, msg.Subject, msg.Header, string(msg.Data)})
			require.NoError(rig.t, err)
			kept[name] = append(kept[name], string(line))
		}
	}
	require.NoError(rig.t, streams.Err())
	slices.Sort(expiring)
	return kept, expiring
}

func (r *ruleRig) command(broker *natstest.Broker, args ...string) {
	r.t.Helper()
	r.t.Setenv("SEMTEAMS_NATS_URLS", broker.URL)
	require.NoError(r.t, backup.Run(r.ctx, args, "v-test", io.Discard), args[0])
}

// The composed product stores work with its own writers and is stopped. Its
// backup is restored twice: at once, and as it is when every message in the
// streams that expire is past its limit.
//
// spec: backup-and-export / Restore fills an empty deployment and checks the result
// spec: backup-and-export / A backup holds all stored state or fails
func TestABackupBringsWorkBack(t *testing.T) {
	const (
		ruleID   = "coordinator_respond_direct"
		ruleFile = "coordinator/03b-respond-direct.json"
		runToken = "66666666-6666-4666-8666-666666666661"
	)
	model := mock.NewOpenAIServer().WithCompletionContent("round trip answer")
	require.NoError(t, model.Start("127.0.0.1:0"))
	t.Cleanup(func() { require.NoError(t, model.Stop()) })
	rig := startComposedRig(t, []string{
		"agent-run/02-dispatched-to-executing.json", "agent-run/03-executing-to-completed.json", ruleFile,
	}, model.URL())
	requireComposedStarted(t, rig)

	// Work from GitHub and the portfolio, and a link that a person made.
	gh := startGitHub(t)
	gh.issues["org/control"] = []map[string]any{ghIssue(11, "org/control", 1, "Motor driver"), ghIssue(12, "org/control", 2, "Brake")}
	gh.issues["org/parts"] = []map[string]any{ghIssue(21, "org/parts", 1, "Buy motors")}
	setWorkEnv(t, roverPortfolio, "token", gh.server.URL)
	observer := observe(t, rig, rig.rt.mutation)
	motor, buy, chassis := workID(t, rig, "org/control#1"), workID(t, rig, "org/parts#1"), workID(t, rig, "project:chassis")
	status, body := sendLink(rig, observer, http.MethodPost, "ada", motor, "blocked-by", buy)
	require.Equal(t, http.StatusOK, status, body)
	// GitHub's observation and a person state one link.
	status, body = sendLink(rig, observer, http.MethodPost, "ada", motor, "part-of", chassis)
	require.Equal(t, http.StatusOK, status, body)
	require.Contains(t, links(rig, motor), "operator:ada work.relation.blocked-by "+buy)

	// A setting changed twice, and a finished run.
	for _, reply := range []string{"first reply", "second reply"} {
		require.NoError(t, rig.rt.rules.SaveRule(rig.ctx, ruleID, storedRuleEdit(t, ruleFile, func(f map[string]any) {
			f["on_enter"].([]any)[0].(map[string]any)["object"] = reply
		})))
	}
	run := rig.run(runToken, "dispatched", "")
	require.Equal(t, "complete", rig.submitLoop(rig.loopBucket(), "before-backup", runToken).state)
	rig.set(run, "agent.run.handoff", "before-backup")
	require.Eventually(t, func() bool { return rig.getRun(run).Phase() == "executing" }, 20*time.Second, 20*time.Millisecond)
	rig.set(run, "agent.run.outcome", "success")
	require.Eventually(t, func() bool { return rig.getRun(run).Phase() == "completed" }, 20*time.Second, 20*time.Millisecond)

	all := append(workIDs(t, rig, "program:rover"), motor, buy, chassis, workID(t, rig, "org/control#2"), workID(t, rig, "project:software"), run)
	facts := map[string]*graph.ExactEntity{}
	for _, id := range all {
		facts[id] = rig.read(id)
	}
	platform, source := rig.platform, rig.broker
	rig.stop()

	original, expiring := keptRecords(rig, source)
	require.NotEmpty(t, original["KV_"+graph.BucketEntityStates])
	dir := filepath.Join(t.TempDir(), "backup")
	rig.command(source, "backup", dir)
	rig.command(source, "export", dir+"-work.jsonld")
	exported, err := os.ReadFile(dir + "-work.jsonld")
	require.NoError(t, err)

	for _, late := range []bool{false, true} {
		target := natstest.New(t)
		rig.command(target, "restore", dir)
		restored, limited := keptRecords(rig, target)
		require.Equal(t, original, restored)
		require.Equal(t, expiring, limited)
		js, err := target.Client.JetStream()
		require.NoError(t, err)
		if late {
			for _, name := range expiring {
				stream, err := js.Stream(rig.ctx, name)
				require.NoError(t, err)
				require.NoError(t, stream.Purge(rig.ctx))
			}
		}
		path := filepath.Join(t.TempDir(), "work.jsonld")
		rig.command(target, "export", path)
		again, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, string(exported), string(again))

		rig.moveTo(target)
		requireComposedStarted(t, rig)
		require.Equal(t, platform, rig.platform)
		// The next observation finds the same items under the same IDs.
		observe(t, rig, rig.rt.mutation)
		for id, was := range facts {
			requireSameFacts(t, was, rig.read(id))
		}
		// The stored setting is in effect, and new work completes.
		coordinator := rig.loopID("66666666-6666-4666-8666-666666666663")
		revision := rig.seed(coordinator, map[string]any{
			"agent.loop.role": "coordinator", "coordinator.decision.next-action": "respond_direct", "coordinator.decision.reason": "file reply",
		})
		require.True(t, rig.settled(ruleID, coordinator, revision).IsMatching)
		require.Equal(t, []string{"second reply"}, rig.values(coordinator, "coordinator.clarification.reply"))
		require.Equal(t, "complete", rig.submitLoop(rig.loopBucket(), "after-restore", "").state)
		rig.stop()
	}
}
