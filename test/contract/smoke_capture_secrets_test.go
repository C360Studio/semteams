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

// smokeDockerStub answers the docker calls the capture makes, per $DOCKER_CASE.
// Its inspect output has the shape of the real one: state beside Config.Env.
const smokeDockerStub = `#!/bin/sh
case "$1:$DOCKER_CASE" in
  ps:missing) ;;
  ps:listing-fails) exit 1 ;;
  ps:*) printf '%s\n' semteams-ui-agentic-backend semteams-ui-agentic-sandbox ;;
  logs:*) echo '{"level":"INFO","msg":"ready"}' ;;
  inspect:inspect-fails) echo '[]'; exit 1 ;;
  inspect:*)
    cat <<JSON
[{"Name":"/$2","RestartCount":2,
  "State":{"Status":"exited","OOMKilled":true,"ExitCode":137,"Pid":0},
  "Config":{"Env":["GEMINI_API_KEY=$GEMINI_API_KEY","ANTHROPIC_API_KEY=$ANTHROPIC_API_KEY","BRAVE_SEARCH_API_KEY=$BRAVE_SEARCH_API_KEY"]}}]
JSON
    ;;
  compose:*) echo 'NAME STATUS' ;;
esac
`

var smokeDummyKeys = map[string]string{
	"GEMINI_API_KEY":       "dummy-gemini-523",
	"ANTHROPIC_API_KEY":    "dummy-anthropic-523",
	"BRAVE_SEARCH_API_KEY": "dummy-brave-523",
}

// Runs the real capture task from ui/Taskfile.yml. Only docker and the stack's
// HTTP endpoints are stand-ins, because no gate runs the paid smokes.
//
// Every case reuses a run ID: its folder is open to others and still holds
// unfiltered inspect files. The run ID ends in " notes", and the working
// directory holds an unrelated notes folder, so an unquoted path reaches it.
//
// spec: openspec/specs/agentic-sdd/spec.md#Requirement: Real LLM And Playwright Validation
func TestSmokeCaptureKeepsSecretsPrivate(t *testing.T) {
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatalf("findRepoRoot: %v", err)
	}
	state := map[string]any{
		"RestartCount": 2.0,
		"State":        map[string]any{"Status": "exited", "OOMKilled": true, "ExitCode": 137.0},
	}
	// wantState is the saved container state; nil means no state was available.
	for dockerCase, wantState := range map[string]map[string]any{
		"present": state, "missing": nil, "listing-fails": nil, "inspect-fails": nil,
	} {
		t.Run(dockerCase, func(t *testing.T) {
			outDir, work := runSmokeCapture(t, filepath.Join(repoRoot, "ui"), dockerCase)

			seen := checkSmokeEvidencePrivate(t, outDir)
			// Written before, during and after the loops-reachable gate, so the
			// walk above covered the whole capture.
			for _, name := range []string{"watcher-events.log", "backend.log", "compose-ps.txt", "messages.json", "wedge-report.txt"} {
				if !seen[name] {
					t.Errorf("capture did not write %s", name)
				}
			}
			for _, name := range []string{"backend.inspect.json", "sandbox.inspect.json"} {
				var got map[string]any
				raw, err := os.ReadFile(filepath.Join(outDir, name))
				if err != nil && !os.IsNotExist(err) {
					t.Errorf("read container state: %v", err)
				}
				if len(raw) > 0 {
					if err := json.Unmarshal(raw, &got); err != nil {
						t.Errorf("%s: %v", name, err)
					}
				}
				if !reflect.DeepEqual(got, wantState) {
					t.Errorf("%s = %v, want %v", name, got, wantState)
				}
			}

			for path, want := range map[string]fs.FileMode{"notes": 0o755, "notes/example.txt": 0o644} {
				if info, err := os.Stat(filepath.Join(work, path)); err != nil {
					t.Errorf("stat bystander: %v", err)
				} else if info.Mode().Perm() != want {
					t.Errorf("unrelated %s has mode %v, want %v unchanged", path, info.Mode().Perm(), want)
				}
			}
		})
	}
}

