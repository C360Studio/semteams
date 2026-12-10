package chainpause

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/internal/agentic"
)

// recordingPublisher records Append calls for assertion.
type recordingPublisher struct {
	mu      sync.Mutex
	triples []message.Triple
	err     error // if non-nil, returned on every call
}

func (r *recordingPublisher) Append(_ context.Context, triples []message.Triple) error {
	if r.err != nil {
		return r.err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.triples = append(r.triples, triples...)
	return nil
}

func (r *recordingPublisher) byPredicate(pred string) (message.Triple, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, t := range r.triples {
		if t.Predicate == pred {
			return t, true
		}
	}
	return message.Triple{}, false
}

func testPlatform() types.PlatformMeta {
	return types.PlatformMeta{Org: "c360", Platform: "test"}
}

// testChainEntityID returns the canonical 6-part chain entity ID a test
// fixture expects under testPlatform(). Saves the boilerplate at every
// assertion site.
func testChainEntityID(chainRoot string) string {
	return agentic.ChainExecutionEntityID(testPlatform().Org, testPlatform().Platform, chainRoot)
}

func TestPauser_HandleFailed_ManagedRoleWritesTriplesD5(t *testing.T) {
	pub := &recordingPublisher{}
	p := NewPauser(pub)

	ev := &agentic.LoopFailedEvent{
		LoopID:      "abc123",
		TaskID:      "task-1",
		Outcome:     agentic.OutcomeFailed,
		Role:        "reviewer-research",
		RunEntityID: testChainEntityID("abc123"),
		Error:       "Anthropic API: overloaded",
	}

	result, err := p.HandleFailed(context.Background(), ev)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.FailedLoopID != "abc123" {
		t.Errorf("FailedLoopID: got %q, want %q", result.FailedLoopID, "abc123")
	}
	if result.Cause != "api_overloaded" {
		t.Errorf("Cause: got %q, want api_overloaded", result.Cause)
	}
	if result.Classification != "anthropic_overloaded_529" {
		t.Errorf("Classification: got %q, want anthropic_overloaded_529", result.Classification)
	}

	// Verify each §D5 predicate is written.
	predicates := []string{
		"chain.paused.cause",
		"chain.paused.classification",
		"chain.paused.role",
		"chain.paused.original-model",
		"chain.paused.error-shape",
		"chain.paused.prior-attempts",
		"chain.paused.failed-loop-id",
		"chain.paused.spawn-loop-id",
		"chain.paused.observed-at",
	}
	for _, pred := range predicates {
		if _, ok := pub.byPredicate(pred); !ok {
			t.Errorf("expected triple with predicate %q to be written", pred)
		}
	}

	// Source must be chainpause (identifies the writer for audit trail).
	if t2, ok := pub.byPredicate("chain.paused.cause"); ok {
		if t2.Source != "chainpause" {
			t.Errorf("Source: got %q, want chainpause", t2.Source)
		}
	}
}

func TestPauser_HandleFailed_UnmanagedRoleSkipped(t *testing.T) {
	pub := &recordingPublisher{}
	p := NewPauser(pub)

	ev := &agentic.LoopFailedEvent{
		LoopID:  "xyz",
		TaskID:  "task-2",
		Outcome: agentic.OutcomeFailed,
		Role:    "general", // not a managed arc role
		Error:   "some error",
	}

	result, err := p.HandleFailed(context.Background(), ev)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.FailedLoopID != "" {
		t.Errorf("expected empty result for unmanaged role, got %+v", result)
	}
	if len(pub.triples) != 0 {
		t.Errorf("expected no triples for unmanaged role, got %d", len(pub.triples))
	}
}

var classifyTests = []struct {
	name         string
	errStr       string
	wantCause    string
	wantClassify string
}{
	{
		name:         "anthropic overloaded",
		errStr:       "Anthropic API returned 529 Overloaded",
		wantCause:    "api_overloaded",
		wantClassify: "anthropic_overloaded_529",
	},
	{
		name:         "timeout",
		errStr:       "context deadline exceeded",
		wantCause:    "api_timeout",
		wantClassify: "llm_call_timeout",
	},
	{
		name:         "timeout variant",
		errStr:       "request timeout after 180s",
		wantCause:    "api_timeout",
		wantClassify: "llm_call_timeout",
	},
	{
		name:         "persona load failure",
		errStr:       "persona load failed: bucket not found",
		wantCause:    "config_load_failure",
		wantClassify: "persona_load_error",
	},
	{
		name:         "config load failure",
		errStr:       "invalid config: missing required field",
		wantCause:    "config_load_failure",
		wantClassify: "config_load_error",
	},
	{
		name:         "executor panic",
		errStr:       "executor panic: nil pointer dereference",
		wantCause:    "tool_executor_panic",
		wantClassify: "tool_executor_panic",
	},
	{
		name:         "max iterations",
		errStr:       "maximum iterations reached",
		wantCause:    "max_iterations",
		wantClassify: "max_iterations_exhausted",
	},
	{
		name:         "unknown error",
		errStr:       "something unexpected happened",
		wantCause:    "unknown",
		wantClassify: "unknown",
	},
	{
		name:         "empty error",
		errStr:       "",
		wantCause:    "unknown",
		wantClassify: "unknown",
	},
}

func TestClassifyError(t *testing.T) {
	for _, tc := range classifyTests {
		t.Run(tc.name, func(t *testing.T) {
			cause, classification := classifyError(tc.errStr)
			if cause != tc.wantCause {
				t.Errorf("cause: got %q, want %q", cause, tc.wantCause)
			}
			if classification != tc.wantClassify {
				t.Errorf("classification: got %q, want %q", classification, tc.wantClassify)
			}
		})
	}
}

func TestSanitiseErrorShape_LengthBound(t *testing.T) {
	long := make([]byte, 512)
	for i := range long {
		long[i] = 'a'
	}
	result := sanitiseErrorShape(string(long))
	// 256 chars + ellipsis
	if len(result) > 260 {
		t.Errorf("sanitised error shape too long: %d bytes", len(result))
	}
}

func TestSanitiseErrorShape_ControlCharsStripped(t *testing.T) {
	input := "error\x00with\x01control\x7fchars"
	result := sanitiseErrorShape(input)
	// No NUL or SOH bytes — sanitiseErrorShape must strip classic control chars.
	for i := 0; i < len(result); i++ {
		if result[i] == 0x00 || result[i] == 0x01 {
			t.Errorf("control char found at offset %d in sanitised string: %q", i, result)
		}
	}
}

func TestPauser_HandleFailed_PartialWriteReturnsFirstErr(t *testing.T) {
	pub := &recordingPublisher{err: errors.New("NATS publish failed")}
	p := NewPauser(pub)

	ev := &agentic.LoopFailedEvent{
		LoopID:      "loop-err",
		TaskID:      "task-3",
		Outcome:     agentic.OutcomeFailed,
		Role:        "researcher-research-plan",
		RunEntityID: testChainEntityID("loop-err"),
		Error:       "some error",
	}

	result, err := p.HandleFailed(context.Background(), ev)
	if err == nil {
		t.Fatal("expected error from publisher, got nil")
	}
	// Result should still be populated — we attempted the write.
	if result.FailedLoopID != "loop-err" {
		t.Errorf("FailedLoopID: got %q, want loop-err", result.FailedLoopID)
	}
}

func TestPauser_HandleFailed_ObservedAtIsRFC3339(t *testing.T) {
	pub := &recordingPublisher{}
	p := NewPauser(pub)

	ev := &agentic.LoopFailedEvent{
		LoopID:      "loop-ts",
		TaskID:      "task-4",
		Outcome:     agentic.OutcomeFailed,
		Role:        "researcher-research-plan",
		RunEntityID: testChainEntityID("loop-ts"),
		Error:       "timeout",
	}

	_, err := p.HandleFailed(context.Background(), ev)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	t2, ok := pub.byPredicate("chain.paused.observed-at")
	if !ok {
		t.Fatal("chain.paused.observed-at triple missing")
	}
	ts, ok := t2.Object.(string)
	if !ok {
		t.Fatalf("observed_at Object not string: %T", t2.Object)
	}
	if _, parseErr := time.Parse(time.RFC3339, ts); parseErr != nil {
		t.Errorf("observed_at is not valid RFC3339: %q (%v)", ts, parseErr)
	}
}

// TestPauser_HandleFailed_CapturesOriginalModel verifies that chain.paused.original-model
// is written from LoopFailedEvent.Model so the retry path can re-spawn with the
// correct model without a live graph query (ADR-037 §D7).
func TestPauser_HandleFailed_CapturesOriginalModel(t *testing.T) {
	pub := &recordingPublisher{}
	p := NewPauser(pub)

	ev := &agentic.LoopFailedEvent{
		LoopID:      "loop-model",
		TaskID:      "task-model-1",
		Outcome:     agentic.OutcomeFailed,
		Role:        "researcher-research-plan",
		Model:       "claude-opus-4-5",
		RunEntityID: testChainEntityID("loop-model"),
		Error:       "overloaded",
	}

	if _, err := p.HandleFailed(context.Background(), ev); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	t2, ok := pub.byPredicate("chain.paused.original-model")
	if !ok {
		t.Fatal("chain.paused.original-model triple missing")
	}
	obj, ok := t2.Object.(string)
	if !ok {
		t.Fatalf("chain.paused.original-model Object not string: %T", t2.Object)
	}
	if obj != "claude-opus-4-5" {
		t.Errorf("chain.paused.original-model = %q, want claude-opus-4-5", obj)
	}
}

// TestPauser_HandleFailed_SubjectIsChainEntity pins the ADR-038 PR B
// Phase 3 re-point: every §D5 triple targets the canonical chain
// entity (resolved from the failed loop's ancestry), not the failed
// loop's own entity. A regression here would silently fragment
// chain-paused state across loop entities and break the operator
// retry flow when DecisionHandler reads from the chain entity.
func TestPauser_HandleFailed_SubjectIsChainEntity(t *testing.T) {
	pub := &recordingPublisher{}
	p := NewPauser(pub)

	// The framework resolves the run/chain entity at dispatch and carries it on
	// the failure event (semstreams#250) — a non-root failed loop reports the
	// run root's entity, not its own.
	ev := &agentic.LoopFailedEvent{
		LoopID:       "researcher_gather_8",
		TaskID:       "task-gather-8",
		Outcome:      agentic.OutcomeFailed,
		Role:         "researcher-research-gather",
		ParentLoopID: "researcher_plan_7",
		RunEntityID:  testChainEntityID("dispatch_root"),
		Error:        "max iterations reached",
	}

	if _, err := p.HandleFailed(context.Background(), ev); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	wantSubject := testChainEntityID("dispatch_root")
	if len(pub.triples) == 0 {
		t.Fatal("expected §D5 triples on the chain entity, got none")
	}
	for _, tr := range pub.triples {
		if tr.Subject != wantSubject {
			t.Errorf("§D5 triple %q wrote to subject %q, want %q (chain entity)", tr.Predicate, tr.Subject, wantSubject)
		}
	}
}

// TestPauser_HandleFailed_NoRunAnchorSkips verifies the fail-soft policy when a
// managed-role loop fails OUTSIDE a run (ev.RunEntityID == ""): there is no chain
// entity to stamp §D5 on, so the writes are skipped (no Subject → no fragmented
// audit data). Under ADR-053 D7 every managed loop carries an inherited run, so
// this is the defensive path; the agent.failed.* event is on the wire regardless.
func TestPauser_HandleFailed_NoRunAnchorSkips(t *testing.T) {
	pub := &recordingPublisher{}
	p := NewPauser(pub)

	ev := &agentic.LoopFailedEvent{
		LoopID:  "loop-no-run",
		TaskID:  "task-x",
		Outcome: agentic.OutcomeFailed,
		Role:    "autoresearch-propose",
		Error:   "executor panic",
		// RunEntityID intentionally empty — loop not part of a run.
	}

	result, err := p.HandleFailed(context.Background(), ev)
	if err != nil {
		t.Fatalf("no-run-anchor must skip cleanly (no error); got %v", err)
	}
	if result.FailedLoopID != "" {
		t.Errorf("expected empty result when no run anchor; got %+v", result)
	}
	if len(pub.triples) != 0 {
		t.Errorf("no §D5 triples should be written without a run anchor; got %d", len(pub.triples))
	}
}

func TestIsManagedRole(t *testing.T) {
	managed := []string{
		// research pack
		"researcher-research-plan",
		"researcher-research-gather",
		"researcher-research-synthesize",
		"reviewer-research",
		// autoresearch pack
		"autoresearch-baseline",
		"autoresearch-propose",
		"autoresearch-synthesize",
		"reviewer-autoresearch",
		"dispatch",
	}
	for _, role := range managed {
		if !isManagedRole(role) {
			t.Errorf("expected %q to be managed, but isManagedRole returned false", role)
		}
	}

	// "dispatch" + the MVP managed roles are exercised above; this set
	// is the negative-control surface — names the pauser must NOT
	// adopt. Mixes retired legacy roles (dev-via-spec-*) with adjacent
	// system roles (ops-*, coordinator) so the closed set's edges stay
	// inspectable in the test diff.
	// ops-chain-observer must stay unmanaged: it runs outside any run
	// (run_scope none), so pausing a chain on its failure would stamp
	// chain.paused.* onto a run the observer was only looking at.
	// reviewer-qa/builder/researcher-plan are the retired names the list
	// used to carry — kept here so their removal is asserted, not assumed.
	unmanaged := []string{
		"general", "coordinator", "source-curator", "",
		"ops-chain-observer", "ops-analyst",
		"reviewer-qa", "builder", "researcher-plan", "researcher-architect", "reviewer-spec",
	}
	for _, role := range unmanaged {
		if isManagedRole(role) {
			t.Errorf("expected %q to be unmanaged, but isManagedRole returned true", role)
		}
	}
}

// chainPauseRuleFiles are the wired rules that pause a chain on a failed loop.
// managedRoles must cover every role they name, or the rule fires and the
// subscriber silently drops it.
var chainPauseRuleFiles = []string{
	"../../../configs/rules/research/08-loop-failed-pause.json",
	"../../../configs/rules/autoresearch/11-loop-failed-pause.json",
}

// TestManagedRoleListMirrorRule derives the expected roles from the pause
// rules themselves rather than restating them.
//
// The previous version hardcoded the same list it was checking, so it was
// tautological: it passed while managedRoles named eight roles that no longer
// existed (reviewer-qa, builder, researcher-architect, …) and covered only one
// of the ten live ones. The effect was that a failed loop in nearly every live
// role wrote no chain.paused.* triples at all — invisible, because the only
// test that could have caught it was asserting against the stale list.
func TestManagedRoleListMirrorRule(t *testing.T) {
	seen := 0
	for _, path := range chainPauseRuleFiles {
		raw, err := os.ReadFile(path) //nolint:gosec // test-controlled config path
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		var rule struct {
			Conditions []struct {
				Field string `json:"field"`
				Value any    `json:"value"`
			} `json:"conditions"`
		}
		if err := json.Unmarshal(raw, &rule); err != nil {
			t.Fatalf("unmarshal %s: %v", path, err)
		}
		for _, c := range rule.Conditions {
			if c.Field != "agent.loop.role" {
				continue
			}
			values, ok := c.Value.([]any)
			if !ok {
				t.Fatalf("%s: agent.loop.role condition value is %T, want a list", path, c.Value)
			}
			for _, v := range values {
				role, ok := v.(string)
				if !ok {
					continue
				}
				seen++
				if !isManagedRole(role) {
					t.Errorf("%s names role %q but isManagedRole rejects it — the rule fires and the "+
						"subscriber skips, so the chain pauses with no chain.paused.* triples", path, role)
				}
			}
		}
	}
	if seen == 0 {
		t.Fatal("no agent.loop.role values found in the pause rules — the parity check would pass vacuously")
	}
}
