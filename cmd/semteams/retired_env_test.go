package main

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// validConfig returns a config path that exists, so validateFlags reaches its
// later checks and any error comes from the retired-key check, not the file.
func validConfig(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(p, []byte("{}"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return p
}

// clearRetiredEnv unsets every retired runtime key for the test and restores
// it afterwards, so an ambient value cannot leak in (empty still counts as set).
func clearRetiredEnv(t *testing.T) {
	t.Helper()
	for _, suffix := range retiredEnvSuffixes {
		key := "SEMSTREAMS_" + suffix
		t.Setenv(key, "") // registers restore of the original value
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("unset %s: %v", key, err)
		}
	}
}

func validCLI(t *testing.T) *CLIConfig {
	t.Helper()
	return &CLIConfig{ConfigPath: validConfig(t), LogLevel: "info", LogFormat: "json"}
}

// spec: openspec/changes/semteams-operator-names/specs/runtime-composition/spec.md#Requirement: Operator-facing names carry the SemTeams identity
func TestValidateFlagsRejectsStaleNATSURLsWithValidConfig(t *testing.T) {
	t.Setenv("SEMSTREAMS_NATS_URLS", "nats://old-broker:4222")

	err := validateFlags(validCLI(t))
	if err == nil {
		t.Fatal("validateFlags accepted a set SEMSTREAMS_NATS_URLS; boot would silently use another broker")
	}
	for _, want := range []string{"SEMSTREAMS_NATS_URLS", "SEMTEAMS_NATS_URLS"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not name %s", err, want)
		}
	}
}

// spec: openspec/changes/semteams-operator-names/specs/runtime-composition/spec.md#Requirement: Operator-facing names carry the SemTeams identity
func TestValidateFlagsNamesEveryRetiredKeySet(t *testing.T) {
	// Independent oracle: the eleven keys SemTeams read before #474, written out.
	retired := []string{
		"CONFIG", "PERSONA_FRAGMENTS_PATH", "PERSONA_OVERLAY_PATH", "LOG_LEVEL", "LOG_FORMAT",
		"DEBUG", "DEBUG_PORT", "SHUTDOWN_TIMEOUT", "HEALTH_PORT", "NATS_URLS", "LOG_FULL_PAYLOAD",
	}
	for _, suffix := range retired {
		t.Run(suffix, func(t *testing.T) {
			t.Setenv("SEMSTREAMS_"+suffix, "") // present, even empty, is rejected
			err := validateFlags(validCLI(t))
			if err == nil || !strings.Contains(err.Error(), "SEMSTREAMS_"+suffix+" (use SEMTEAMS_"+suffix+")") {
				t.Fatalf("SEMSTREAMS_%s: got %v", suffix, err)
			}
		})
	}
}

// spec: openspec/changes/semteams-operator-names/specs/runtime-composition/spec.md#Requirement: Operator-facing names carry the SemTeams identity
func TestValidateFlagsIgnoresUnrelatedSemstreamsKey(t *testing.T) {
	clearRetiredEnv(t)
	t.Setenv("SEMSTREAMS_ROOT", "/somewhere") // contract-test key, never a runtime key
	if err := validateFlags(validCLI(t)); err != nil {
		t.Fatalf("validateFlags rejected an unrelated key: %v", err)
	}
}

// spec: openspec/changes/semteams-operator-names/specs/runtime-composition/spec.md#Requirement: Operator-facing names carry the SemTeams identity
func TestValidateFlagsPreservesHelpAndVersionWithRetiredKey(t *testing.T) {
	t.Setenv("SEMSTREAMS_CONFIG", "/etc/semstreams/config.json")
	for _, cfg := range []*CLIConfig{{ShowHelp: true}, {ShowVersion: true}} {
		if err := validateFlags(cfg); err != nil {
			t.Fatalf("help/version blocked by a retired key: %v", err)
		}
	}
}

// spec: openspec/changes/semteams-operator-names/specs/runtime-composition/spec.md#Requirement: Operator-facing names carry the SemTeams identity
func TestParseFlagsReadsSemTeamsEnv(t *testing.T) {
	origCommandLine, origArgs, origUsage := flag.CommandLine, os.Args, flag.Usage
	t.Cleanup(func() { flag.CommandLine, os.Args, flag.Usage = origCommandLine, origArgs, origUsage })
	flag.CommandLine = flag.NewFlagSet("semteams", flag.ContinueOnError)
	os.Args = []string{"semteams"}
	t.Setenv("SEMTEAMS_LOG_LEVEL", "warn")
	t.Setenv("SEMTEAMS_HEALTH_PORT", "9191")
	t.Setenv("SEMTEAMS_DEBUG", "false") // debug overrides the log level; keep an ambient opt-in out

	cfg := parseFlags()
	if cfg.LogLevel != "warn" || cfg.HealthPort != 9191 {
		t.Fatalf("SEMTEAMS_ env not read: log level %q, health port %d", cfg.LogLevel, cfg.HealthPort)
	}
}