// runSmokeCapture runs the capture under umask 022 in an isolated working
// directory and returns the evidence folder and that directory.
func runSmokeCapture(t *testing.T, uiDir, dockerCase string) (outDir, work string) {
	t.Helper()
	// The task writes to /tmp/<RUN_ID>.
	outDir, err := os.MkdirTemp("/tmp", "smoke-capture-test-* notes")
	if err != nil {
		t.Fatalf("create capture folder: %v", err)
	}
	watcherLog := outDir + "-events.log"
	t.Cleanup(func() {
		_ = os.RemoveAll(outDir)
		_ = os.Remove(watcherLog)
		_ = os.Remove(strings.TrimSuffix(outDir, " notes")) // left by an unquoted mkdir
	})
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

	work = t.TempDir()
	if err := os.Mkdir(filepath.Join(work, "notes"), 0o755); err != nil {
		t.Fatalf("create bystander folder: %v", err)
	}
	if err := os.Symlink(filepath.Join(uiDir, "scripts"), filepath.Join(work, "scripts")); err != nil {
		t.Fatalf("link ui scripts: %v", err)
	}
	stale := fmt.Sprintf(`[{"Config":{"Env":["GEMINI_API_KEY=%s"]}}]`, smokeDummyKeys["GEMINI_API_KEY"])
	// The capture task is internal, so it needs a caller.
	caller := filepath.Join(work, "Taskfile.yml")
	callerText := fmt.Sprintf(`version: "3"
includes:
  ui: {taskfile: %q, dir: %q}
tasks:
  capture:
    cmds:
      - task: ui:test:e2e:agentic:smoke7:capture
        vars: {RUN_ID: %q}
`, filepath.Join(uiDir, "Taskfile.yml"), work, filepath.Base(outDir))
	for _, file := range []struct {
		path, content string
		mode          fs.FileMode
	}{
		{filepath.Join(outDir, "backend.inspect.json"), stale, 0o644},
		{filepath.Join(outDir, "sandbox.inspect.json"), stale, 0o644},
		{watcherLog, "watcher start\n", 0o644},
		{filepath.Join(work, "notes", "example.txt"), "unrelated\n", 0o644},
		{filepath.Join(work, "docker"), smokeDockerStub, 0o755},
		{caller, callerText, 0o644},
	} {
		if err := os.WriteFile(file.path, []byte(file.content), file.mode); err != nil {
			t.Fatalf("write fixture: %v", err)
		}
	}
	if err := os.Chmod(outDir, 0o755); err != nil {
		t.Fatalf("open capture folder: %v", err)
	}

	cmd := exec.CommandContext(t.Context(), "sh", "-c", `umask 022 && exec task --taskfile "$1" capture`, "sh", caller)
	cmd.Env = append(os.Environ(),
		"DOCKER_CASE="+dockerCase,
		"PATH="+work+string(os.PathListSeparator)+os.Getenv("PATH"),
		"E2E_AGENTIC_UI_PORT="+stack.URL[strings.LastIndex(stack.URL, ":")+1:])
	for name, value := range smokeDummyKeys {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("capture task: %v\n%s", err, output)
	}
	return outDir, work
}

// checkSmokeEvidencePrivate reports any entry open to group or others and any
// file holding a key, and returns the names of the files it read.
func checkSmokeEvidencePrivate(t *testing.T, outDir string) map[string]bool {
	t.Helper()
	seen := map[string]bool{}
	err := filepath.WalkDir(outDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode().Perm()&0o077 != 0 {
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
		for name, value := range smokeDummyKeys {
			if strings.Contains(string(content), value) {
				t.Errorf("%s contains the value of %s", path, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk capture folder: %v", err)
	}
	return seen
}
