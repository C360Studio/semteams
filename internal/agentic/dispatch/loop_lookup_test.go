package agenticdispatch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/c360studio/semteams/internal/agentic"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	olderRunRoot  = "11111111-1111-4111-8111-111111111111"
	olderRunChild = "22222222-2222-4222-8222-222222222222"
	newerRunRoot  = "33333333-3333-4333-8333-333333333333"
	newerRunPlan  = "44444444-4444-4444-8444-444444444444"
	newerRunWork  = "55555555-5555-4555-8555-555555555555"
	strayLoop     = "66666666-6666-4666-8666-666666666666"
)

// lookupRecord is a loop that started the given number of minutes after noon.
// An empty user is what a loop started by a rule carries.
func lookupRecord(id, userID, runID string, state agentic.LoopState, minute int) *agentic.LoopEntity {
	record := &agentic.LoopEntity{
		ID: id, TaskID: "task-" + id, UserID: userID, RunID: runID, State: state, MaxIterations: 5,
		StartedAt: time.Date(2027, 1, 1, 12, minute, 0, 0, time.UTC),
	}
	if userID != "" {
		record.ChannelType, record.ChannelID = "http", "http-"+id
	}
	return record
}

// postFromChatBar sends one message in the chat bar's shape: a user and no
// channel id. It returns the status code and the answer's text.
func postFromChatBar(t *testing.T, c *Component, content string) (int, string) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"content": content, "user_id": "user-1"})
	require.NoError(t, err)
	rec := httptest.NewRecorder()
	c.handleHTTPMessage(rec, httptest.NewRequest(http.MethodPost, "/message", bytes.NewReader(body)))
	var answer HTTPMessageResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &answer), rec.Body.String())
	return rec.Code, answer.Content
}

func newLookupComponent(t *testing.T, records ...*agentic.LoopEntity) *Component {
	t.Helper()
	c, _, _ := newSeamTestComponent(t)
	c.config.AutoContinue = true
	seedCurrentLoops(t, c, records...)
	persisted := make(map[string]*agentic.LoopEntity, len(records))
	for _, record := range records {
		persisted[record.ID] = record
	}
	withPersistedLoops(c, persisted)
	return c
}

// spec: openspec/changes/run-chat-lookup-commands/specs/status-report-github-read/spec.md#Requirement: Status report execution via the research pack and `/status` operator command
func TestBareLoopShowsTheLatestActiveRun(t *testing.T) {
	const (
		executing = agentic.LoopStateExecuting
		complete  = agentic.LoopStateComplete
	)
	for name, tc := range map[string]struct {
		records []*agentic.LoopEntity
		want    string // The loop shown; empty means "No active loop".
	}{
		"the rule-started loop at work once the operator's own loop finished": {
			records: []*agentic.LoopEntity{
				lookupRecord(newerRunRoot, "user-1", "", complete, 1),
				lookupRecord(newerRunPlan, "", newerRunRoot, complete, 2),
				lookupRecord(newerRunWork, "", newerRunRoot, executing, 3),
			},
			want: newerRunWork,
		},
		"the run that started last, though an older run has the newer loop": {
			records: []*agentic.LoopEntity{
				lookupRecord(olderRunRoot, "user-1", "", complete, 1),
				lookupRecord(newerRunRoot, "user-1", "", complete, 2),
				lookupRecord(newerRunWork, "", newerRunRoot, executing, 3),
				lookupRecord(olderRunChild, "", olderRunRoot, executing, 4),
			},
			want: newerRunWork,
		},
		"the loop that started last within the run": {
			records: []*agentic.LoopEntity{
				lookupRecord(newerRunRoot, "user-1", "", executing, 1),
				lookupRecord(newerRunPlan, "", newerRunRoot, executing, 3),
				lookupRecord(newerRunWork, "", newerRunRoot, executing, 2),
			},
			want: newerRunPlan,
		},
		"equal start times fall back to the id": {
			records: []*agentic.LoopEntity{
				lookupRecord(newerRunWork, "user-1", "", executing, 1),
				lookupRecord(olderRunRoot, "user-1", "", executing, 1),
			},
			want: newerRunWork,
		},
		"a loop that waits for approval": {
			records: []*agentic.LoopEntity{
				lookupRecord(newerRunRoot, "user-1", "", agentic.LoopStateAwaitingApproval, 1),
			},
			want: newerRunRoot,
		},
		"the operator's own loop when its run's first record is gone": {
			records: []*agentic.LoopEntity{
				lookupRecord(newerRunWork, "user-1", newerRunRoot, executing, 1),
			},
			want: newerRunWork,
		},
		"never another user's run, a finished run or a loop outside any run": {
			records: []*agentic.LoopEntity{
				lookupRecord(olderRunRoot, "user-1", "", complete, 1),
				lookupRecord(newerRunRoot, "user-2", "", complete, 2),
				lookupRecord(newerRunWork, "", newerRunRoot, executing, 3),
				lookupRecord(strayLoop, "", "", executing, 4),
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			code, answer := postFromChatBar(t, newLookupComponent(t, tc.records...), "/loop")
			require.Equal(t, http.StatusOK, code, answer)
			if tc.want == "" {
				assert.Contains(t, answer, "No active loop")
				return
			}
			assert.Contains(t, answer, "Loop: "+tc.want+"\n")
		})
	}
}

// The sender's own channel is read first, and a bare /cancel never takes the
// run a bare /loop would show.
//
// spec: openspec/changes/run-chat-lookup-commands/specs/status-report-github-read/spec.md#Requirement: Status report execution via the research pack and `/status` operator command
func TestLatestRunFallbackLeavesTheChannelRuleAndCancelAlone(t *testing.T) {
	elsewhere := lookupRecord(newerRunRoot, "user-1", "", agentic.LoopStateExecuting, 30)

	t.Run("one loop on the channel wins over a newer run elsewhere", func(t *testing.T) {
		rec := httpCommand(t, newLookupComponent(t, routeLoop(routeLoopA), elsewhere), "/loop")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), "Loop: "+routeLoopA)
	})
	t.Run("several loops on the channel are still refused", func(t *testing.T) {
		rec := httpCommand(t, newLookupComponent(t, routeLoop(routeLoopA), routeLoop(routeLoopB), elsewhere), "/loop")
		require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	})
	t.Run("a bare /cancel cancels nothing", func(t *testing.T) {
		code, answer := postFromChatBar(t, newLookupComponent(t, elsewhere), "/cancel")
		require.Equal(t, http.StatusOK, code)
		assert.Contains(t, answer, "No loop to cancel")
	})
}

// An id is useful only if the command that takes one accepts it.
//
// spec: openspec/changes/run-chat-lookup-commands/specs/status-report-github-read/spec.md#Requirement: Status report execution via the research pack and `/status` operator command
func TestAnIDFromLoopsWorksInLoop(t *testing.T) {
	c := newLookupComponent(t, lookupRecord(newerRunRoot, "user-1", "", agentic.LoopStateExecuting, 1))

	_, listing := postFromChatBar(t, c, "/loops")
	row := regexp.MustCompile(`(?m)^(\S+)\s+executing\b`).FindStringSubmatch(listing)
	require.NotNil(t, row, "no row for the executing loop in:\n%s", listing)

	_, answer := postFromChatBar(t, c, fmt.Sprintf("/loop %s", row[1]))
	assert.Contains(t, answer, "Loop: "+newerRunRoot+"\nState: executing")
}
