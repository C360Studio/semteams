package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/c360studio/semengine/component"
	"github.com/c360studio/semengine/model"
	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semengine/types"
	agenticdispatch "github.com/c360studio/semteams/internal/agentic/dispatch"
)

// Every public team token — live AND parked — must be a registered hint
// command: beta.159's dispatch rejects unknown slash messages, so a missing
// hint means "/research …" (or "/spec …") dead-ends with "Unknown command"
// instead of reaching the coordinator, which is what answers parked asks
// honestly. The bridge SEMANTICS of /implement-spec stay parked (ADR-058);
// only its hint routing is live.
//
// spec: openspec/specs/status-report-github-read/spec.md#Requirement: Status report execution via the research pack and `/status` operator command
func TestRegisterProductCommands_TeamHintsOnly(t *testing.T) {
	agenticdispatch.ClearGlobalCommands()
	t.Cleanup(agenticdispatch.ClearGlobalCommands)

	err := registerProductCommands(types.PlatformMeta{Org: "c360", Platform: "semteams"}, nil)
	if err != nil {
		t.Fatalf("registerProductCommands returned error: %v", err)
	}
	cmds := agenticdispatch.ListRegisteredCommands()
	want := []string{
		"status", "research", "optimize", "autoresearch",
		"spec", "create-change", "dev-via-test", "build", "dev", "implement-spec",
	}
	for _, name := range want {
		if _, ok := cmds[name]; !ok {
			t.Errorf("team-hint command %q not registered — beta.159 dispatch would reject /%s as Unknown command", name, name)
		}
	}
	if len(cmds) != len(want) {
		t.Errorf("expected exactly the %d team-hint commands, got %v", len(want), cmds)
	}
}

// productDispatch is the real dispatch component with the product commands
// loaded, behind its own HTTP handlers. Its NATS client is never connected.
func productDispatch(t *testing.T) http.Handler {
	t.Helper()
	agenticdispatch.ClearGlobalCommands()
	t.Cleanup(agenticdispatch.ClearGlobalCommands)
	if err := registerProductCommands(types.PlatformMeta{Org: "c360", Platform: "semteams"}, nil); err != nil {
		t.Fatalf("registerProductCommands: %v", err)
	}
	dispatch, err := agenticdispatch.NewComponent([]byte(`{}`), component.Dependencies{
		NATSClient: &natsclient.Client{}, ModelRegistry: &model.Registry{},
	})
	if err != nil {
		t.Fatalf("NewComponent: %v", err)
	}
	mux := http.NewServeMux()
	dispatch.(interface {
		RegisterHTTPHandlers(string, *http.ServeMux)
	}).RegisterHTTPHandlers("/", mux)
	return mux
}

// Dispatch drops a product command whose name a built-in already holds, with
// only a log line, so registering a hint does not prove that dispatch runs it.
// Every product command must appear in the component with our own help text.
//
// spec: openspec/specs/status-report-github-read/spec.md#Requirement: Status report execution via the research pack and `/status` operator command
func TestProductCommandsSurviveDispatchBuiltins(t *testing.T) {
	handler := productDispatch(t)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/commands", nil))
	var listed []struct{ Name, Help string }
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode /commands: %v\n%s", err, rec.Body)
	}
	help := make(map[string]string, len(listed))
	for _, command := range listed {
		help[command.Name] = command.Help
	}
	for name, executor := range agenticdispatch.ListRegisteredCommands() {
		if want := executor.Config().Help; help[name] != want {
			t.Errorf("/%s help = %q, want %q: a built-in took the name", name, help[name], want)
		}
	}
	for _, want := range []string{"research", "all configured projects", "/loop [loop_id]", "free"} {
		if !strings.Contains(help["status"], want) {
			t.Errorf("/status help = %q, want it to mention %q", help["status"], want)
		}
	}
}

// A team hint republishes to NATS, which the unconnected client refuses with a
// 503. The loop lookup and an unknown command both answer 200 without
// publishing, so the 503 is what shows the hint ran.
//
// spec: openspec/specs/status-report-github-read/spec.md#Requirement: Status report execution via the research pack and `/status` operator command
func TestStatusCommandReachesTheReportHint(t *testing.T) {
	handler := productDispatch(t)
	for content, want := range map[string]int{
		"/status":                          http.StatusServiceUnavailable,
		"/status semteams":                 http.StatusServiceUnavailable,
		"/status what changed\nthis week?": http.StatusServiceUnavailable,
		"/statuses":                        http.StatusOK, // Unknown command.
		"/loop semteams":                   http.StatusOK, // The loop lookup.
	} {
		body, err := json.Marshal(map[string]string{
			"content": content, "user_id": "u", "channel_type": "web", "channel_id": "c",
		})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/message", strings.NewReader(string(body))))
		if rec.Code != want {
			t.Errorf("%q answered %d, want %d: %s", content, rec.Code, want, rec.Body)
		}
	}
}

// The coordinator, not Go, routes a hint, so the hint that /status and the
// schedule send must be one its delegation rules teach, with the scope a
// selected work item gives it.
//
// spec: openspec/specs/status-report-github-read/spec.md#Requirement: Status report execution via the research pack and `/status` operator command
func TestCoordinatorIsTaughtTheStatusHint(t *testing.T) {
	var statusHint string
	for _, hint := range teamHints {
		if hint.name == "status" {
			statusHint = "@" + hint.team
		}
	}
	rule, err := os.ReadFile("../../configs/rules/research/10-scheduled-status-report.json")
	if err != nil {
		t.Fatal(err)
	}
	var scheduled struct {
		Actions []struct {
			Prompt string `json:"prompt"`
		} `json:"actions"`
	}
	if err := json.Unmarshal(rule, &scheduled); err != nil || len(scheduled.Actions) != 1 {
		t.Fatalf("scheduled rule: err=%v actions=%d, want 1", err, len(scheduled.Actions))
	}
	scheduledHint, _, _ := strings.Cut(scheduled.Actions[0].Prompt, " ")

	rules, err := os.ReadFile("../../configs/personas/fragments/coordinator/20-delegation-rules.md")
	if err != nil {
		t.Fatal(err)
	}
	_, hints, found := strings.Cut(string(rules), "Public team hints:")
	if !found {
		t.Fatal("the delegation rules have no list of public team hints")
	}
	for source, hint := range map[string]string{"/status": statusHint, "the schedule": scheduledHint} {
		var taught string
		for _, item := range strings.Split(hints, "\n- ") {
			if heading, _, _ := strings.Cut(item, " — "); strings.Contains(heading, "`"+hint+"`") {
				taught = item
			}
		}
		if taught == "" {
			t.Errorf("%s sends %q, which the delegation rules do not teach", source, hint)
			continue
		}
		for _, want := range []string{"`research`", "[Work item: ...]", "that item only"} {
			if !strings.Contains(taught, want) {
				t.Errorf("the %q hint does not say %q:\n%s", hint, want, taught)
			}
		}
	}
}
