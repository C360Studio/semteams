//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/c360studio/semengine/types"
	"github.com/stretchr/testify/require"

	"github.com/c360studio/semteams/cmd/semteams/signin"
	"github.com/c360studio/semteams/test/e2e/mock"
)

// personFacts reads what is stored about a person, without the indexing
// statement that graph-ingest adds itself.
func personFacts(rig *ruleRig, id string) map[string][]any {
	facts := map[string][]any{}
	for _, t := range rig.read(id).Entity.Triples {
		if t.Predicate != "entity.indexing.profile" {
			facts[t.Predicate] = append(facts[t.Predicate], t.Object)
		}
	}
	return facts
}

// The people are written to the real graph three times over a restart: first,
// then with a new name, then with another provider and account.
//
// spec: sign-in / A signed-in person is one graph entity
func TestAPersonStaysOneEntity(t *testing.T) {
	rig := startRuleRig(t, []string{"research/09-loop-failed-run-outcome.json"}, nil)
	write := func(p signin.Person) string {
		settings := &signin.Settings{PublicURL: "https://semteams.example.net", Issuer: p.Issuer, People: []signin.Person{p}}
		s := signin.New(settings, rig.org, rig.platform, quietLogger())
		require.NoError(t, s.WritePeople(rig.ctx, rig.rt.mutation))
		return s.EntityID(p)
	}
	ada := signin.Person{ID: "ada", Name: "Ada", Issuer: "https://one.example.net", Subject: "1001", AllPrograms: signin.RoleAdmin}
	id := write(ada)
	require.Equal(t, fmt.Sprintf("%s.%s.semteams.work.person.ada", rig.org, rig.platform), id)
	// The whole entity: no account, email or role is in it.
	want := map[string][]any{
		"dc.terms.title": {"Ada"}, "work.source.authority": {"native"}, "work.source.kind": {"semteams"},
	}
	require.Equal(t, want, personFacts(rig, id))

	rig.restart()
	ada.Name = "Ada L."
	require.Equal(t, id, write(ada))
	want["dc.terms.title"] = []any{"Ada L."}
	require.Equal(t, want, personFacts(rig, id))

	ada.Issuer, ada.Subject = "https://two.example.net", "another-account"
	require.Equal(t, id, write(ada))
	require.Equal(t, want, personFacts(rig, id))

	// A write that fails is an error that names the person.
	ended, cancel := context.WithCancel(rig.ctx)
	cancel()
	s := signin.New(&signin.Settings{People: []signin.Person{ada}}, rig.org, rig.platform, quietLogger())
	require.ErrorContains(t, s.WritePeople(ended, rig.rt.mutation), "write person ada")
}

// The real dispatch and message-logger routes run behind the middleware, with
// sign-in off: a claimed name is not recorded, and both streams end.
//
// spec: sign-in / Every backend request has a verified person and role
// spec: sign-in / A live stream does not outlive its session
func TestTheRealRoutesUseSignIn(t *testing.T) {
	model := mock.NewOpenAIServer().WithCompletionContent("answer")
	require.NoError(t, model.Start("127.0.0.1:0"))
	t.Cleanup(func() { require.NoError(t, model.Stop()) })
	rig := startComposedRig(t, []string{"agent-run/02-dispatched-to-executing.json"}, model.URL())
	rig.stop()

	settings, err := signin.Load("off", "", "")
	require.NoError(t, err)
	var port int
	rig.ports = func(t *testing.T) (int, int) {
		httpPort, metricsPort := freePorts(t)
		port = httpPort
		return httpPort, metricsPort
	}
	rig.services = types.ServiceConfigs{"message-logger": {
		Enabled: true, Config: json.RawMessage(`{"max_entries":100,"monitor_subjects":["agent.>"]}`),
	}}
	var log bytes.Buffer
	rig.compose = func(rt *composedRuntime) {
		warnings := slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelWarn}))
		s := signin.New(settings, rt.platform.Org, rt.platform.Platform, warnings)
		s.StreamLimit = 2 * time.Second
		rt.manager.UseHTTPMiddleware(productMiddleware(s, rt.chainPauseHTTP, nil, quietLogger())...)
	}
	rig.boot()
	requireComposedStarted(t, rig)
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	ctx, cancel := context.WithTimeout(rig.ctx, 30*time.Second)
	defer cancel()

	send := func(method, path, body string) *http.Response {
		r, err := http.NewRequestWithContext(ctx, method, base+path, bytes.NewBufferString(body))
		require.NoError(t, err)
		r.Header.Set("X-User-Id", "someone")
		resp, err := http.DefaultClient.Do(r)
		require.NoError(t, err)
		t.Cleanup(func() { _ = resp.Body.Close() })
		return resp
	}
	// The full route set replaces the startup routes once every service runs.
	require.Eventually(t, func() bool { return send(http.MethodGet, "/teams-dispatch/loops", "").StatusCode == http.StatusOK },
		20*time.Second, 50*time.Millisecond)

	resp := send(http.MethodPost, "/teams-dispatch/message", `{"content":"hello","user_id":"someone-else"}`)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var reply struct {
		InReplyTo string `json:"in_reply_to"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&reply))
	require.NotEmpty(t, reply.InReplyTo)
	person := fmt.Sprintf("%s.%s.semteams.work.person.local-operator", rig.org, rig.platform)
	require.Eventually(t, func() bool {
		exact, err := rig.reader.ReadExactEntity(ctx, rig.loopID(reply.InReplyTo))
		return err == nil && exact.Entity.GetTriple("agent.loop.user") != nil
	}, 20*time.Second, 50*time.Millisecond, "the message started no loop")
	require.Equal(t, []string{person}, rig.values(rig.loopID(reply.InReplyTo), "agent.loop.user"))

	for _, path := range []string{"/teams-dispatch/activity", "/message-logger/kv/AGENT_LOOPS/watch"} {
		opened := time.Now()
		stream := send(http.MethodGet, path, "")
		require.Equal(t, http.StatusOK, stream.StatusCode, path)
		_, _ = io.Copy(io.Discard, stream.Body) // the limit can cut the last bytes
		require.GreaterOrEqual(t, time.Since(opened), 1900*time.Millisecond, "%s ended before its limit", path)
		require.Less(t, time.Since(opened), 15*time.Second, "%s outlived its limit", path)
	}

	// With sign-in on, a stranger gets 401 from the first answer on, while the
	// services are still starting.
	rig.stop()
	require.Empty(t, log.String(), "the real server must accept the write limit")
	settings = &signin.Settings{PublicURL: "https://semteams.example.net", People: []signin.Person{}}
	var statuses chan map[int]int
	booted := make(chan struct{})
	ports := rig.ports
	rig.ports = func(t *testing.T) (int, int) {
		httpPort, metricsPort := ports(t)
		answers := make(chan map[int]int, 1)
		statuses = answers // a boot that lost its port is tried again on another
		go func() {
			seen := map[int]int{}
			for {
				select {
				case <-booted:
					answers <- seen
					return
				case <-time.After(5 * time.Millisecond):
				}
				r, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/teams-dispatch/loops", httpPort), nil)
				if err != nil {
					continue
				}
				if resp, err := http.DefaultClient.Do(r); err == nil { // not listening yet is fine
					_ = resp.Body.Close()
					seen[resp.StatusCode]++
				}
			}
		}()
		return httpPort, metricsPort
	}
	rig.boot()
	requireComposedStarted(t, rig)
	close(booted)
	seen := <-statuses
	require.Positive(t, seen[http.StatusUnauthorized])
	require.Len(t, seen, 1, "answers during startup: %v", seen)
}
