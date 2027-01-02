package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/c360studio/semteams/cmd/semteams/backup"
)

// retiredEnvSuffixes are the runtime keys SemTeams read under the SEMSTREAMS_
// prefix before v0.4.0 (#474). Each now reads under SEMTEAMS_ with the same
// suffix. Boot rejects a retired key that is still set rather than ignoring it:
// a dropped SEMSTREAMS_NATS_URLS would otherwise silently select the config's
// or the localhost broker. Other SEMSTREAMS_ keys are not ours and are ignored.
var retiredEnvSuffixes = []string{
	"CONFIG",
	"PERSONA_FRAGMENTS_PATH",
	"PERSONA_OVERLAY_PATH",
	"LOG_LEVEL",
	"LOG_FORMAT",
	"DEBUG",
	"DEBUG_PORT",
	"SHUTDOWN_TIMEOUT",
	"HEALTH_PORT",
	"NATS_URLS",
	"LOG_FULL_PAYLOAD",
}

// checkRetiredEnv returns an error naming every retired runtime key present in
// the process environment with its replacement. No retired key is ever read.
func checkRetiredEnv() error {
	var found []string
	for _, suffix := range retiredEnvSuffixes {
		if _, ok := os.LookupEnv("SEMSTREAMS_" + suffix); ok {
			found = append(found, fmt.Sprintf("SEMSTREAMS_%s (use SEMTEAMS_%s)", suffix, suffix))
		}
	}
	if len(found) == 0 {
		return nil
	}
	return fmt.Errorf("retired environment variables are set and are not read: %s", strings.Join(found, ", "))
}

// CLIConfig holds command-line configuration
type CLIConfig struct {
	ConfigPath           string
	PersonaFragmentsPath string
	PersonaOverlayPath   string
	LogLevel             string
	LogFormat            string
	Debug                bool
	DebugPort            int
	ShutdownTimeout      time.Duration
	HealthPort           int
	ShowVersion          bool
	ShowHelp             bool
	Validate             bool
}

func parseFlags() *CLIConfig {
	cfg := &CLIConfig{}

	// Define flags with environment variable fallback
	flag.StringVar(&cfg.ConfigPath, "config",
		getEnv("SEMTEAMS_CONFIG", "configs/example.json"),
		"Path to configuration file (env: SEMTEAMS_CONFIG)")

	flag.StringVar(&cfg.ConfigPath, "c",
		getEnv("SEMTEAMS_CONFIG", "configs/example.json"),
		"Path to configuration file (env: SEMTEAMS_CONFIG)")

	flag.StringVar(&cfg.PersonaFragmentsPath, "persona-fragments",
		getEnv("SEMTEAMS_PERSONA_FRAGMENTS_PATH", "configs/personas/fragments"),
		"Directory tree of per-role persona fragment files (env: SEMTEAMS_PERSONA_FRAGMENTS_PATH). Missing dir is a warning, not fatal.")

	flag.StringVar(&cfg.PersonaOverlayPath, "persona-overlay",
		getEnv("SEMTEAMS_PERSONA_OVERLAY_PATH", ""),
		"Optional second persona-fragments tree loaded AFTER the base tree; same-id fragments overwrite the base (LoadFromDirectory upsert semantics). Used to select a deployment-mode persona variant — e.g. the autonomous coordinator overlay (ADR-053 §4b clarification policy). Empty = base only (env: SEMTEAMS_PERSONA_OVERLAY_PATH).")

	flag.StringVar(&cfg.LogLevel, "log-level",
		getEnv("SEMTEAMS_LOG_LEVEL", "info"),
		"Log level: debug, info, warn, error (env: SEMTEAMS_LOG_LEVEL)")

	flag.StringVar(&cfg.LogFormat, "log-format",
		getEnv("SEMTEAMS_LOG_FORMAT", "json"),
		"Log format: json, text (env: SEMTEAMS_LOG_FORMAT)")

	flag.BoolVar(&cfg.Debug, "debug",
		getEnvBool("SEMTEAMS_DEBUG", false),
		"Enable debug mode (env: SEMTEAMS_DEBUG)")

	flag.IntVar(&cfg.DebugPort, "debug-port",
		getEnvInt("SEMTEAMS_DEBUG_PORT", 8083),
		"Debug server port, 0 to disable (env: SEMTEAMS_DEBUG_PORT)")

	flag.DurationVar(&cfg.ShutdownTimeout, "shutdown-timeout",
		getEnvDuration("SEMTEAMS_SHUTDOWN_TIMEOUT", 30*time.Second),
		"Graceful shutdown timeout (env: SEMTEAMS_SHUTDOWN_TIMEOUT)")

	flag.IntVar(&cfg.HealthPort, "health-port",
		getEnvInt("SEMTEAMS_HEALTH_PORT", 8080),
		"Health check port, 0 to disable (env: SEMTEAMS_HEALTH_PORT)")

	flag.BoolVar(&cfg.ShowVersion, "version", false, "Show version information")
	flag.BoolVar(&cfg.ShowVersion, "v", false, "Show version information")
	flag.BoolVar(&cfg.ShowHelp, "help", false, "Show help information")
	flag.BoolVar(&cfg.ShowHelp, "h", false, "Show help information")
	flag.BoolVar(&cfg.Validate, "validate", false, "Validate configuration and exit")

	// Custom usage
	flag.Usage = func() {
		printDetailedHelp()
	}

	flag.Parse()

	// Override log level if debug is set
	if cfg.Debug {
		cfg.LogLevel = "debug"
	}

	return cfg
}

