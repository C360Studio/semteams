package contract

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// smokeDockerStub answers the docker calls the capture makes. Its inspect
// output has the shape of the real one: state beside Config.Env.
const smokeDockerStub = `#!/bin/sh
case "$1" in
  ps) printf '%s\n' semteams-ui-agentic-backend semteams-ui-agentic-sandbox ;;
  logs) echo '{"level":"INFO","msg":"ready"}' ;;
  inspect)
    cat <<JSON
[{"Name":"/$2","RestartCount":2,
  "State":{"Status":"exited","OOMKilled":true,"ExitCode":137,"Pid":0},
  "Config":{"Env":["GEMINI_API_KEY=$GEMINI_API_KEY","ANTHROPIC_API_KEY=$ANTHROPIC_API_KEY","BRAVE_SEARCH_API_KEY=$BRAVE_SEARCH_API_KEY"]}}]
JSON
    ;;
  compose) echo 'NAME STATUS' ;;
esac
`

// Runs the real capture task from ui/Taskfile.yml. Only docker and the stack's
// HTTP endpoints are stand-ins, because no gate runs the paid smokes.
//
// spec: openspec/specs/agentic-sdd/spec.md#Requirement: Real LLM And Playwright Validation
func TestSmokeCaptureKeepsSecretsPrivate(t *testing.T) {
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatalf("findRepoRoot: %v", err)
	}
	// The task writes to /tmp/<RUN_ID>. Starting from an existing open folder
	// holding an open file covers a reused RUN_ID.
	outDir, err := os.MkdirTemp("/tmp", "smoke-capture-test-")
	if err != nil {
		t.Fatalf("create capture folder: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(outDir) })
	if err := os.Chmod(outDir, 0o755); err != nil {
		t.Fatalf("open capture folder: %v", err)
	}
	stack := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Evidence is already on disk here: the folder must be closed by now.
		if info, err := os.Stat(outDir); err != nil {
			t.Errorf("stat capture folder: %v", err)
		} else if info.Mode().Perm() != 0o700 {
			t.Errorf("capture folder has mode %v while capturing, want 0700", info.Mode().Perm())
		}
		fmt.Fprint(w, "[]")
	}))
	t.Cleanup(stack.Close)
	watcherLog := outDir + "-events.log"
	t.Cleanup(func() { _ = os.Remove(watcherLog) })
	if err := os.WriteFile(watcherLog, []byte("watcher start\n"), 0o644); err != nil {
		t.Fatalf("write watcher log: %v", err)
	}

	work := t.TempDir()
	stub := filepath.Join(work, "docker")
	if err := os.WriteFile(stub, []byte(smokeDockerStub), 0o755); err != nil {
		t.Fatalf("write docker stub: %v", err)
	}
	// The capture task is internal, so it needs a caller.
	caller := filepath.Join(work, "Taskfile.yml")
	if err := os.WriteFile(caller, []byte(fmt.Sprintf(`version: "3"
includes:
  ui:
    taskfile: %[1]s/Taskfile.yml
    dir: %[1]s
tasks:
  capture:
    cmds:
      - task: ui:test:e2e:agentic:smoke7:capture
        vars: {RUN_ID: %[2]s}
`, filepath.Join(repoRoot, "ui"), filepath.Base(outDir))), 0o600); err != nil {
		t.Fatalf("write caller Taskfile: %v", err)
	}

	keys := map[string]string{
		"GEMINI_API_KEY":       "dummy-gemini-523",
		"ANTHROPIC_API_KEY":    "dummy-anthropic-523",
		"BRAVE_SEARCH_API_KEY": "dummy-brave-523",
	}
	cmd := exec.CommandContext(t.Context(), "sh", "-c", `umask 022 && exec task --taskfile "$1" capture`, "sh", caller)
	cmd.Env = append(os.Environ(),
		"PATH="+work+string(os.PathListSeparator)+os.Getenv("PATH"),
		"E2E_AGENTIC_UI_PORT="+stack.URL[strings.LastIndex(stack.URL, ":")+1:])
	for name, value := range keys {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("capture task: %v\n%s", err, output)
	}

	seen := map[string]bool{}
	err = filepath.WalkDir(outDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if open := info.Mode().Perm() & 0o077; open != 0 {
			t.Errorf("%s has mode %v, want no access for group or others", path, info.Mode())
		}
		if entry.IsDir() {
			return nil
		}
		seen[entry.Name()] = true
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for name, value := range keys {
			if strings.Contains(string(content), value) {
				t.Errorf("%s contains the value of %s", path, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk capture folder: %v", err)
	}
	// Written before, during and after the loops-reachable gate, so the walk
	// above covered the whole capture.
	for _, name := range []string{"watcher-events.log", "backend.log", "compose-ps.txt", "messages.json", "wedge-report.txt"} {
		if !seen[name] {
			t.Errorf("capture did not write %s", name)
		}
	}

	want := map[string]any{
		"RestartCount": 2.0,
		"State":        map[string]any{"Status": "exited", "OOMKilled": true, "ExitCode": 137.0},
	}
	for _, name := range []string{"backend.inspect.json", "sandbox.inspect.json"} {
		raw, err := os.ReadFile(filepath.Join(outDir, name))
		if err != nil {
			t.Errorf("read container state: %v", err)
			continue
		}
		var got map[string]any
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Errorf("%s: %v", name, err)
		} else if !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
}
