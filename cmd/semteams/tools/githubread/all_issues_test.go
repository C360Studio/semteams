package githubread

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// answersWith serves one answer for each question, in order, and records the
// path and the cursor of each.
func answersWith(t *testing.T, base string, answers ...string) (*HTTPClient, *[]string) {
	t.Helper()
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var question struct {
			Query     string
			Variables struct {
				Owner, Name string
				After       *string
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&question); err != nil || !strings.Contains(question.Query, "repository(") {
			t.Errorf("question: %v, %v", question, err)
		}
		cursor := "start"
		if question.Variables.After != nil {
			cursor = *question.Variables.After
		}
		asked = append(asked, fmt.Sprintf("%s %s %s/%s %s %s", r.Method, r.URL.Path, question.Variables.Owner, question.Variables.Name, cursor, r.Header.Get("Authorization")))
		_, _ = w.Write([]byte(answers[min(len(asked), len(answers))-1]))
	}))
	t.Cleanup(server.Close)
	return NewHTTPClient("token", server.URL+base, 5*time.Second), &asked
}

// answerOf is an answer of one page, which leads to next unless that is "-".
func answerOf(next string, nodes ...string) string {
	return fmt.Sprintf(`{"data":{"repository":{"nameWithOwner":"Org/Repo","issues":{"pageInfo":{"hasNextPage":%t,"endCursor":%q},"nodes":[%s]}}}}`,
		next != "-", next, strings.Join(nodes, ","))
}

func node(id string, number int, more string) string {
	return fmt.Sprintf(`{"fullDatabaseId":%s,"number":%d,"title":"T","url":"https://github.com/Org/Repo/issues/%d","state":"CLOSED"%s}`, id, number, number, more)
}

const noRelations = `,"parent":null,"blockedBy":{"totalCount":0,"nodes":[]}`

func readAll(t *testing.T, client *HTTPClient) (repository string, issues []RepositoryIssue, err error) {
	t.Helper()
	err = client.EachIssuePage(t.Context(), "org", "repo", func(name string, page []RepositoryIssue) error {
		repository = name
		if issues = append(issues, page...); len(issues) > 20 {
			return errors.New("the read does not end")
		}
		return nil
	})
	return repository, issues, err
}

// spec: work-entities / Observed work has one entity for each thing
// spec: work-entities / An item has the parent and blockers that GitHub reports
func TestEachIssuePageReadsEveryPageWithItsRelations(t *testing.T) {
	client, asked := answersWith(t, "",
		answerOf("c1", node(`"9007199254740993"`, 1, `,"parent":{"fullDatabaseId":"5","url":"u5"},"blockedBy":{"totalCount":2,"nodes":[{"fullDatabaseId":"6","url":"u6"},{"fullDatabaseId":"7","url":"u7"}]}`)),
		answerOf("c2", node("null", 2, `,"parent":null,"blockedBy":{"totalCount":0,"nodes":[]}`)),
		answerOf("-", node(`"3"`, 3, `,"parent":null,"blockedBy":{"totalCount":2,"nodes":[null,{"fullDatabaseId":"8","url":"u8"}]}`)),
	)
	repository, issues, err := readAll(t, client)
	require.NoError(t, err)
	require.Equal(t, "Org/Repo", repository)
	at := func(n int) string { return fmt.Sprintf("https://github.com/Org/Repo/issues/%d", n) }
	require.Equal(t, []RepositoryIssue{
		{ID: 9007199254740993, Number: 1, Title: "T", URL: at(1), State: "closed", Parent: &IssueRef{5, "u5"}, Blocked: []IssueRef{{6, "u6"}, {7, "u7"}}},
		{Number: 2, Title: "T", URL: at(2), State: "closed"},
		{ID: 3, Number: 3, Title: "T", URL: at(3), State: "closed", Blocked: []IssueRef{{8, "u8"}}, RelationsMissing: true},
	}, issues)
	require.Equal(t, []string{
		"POST /graphql org/repo start Bearer token", "POST /graphql org/repo c1 Bearer token", "POST /graphql org/repo c2 Bearer token",
	}, *asked)

	// A server of one's own, and a repository without issues, which still has a name.
	client, asked = answersWith(t, "/api/v3", answerOf("-"))
	repository, issues, err = readAll(t, client)
	require.NoError(t, err)
	require.Equal(t, "Org/Repo", repository)
	require.Empty(t, issues)
	require.Contains(t, (*asked)[0], "POST /api/graphql ")
}

