package main

import (
	"flag"
	"io"
	"os"
	"strings"
	"testing"
)

// runWith calls run as if the program was started with args.
func runWith(t *testing.T, args ...string) error {
	t.Helper()
	commandLine, osArgs, usage := flag.CommandLine, os.Args, flag.Usage
	t.Cleanup(func() { flag.CommandLine, os.Args, flag.Usage = commandLine, osArgs, usage })
	flag.CommandLine = flag.NewFlagSet("semteams", flag.ContinueOnError)
	flag.CommandLine.SetOutput(io.Discard)
	os.Args = append([]string{"semteams"}, args...)
	return run()
}

// spec: backup-and-export / A backup starts only from a SemTeams server
func TestOperatorCommandsRunInsteadOfAStart(t *testing.T) {
	t.Setenv("SEMTEAMS_NATS_URLS", "")
	// A start would fail on this file first.
	t.Setenv("SEMTEAMS_CONFIG", "/nonexistent/config.json")
	for _, command := range []string{"backup", "restore", "export"} {
		if err := runWith(t, command, t.TempDir()+"/x"); err == nil || !strings.Contains(err.Error(), "SEMTEAMS_NATS_URLS is not set") {
			t.Errorf("%s: got %v, want an error that names SEMTEAMS_NATS_URLS", command, err)
		}
		for _, args := range [][]string{{command}, {command, "a", "b"}, {command, "-x"}} {
			if err := runWith(t, args...); err == nil || !strings.Contains(err.Error(), "one path") {
				t.Errorf("%v: got %v, want an error about the path", args, err)
			}
		}
	}
	if err := runWith(t); err == nil || !strings.Contains(err.Error(), "/nonexistent/config.json") {
		t.Errorf("no command: got %v, want the start to fail on its configuration file", err)
	}
	if err := runWith(t, "--version"); err != nil {
		t.Errorf("--version: %v", err)
	}
}

// spec: backup-and-export / A backup starts only from a SemTeams server
func TestHelpSaysToStopSemTeamsBeforeABackup(t *testing.T) {
	stderr := os.Stderr
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = write
	err = runWith(t, "--help")
	os.Stderr = stderr
	_ = write.Close()
	if err != nil {
		t.Fatal(err)
	}
	help, err := io.ReadAll(read)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"backup <dir>", "restore <dir>", "export <file>", "Stop SemTeams first", "cannot prove that SemTeams is stopped"} {
		if !strings.Contains(string(help), want) {
			t.Errorf("--help does not say %q", want)
		}
	}
}
