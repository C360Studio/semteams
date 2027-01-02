//go:build integration

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

// caddyLogCheck runs ui/scripts/check-caddy-logs.sh, which starts a real Caddy
// with the file and reads all it prints.
func caddyLogCheck(t *testing.T, caddyfile string) (int, string) {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "../../ui/scripts/check-caddy-logs.sh", caddyfile).CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("run the check: %v", err)
	}
	if exit != nil {
		return exit.ExitCode(), string(out)
	}
	return 0, string(out)
}

// spec: sign-in / Sign-in trusts only a verified reply to this browser
func TestCaddyPrintsNoSignInValue(t *testing.T) {
	// Each part of the filter, and what stands for it when it is removed.
	parts := map[string]*regexp.Regexp{
		"code":     regexp.MustCompile(`(?m)^\s*delete code\n`),
		"state":    regexp.MustCompile(`(?m)^\s*delete state\n`),
		"referrer": regexp.MustCompile(`(?m)^\s*request>headers>Referer delete\n`),
		"redirect": regexp.MustCompile(`(?m)^\s*resp_headers>Location delete\n`),
	}
	for _, name := range []string{"Caddyfile", "Caddyfile.dev", "Caddyfile.e2e"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join("../../ui", name)
			status, out := caddyLogCheck(t, path)
			require.Zero(t, status, out)

			config, err := os.ReadFile(path)
			require.NoError(t, err)
			for part, line := range parts {
				without := line.ReplaceAll(config, nil)
				require.NotEqual(t, string(config), string(without), part)
				changed := filepath.Join(t.TempDir(), "Caddyfile")
				require.NoError(t, os.WriteFile(changed, without, 0o644))
				status, out := caddyLogCheck(t, changed)
				require.Equal(t, 1, status, "without the %s filter the check must fail: %s", part, out)
				require.Contains(t, out, "a sign-in value is in the log")
			}
		})
	}
}