func validateFlags(cfg *CLIConfig) error {
	// Skip validation for special flags
	if cfg.ShowVersion || cfg.ShowHelp {
		return nil
	}

	// Before configuration loads: a retired key must fail loudly (#474).
	if err := checkRetiredEnv(); err != nil {
		return err
	}

	// Validate config file exists
	if _, err := os.Stat(cfg.ConfigPath); err != nil {
		return fmt.Errorf("config file not found: %s", cfg.ConfigPath)
	}

	// Validate log level
	validLevels := []string{"debug", "info", "warn", "error"}
	if !contains(validLevels, cfg.LogLevel) {
		return fmt.Errorf("invalid log level: %s", cfg.LogLevel)
	}

	// Validate log format
	validFormats := []string{"json", "text"}
	if !contains(validFormats, cfg.LogFormat) {
		return fmt.Errorf("invalid log format: %s", cfg.LogFormat)
	}

	// Validate health port
	if cfg.HealthPort < 0 || cfg.HealthPort > 65535 {
		return fmt.Errorf("invalid health port: %d", cfg.HealthPort)
	}

	// Validate debug port
	if cfg.DebugPort < 0 || cfg.DebugPort > 65535 {
		return fmt.Errorf("invalid debug port: %d", cfg.DebugPort)
	}

	return nil
}

func printDetailedHelp() {
	_, _ = fmt.Fprintf(os.Stderr, `%s - Always-on program manager for a configurable portfolio

Usage: %s [options]
       %s backup|restore <dir>
       %s export <file>

%s
Options:
`, appName, os.Args[0], os.Args[0], os.Args[0], backup.Usage)
	flag.PrintDefaults()
	_, _ = fmt.Fprintf(os.Stderr, `
Examples:
  # Run with custom config
  %s --config=/path/to/config.json

  # Run with debug logging
  %s --log-level=debug --log-format=text

  # Run with environment variables
  export SEMTEAMS_CONFIG=/etc/semteams/config.json
  export SEMTEAMS_LOG_LEVEL=debug
  %s

  # Validate configuration only
  %s --validate

Version: %s
Commit: %s
Built: %s
`, os.Args[0], os.Args[0], os.Args[0], os.Args[0], version, commit, buildDate)
}

// Environment variable helper functions
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if parsed, err := strconv.ParseBool(value); err == nil {
			return parsed
		}
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			return parsed
		}
	}
	return defaultValue
}

func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if parsed, err := time.ParseDuration(value); err == nil {
			return parsed
		}
	}
	return defaultValue
}

// Utility function to check if slice contains string
func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}