// spec: work-entities / A failed observation is never shown as no work
func TestEachIssuePageNeverEndsEarlyWithoutAnError(t *testing.T) {
	one, good := node(`"1"`, 1, noRelations), answerOf("c1", node(`"1"`, 1, noRelations))
	withError := strings.TrimSuffix(answerOf("-", node(`"2"`, 2, noRelations)), "}") + `,"errors":[{"message":"Something went wrong"}]}`
	for name, tc := range map[string]struct {
		answers []string
		want    string
		read    int
	}{
		"data and an error":      {[]string{good, withError}, "page 2: GitHub: Something went wrong", 1},
		"no repository":          {[]string{`{"data":{"repository":null}}`}, "gave no repository", 0},
		"an issue is left out":   {[]string{good, answerOf("-", "null")}, "left out an issue", 1},
		"no issues":              {[]string{good, `{"data":{"repository":{"nameWithOwner":"Org/Repo","issues":null}}}`}, "page 2: GitHub left out the list of issues", 1},
		"no list":                {[]string{good, `{"data":{"repository":{"nameWithOwner":"Org/Repo","issues":{"pageInfo":{"hasNextPage":false}}}}}`}, "left out the list of issues", 1},
		"no page flag":           {[]string{good, `{"data":{"repository":{"nameWithOwner":"Org/Repo","issues":{"pageInfo":{},"nodes":[]}}}}`}, "left out the list of issues", 1},
		"no parent field":        {[]string{good, answerOf("-", one, node(`"2"`, 2, `,"blockedBy":{"totalCount":0,"nodes":[]}`))}, "left out the relations of issue 2", 1},
		"no blockers field":      {[]string{good, answerOf("-", one, node(`"2"`, 2, `,"parent":null`))}, "left out the relations of issue 2", 1},
		"no blockers list":       {[]string{good, answerOf("-", node(`"2"`, 2, `,"parent":null,"blockedBy":{"totalCount":0}`))}, "left out the relations of issue 2", 1},
		"no blockers count":      {[]string{good, answerOf("-", node(`"2"`, 2, `,"parent":null,"blockedBy":{"nodes":[]}`))}, "left out the relations of issue 2", 1},
		"the same cursor":        {[]string{good, good}, "does not lead to a new page", 2},
		"no cursor":              {[]string{answerOf("", one)}, "does not lead to a new page", 1},
		"cut short":              {[]string{good, answerOf("-", one)[:90]}, "page 2: decode", 1},
		"too long, but readable": {[]string{good, answerOf("-", one) + strings.Repeat(" ", maxIssuePage)}, "longer than", 1},
	} {
		t.Run(name, func(t *testing.T) {
			client, asked := answersWith(t, "", tc.answers...)
			_, issues, err := readAll(t, client)
			require.ErrorContains(t, err, tc.want)
			require.Len(t, issues, tc.read)
			require.LessOrEqual(t, len(*asked), 2)
		})
	}

	client, asked := answersWith(t, "", good)
	stop := errors.New("stop")
	require.ErrorIs(t, client.EachIssuePage(t.Context(), "org", "repo", func(string, []RepositoryIssue) error { return stop }), stop)
	require.Len(t, *asked, 1)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"API rate limit exceeded"}`))
	}))
	t.Cleanup(server.Close)
	_, _, err := readAll(t, NewHTTPClient("token", server.URL, 0))
	var refused *APIError
	require.ErrorAs(t, err, &refused)
	require.Equal(t, APIError{http.StatusForbidden, "API rate limit exceeded"}, *refused)
}
