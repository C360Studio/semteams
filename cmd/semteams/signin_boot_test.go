package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// spec: sign-in / Sign-in is set up or switched off on purpose
func TestCheckSignIn(t *testing.T) {
	t.Setenv("SEMTEAMS_OIDC_CLIENT_SECRET", "")
	t.Setenv("SEMTEAMS_SIGN_IN", "")
	require.ErrorContains(t, checkSignIn(false), "SEMTEAMS_SIGN_IN")
	require.NoError(t, checkSignIn(true), "--validate checks a config file without a deployment's settings")

	bad := filepath.Join(t.TempDir(), "signin.json")
	require.NoError(t, os.WriteFile(bad, []byte(`{"people":1}`), 0o600))
	t.Setenv("SEMTEAMS_SIGN_IN", bad)
	require.ErrorContains(t, checkSignIn(true), "signin.json", "--validate checks the sign-in file when it is set")

	t.Setenv("SEMTEAMS_SIGN_IN", "off")
	require.NoError(t, checkSignIn(false))
}
