package contract

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/c360studio/semteams/internal/agentic"
)

// smokeResponderMaxLimit is the responder's refusal bound
// (internal/agentic/loop/trajectory_reader.go:23,125-128).
const smokeResponderMaxLimit = 256

func smokeFact(kind agentic.TrajectoryKind, tool string, status agentic.TrajectoryStatus) agentic.TrajectoryFactV1 {
	return agentic.TrajectoryFactV1{SchemaVersion: "v1", Kind: kind, ToolPreview: tool, Status: status}
}

func smokePage(loopID, next string, facts ...agentic.TrajectoryFactV1) agentic.TrajectoryPage {
	return agentic.TrajectoryPage{
		SchemaVersion: "v1", LoopID: loopID, Coverage: "observed", Facts: facts, NextCursor: next,
	}
}

// smokeGateway answers GET /trajectory-gateway/trajectories/{loopId} from
// pages keyed "<loopId>?<cursor>"; an absent key is the gateway's 400.
func smokeGateway(t *testing.T, pages map[string]agentic.TrajectoryPage) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		loopID, routed := strings.CutPrefix(r.URL.Path, "/trajectory-gateway/trajectories/")
		if r.Method != http.MethodGet || !routed {
			http.NotFound(w, r)
			return
		}
		limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
		page, found := pages[loopID+"?"+r.URL.Query().Get("cursor")]
		if err != nil || limit > smokeResponderMaxLimit || !found {
			http.Error(w, `{"error":"refused","class":"invalid"}`, http.StatusBadRequest)
			return
		}
		if err := json.NewEncoder(w).Encode(page); err != nil {
			t.Errorf("encode page: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func runSmokeScript(t *testing.T, repoRoot string, args ...string) (stdout, stderr string) {
	t.Helper()
	script := filepath.Join(repoRoot, "ui", "scripts", "smoke-trajectories.sh")
	cmd := exec.CommandContext(t.Context(), "bash", append([]string{script}, args...)...)
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("smoke-trajectories.sh %v: %v\n%s", args, err, errOut.String())
	}
	return strings.TrimSpace(out.String()), errOut.String()
}

