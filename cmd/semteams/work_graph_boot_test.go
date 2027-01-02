package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/pkg/projection"
	"github.com/c360studio/semengine/types"
	"github.com/stretchr/testify/require"

	"github.com/c360studio/semteams/cmd/semteams/workgraph"
)

// setWorkEnv points the observation at a portfolio document and a GitHub.
func setWorkEnv(t *testing.T, document, token, api string) {
	t.Helper()
	path := ""
	if document != "" {
		path = filepath.Join(t.TempDir(), "portfolio.json")
		require.NoError(t, os.WriteFile(path, []byte(document), 0o600))
	}
	t.Setenv("SEMTEAMS_PORTFOLIO_PATH", path)
	t.Setenv("SEMTEAMS_GITHUB_TOKEN", token)
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("SEMTEAMS_GITHUB_API_URL", api)
}

const onePartsRepository = `{"programs":[{"id":"rover","name":"Rover","projects":[{"id":"chassis","name":"Chassis","repositories":[{"owner":"org","name":"parts"}]}]}]}`

// deafGraph answers nothing that could be stored.
type deafGraph struct{}

var errDeaf = errors.New("no answer")

func (deafGraph) ReadAuthoritative(context.Context, string) (*graph.ExactEntity, error) {
	return nil, errDeaf
}
func (deafGraph) Create(context.Context, projection.CreateMutation) (projection.MutationReceipt, error) {
	return projection.MutationReceipt{}, errDeaf
}
func (deafGraph) Reconcile(context.Context, projection.ReconcileMutation) (projection.MutationReceipt, error) {
	return projection.MutationReceipt{}, errDeaf
}

// The stop signal arrives while GitHub holds its answer back. The observation
// ends first and the services after it.
//
// spec: work-entities / A failed observation is never shown as no work
func TestTheObservationEndsBeforeTheServices(t *testing.T) {
	ctx, signal := context.WithCancel(t.Context())
	defer signal()
	asked, ended := make(chan struct{}), make(chan struct{})
	gitHub := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // the server notices that the client left only after this
		close(asked)
		<-r.Context().Done()
		close(ended)
	}))
	t.Cleanup(gitHub.Close)
	setWorkEnv(t, onePartsRepository, "token", gitHub.URL)
	observer, err := newWorkObserver(types.PlatformMeta{Org: "acme", Platform: "dep1"}, deafGraph{}, slog.New(slog.DiscardHandler))
	require.NoError(t, err)

	var calls []string
	services := &lifecycleProbe{calls: &calls, signal: func() {}}
	observed := servicesWithObserver{serviceLifecycle: services, observer: observer, interval: time.Hour}
	go func() {
		<-asked
		signal()
	}()
	require.NoError(t, runUntilShutdown(ctx, observed, nil, 5*time.Second))
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the read went on after the shutdown")
	}
	require.Equal(t, []string{"services"}, calls)
}

// heldGraph holds the first read until release and ignores its context, as a
// write that cannot be interrupted does.
type heldGraph struct {
	deafGraph
	reading, release chan struct{}
}

func (g heldGraph) ReadAuthoritative(context.Context, string) (*graph.ExactEntity, error) {
	select {
	case g.reading <- struct{}{}:
	default:
	}
	<-g.release
	return nil, errDeaf
}

// spec: work-entities / A failed observation is never shown as no work
func TestStoppingWaitsForTheObservation(t *testing.T) {
	setWorkEnv(t, onePartsRepository, "", "")
	g := heldGraph{reading: make(chan struct{}, 1), release: make(chan struct{})}
	observer, err := newWorkObserver(types.PlatformMeta{Org: "acme", Platform: "dep1"}, g, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	var calls []string
	observed := servicesWithObserver{serviceLifecycle: &lifecycleProbe{calls: &calls, signal: func() {}}, observer: observer, interval: time.Hour}
	require.NoError(t, observed.StartAll(t.Context()))
	<-g.reading

	// It does not end in time: that is an error, and the services stop anyway.
	short, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	require.ErrorContains(t, observed.StopAll(short), "stop work observation")
	require.Equal(t, []string{"services"}, calls)

	close(g.release)
	require.NoError(t, observed.StopAll(t.Context()))
}

// spec: work-entities / A failed observation is never shown as no work
func TestAFailedStartObservesNothing(t *testing.T) {
	setWorkEnv(t, onePartsRepository, "", "")
	g := heldGraph{reading: make(chan struct{}, 1), release: make(chan struct{})}
	close(g.release)
	observer, err := newWorkObserver(types.PlatformMeta{Org: "acme", Platform: "dep1"}, g, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	refused := errors.New("not ready")
	observed := servicesWithObserver{serviceLifecycle: &lifecycleProbe{signal: func() {}, startError: refused}, observer: observer, interval: time.Hour}
	require.ErrorIs(t, runUntilShutdown(t.Context(), observed, nil, time.Second), refused)
	require.Empty(t, g.reading)
}

// spec: work-entities / A failed observation is never shown as no work
func TestTheStateSaysWhyNothingIsObserved(t *testing.T) {
	state := func() string {
		observer, err := newWorkObserver(types.PlatformMeta{Org: "acme", Platform: "dep1"}, deafGraph{}, slog.New(slog.DiscardHandler))
		require.NoError(t, err)
		return observation(t, observer)
	}
	setWorkEnv(t, "", "token", "")
	require.JSONEq(t, `{"observation":"off","reason":"SEMTEAMS_PORTFOLIO_PATH is not set"}`, state())
	setWorkEnv(t, onePartsRepository, "token", "")
	require.JSONEq(t, `{"observation":"on","portfolio":{"state":"pending"},"repositories":[{"repository":"org/parts","state":"pending"}]}`, state())

	setWorkEnv(t, `{"programs":1}`, "token", "")
	_, err := newWorkObserver(types.PlatformMeta{}, deafGraph{}, slog.New(slog.DiscardHandler))
	require.ErrorContains(t, err, "SEMTEAMS_PORTFOLIO_PATH")
}

// observation is the body of GET /work-graph/observation.
func observation(t *testing.T, observer *workgraph.Observer) string {
	t.Helper()
	rec := httptest.NewRecorder()
	observer.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/work-graph/observation", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	return rec.Body.String()
}
