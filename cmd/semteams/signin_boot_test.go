package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// spec: sign-in / Sign-in is set up or switched off on purpose
func TestCheckSignIn(t *testing.T) {
	t.Setenv("SEMTEAMS_OIDC_CLIENT_SECRET", "")
	t.Setenv("SEMTEAMS_SIGN_IN", "")
	_, err := checkSignIn(false)
	require.ErrorContains(t, err, "SEMTEAMS_SIGN_IN")
	_, err = checkSignIn(true)
	require.NoError(t, err, "--validate checks a config file without a deployment's settings")

	bad := filepath.Join(t.TempDir(), "signin.json")
	require.NoError(t, os.WriteFile(bad, []byte(`{"people":1}`), 0o600))
	t.Setenv("SEMTEAMS_SIGN_IN", bad)
	_, err = checkSignIn(true)
	require.ErrorContains(t, err, "signin.json", "--validate checks the sign-in file when it is set")

	t.Setenv("SEMTEAMS_SIGN_IN", "off")
	settings, err := checkSignIn(false)
	require.NoError(t, err)
	require.True(t, settings.Off)
}

// spec: sign-in / A signed-in person is one graph entity
func TestAFailedPersonWriteStopsStartup(t *testing.T) {
	var calls []string
	ctx, signal := context.WithCancel(t.Context())
	defer signal()
	services := &lifecycleProbe{calls: &calls, signal: func() { calls = append(calls, "start") }}
	refused := errors.New("write person ada to the graph: refused")
	people := servicesWithPeople{serviceLifecycle: services, writePeople: func(context.Context) error {
		calls = append(calls, "people")
		return refused
	}}
	require.ErrorIs(t, runUntilShutdown(ctx, people, nil, time.Second), refused)
	require.Equal(t, []string{"start", "people", "services"}, calls, "the services stop after the failed write")

	// Services that did not start are not followed by a write.
	calls, services.startError = nil, errors.New("not ready")
	require.ErrorIs(t, runUntilShutdown(ctx, people, nil, time.Second), services.startError)
	require.Equal(t, []string{"start", "services"}, calls)
}