// spec: openspec/specs/runtime-composition/spec.md#Requirement: Product-served trajectory route
func TestSmokeTrajectoryEvidence(t *testing.T) {
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatalf("findRepoRoot: %v", err)
	}
	search := smokeFact(agentic.TrajectoryKindToolCompleted, "web_search", agentic.TrajectoryStatusCompleted)
	decide := smokeFact(agentic.TrajectoryKindToolCompleted, "decide", agentic.TrajectoryStatusCompleted)
	hung := smokeFact(agentic.TrajectoryKindToolRequested, "bash", agentic.TrajectoryStatusRequested)
	ended := smokeFact(agentic.TrajectoryKindLoopTerminal, "", agentic.TrajectoryStatusCompleted)
	server := smokeGateway(t, map[string]agentic.TrajectoryPage{
		"paged?":      smokePage("paged", "next1", search),
		"paged?next1": smokePage("paged", "", decide, ended),
		"broken?":     smokePage("broken", "lost", search),
		"hung?":       smokePage("hung", "", search, hung),
		"toolless?":   smokePage("toolless", "", ended),
	})

	cases := []struct {
		loopID, terminal string
		pages            int
		warns            bool
	}{
		{"unknown", "(no trajectory)", 0, true},
		{"paged", "decide(status=completed, args unavailable)", 2, false},
		{"broken", "web_search(status=completed, args unavailable) [partial trajectory]", 1, true},
		{"hung", "bash(status=requested, args unavailable)", 1, false},
		{"toolless", "(no tool calls)", 1, false},
	}
	outDir := t.TempDir()
	loops := make([]map[string]string, 0, len(cases))
	for _, tc := range cases {
		loops = append(loops, map[string]string{"loop_id": tc.loopID})
	}
	raw, err := json.Marshal(loops)
	if err != nil {
		t.Fatalf("marshal loops: %v", err)
	}
	if err := os.WriteFile(filepath.Join(outDir, "loops.json"), raw, 0o600); err != nil {
		t.Fatalf("write loops.json: %v", err)
	}

	_, warnings := runSmokeScript(t, repoRoot, "capture", server.URL, outDir)

	for _, tc := range cases {
		t.Run(tc.loopID, func(t *testing.T) {
			file := filepath.Join(outDir, "trajectory-"+tc.loopID+".json")
			if terminal, _ := runSmokeScript(t, repoRoot, "terminal", file); terminal != tc.terminal {
				t.Errorf("terminal = %q, want %q", terminal, tc.terminal)
			}
			if got := strings.Contains(warnings, "trajectory fetch failed for "+tc.loopID); got != tc.warns {
				t.Errorf("warned = %v, want %v (stderr %q)", got, tc.warns, warnings)
			}
			captured, err := os.ReadFile(file)
			if err != nil && !(tc.pages == 0 && os.IsNotExist(err)) {
				t.Fatalf("read capture: %v", err)
			}
			if got := strings.Count(string(captured), `"schema_version":"v1","loop_id"`); got != tc.pages {
				t.Errorf("captured %d pages, want %d", got, tc.pages)
			}
		})
	}

	// Files saved by earlier captures; wedge-report can be rerun over them.
	for name, saved := range map[string]struct{ content, terminal string }{
		"steps with action": {
			`{"loop_id":"a","steps":[{"step_type":"tool_call","tool_name":"bash"},` +
				`{"step_type":"tool_call","tool_name":"decide","tool_arguments":{"action":"ask_user"}},{"step_type":"model_call"}]}`,
			"decide(action=ask_user)",
		},
		"steps without action": {
			`{"steps":[{"step_type":"tool_call","tool_name":"bash","tool_arguments":{"command":"ls"}}]}`, "bash",
		},
		"steps without tool call": {`{"steps":[{"step_type":"model_call"}]}`, "(no tool calls)"},
		"null steps":              {`{"steps":null}`, "(no tool calls)"},
		"graphql page": {
			`{"data":{"trajectory":{"facts":[{"kind":"tool.completed","tool_preview":"decide","status":"completed"}],"next_cursor":"more"}}}`,
			"decide(status=completed, args unavailable) [partial trajectory]",
		},
		"graphql refusal": {`{"errors":[{"message":"unknown field"}]}`, "(no trajectory)"},
		"empty":           {"", "(no trajectory)"},
	} {
		t.Run("saved "+name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "trajectory.json")
			if err := os.WriteFile(file, []byte(saved.content), 0o600); err != nil {
				t.Fatalf("write saved trajectory: %v", err)
			}
			if terminal, _ := runSmokeScript(t, repoRoot, "terminal", file); terminal != saved.terminal {
				t.Errorf("terminal = %q, want %q", terminal, saved.terminal)
			}
		})
	}

	// A real saved run: its checked-in report was written by the old filter.
	t.Run("saved run replay", func(t *testing.T) {
		evidence := filepath.Join(repoRoot, "docs", "sponsor-packages", "dev-via-test-mavlink-decode-2026-06-04", "evidence")
		report, err := os.ReadFile(filepath.Join(evidence, "wedge-report.txt"))
		if err != nil {
			t.Fatalf("read saved report: %v", err)
		}
		replayed := 0
		for line := range strings.Lines(string(report)) {
			row, want, found := strings.Cut(strings.TrimSpace(line), "terminal=")
			if !found {
				continue
			}
			files, err := filepath.Glob(filepath.Join(evidence, "trajectory-"+strings.Fields(row)[0]+"*.json"))
			if err != nil || len(files) != 1 {
				t.Fatalf("files for %q = %v, %v, want one", row, files, err)
			}
			if terminal, _ := runSmokeScript(t, repoRoot, "terminal", files[0]); terminal != want {
				t.Errorf("%s: terminal = %q, want %q", filepath.Base(files[0]), terminal, want)
			}
			replayed++
		}
		if replayed != 9 {
			t.Errorf("replayed %d loops, want 9", replayed)
		}
	})
}

func smokeTaskfileUsesScript(taskfile string) bool {
	return strings.Contains(taskfile, `bash scripts/smoke-trajectories.sh capture "http://localhost:${PORT}" "${OUT_DIR}"`) &&
		strings.Contains(taskfile, `TERMINAL=$(bash scripts/smoke-trajectories.sh terminal "$TRAJ")`) &&
		!strings.Contains(taskfile, "/graphql")
}

// spec: openspec/specs/runtime-composition/spec.md#Requirement: Product-served trajectory route
func TestSmokeTaskfileUsesTrajectoryScript(t *testing.T) {
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatalf("findRepoRoot: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(repoRoot, "ui", "Taskfile.yml"))
	if err != nil {
		t.Fatalf("read ui/Taskfile.yml: %v", err)
	}
	if !smokeTaskfileUsesScript(string(raw)) {
		t.Fatal("ui/Taskfile.yml smoke capture and wedge-report must read trajectories through smoke-trajectories.sh, not /graphql")
	}
	for _, call := range []string{"smoke-trajectories.sh capture", "smoke-trajectories.sh terminal"} {
		if smokeTaskfileUsesScript(strings.ReplaceAll(string(raw), call, "removed")) {
			t.Errorf("check accepts a Taskfile without %q", call)
		}
	}
	if smokeTaskfileUsesScript(string(raw) + "\n/graphql") {
		t.Error("check accepts a Taskfile that queries /graphql")
	}
}
