package agentic_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/vocabulary"
	"github.com/c360studio/semteams/internal/agentic"
	agvocab "github.com/c360studio/semteams/internal/agentic/vocab"
)

// TestLoopExecutionEntity_WorkItemHeader reads the same cases as the chat bar's
// formatter test (ui/src/lib/stores/workContext.test.ts): the header is the one
// source of a loop's work item, so the writer of the line and its parser must
// agree on it.
//
// spec: observable-work / A run started for a work item records the item
func TestLoopExecutionEntity_WorkItemHeader(t *testing.T) {
	data, err := os.ReadFile("testdata/work_item_headers.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Name, Header, Ref string }
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("no header cases")
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			task := &agentic.TaskMessage{TaskID: "t", Role: "coordinator", Prompt: tc.Header + "\nInvestigate latency"}
			assertIssueRef(t, triples("acme", "ops", "loop-1", task), tc.Ref)
		})
	}
}

// spec: observable-work / A run started for a work item records the item
func TestLoopExecutionEntity_WorkItemHeaderOfAnotherRole(t *testing.T) {
	const header = "[Work item: acme/widgets#7 — Ship it]\nInvestigate"
	for _, role := range []string{"", "researcher-research-plan", "ops-chain-observer"} {
		task := &agentic.TaskMessage{TaskID: "t", Role: role, Prompt: header}
		assertIssueRef(t, triples("acme", "ops", "loop-1", task), "")
	}
}

// The reference comes from the task's prompt, not from the stored description,
// which is cut at 8 KiB.
//
// spec: observable-work / A run started for a work item records the item
func TestLoopExecutionEntity_WorkItemHeaderPastTheDescriptionLimit(t *testing.T) {
	prompt := "[Work item: acme/widgets#7 — " + strings.Repeat("long title ", 1000) + "]\nInvestigate"
	task := &agentic.TaskMessage{TaskID: "t", Role: "coordinator", Prompt: prompt}
	assertIssueRef(t, triples("acme", "ops", "loop-1", task), "acme/widgets#7")
}

// TestLoopExecutionContractNeedsOnlyTheRuntimeVocabulary: a user of the loop's
// contract without the product vocabulary (cmd/semteams/vocab) is not refused
// for an undeclared birth predicate.
//
// spec: work-vocabulary / The run-to-issue reference is declared
func TestLoopExecutionContractNeedsOnlyTheRuntimeVocabulary(t *testing.T) {
	t.Cleanup(vocabulary.SnapshotRegistry())
	vocabulary.ClearRegistry()
	agvocab.Register()
	for _, predicate := range agentic.LoopExecutionContract().BirthPredicates {
		if err := vocabulary.RequireDeclaredPredicate(predicate); err != nil {
			t.Error(err)
		}
	}
}

// assertIssueRef checks that ts holds run.issue.ref exactly once with want, or
// not at all when want is empty.
func assertIssueRef(t *testing.T, ts []message.Triple, want string) {
	t.Helper()
	var got []any
	for _, tr := range ts {
		if tr.Predicate == agvocab.RunIssueRef {
			got = append(got, tr.Object)
		}
	}
	if want == "" {
		if len(got) != 0 {
			t.Errorf("run.issue.ref = %v, want none", got)
		}
		return
	}
	if len(got) != 1 || got[0] != want {
		t.Errorf("run.issue.ref = %v, want one %q", got, want)
	}
}
