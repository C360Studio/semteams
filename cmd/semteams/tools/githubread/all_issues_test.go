package githubread

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// pagedGitHub serves pages of issues. link, when set, replaces the next-page
// address after page one.
func pagedGitHub(t *testing.T, pages []string, link string) (*HTTPClient, *[]string) {
	t.Helper()
	var asked []string
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.RequestURI())
		page := 1
		_, _ = fmt.Sscan(r.URL.Query().Get("page"), &page)
		next := fmt.Sprintf("%s/repositories/5/issues?page=%d", server.URL, page+1)
		if page == 1 && link != "" {
			next = strings.ReplaceAll(link, "SELF", server.URL+r.URL.RequestURI())
		}
		if page < len(pages) || link != "" {
			w.Header().Set("Link", fmt.Sprintf(`<%s/first>; rel="first", <%s>; rel="next"`, server.URL, next))
		}
		_, _ = w.Write([]byte(pages[page-1]))
	}))
	t.Cleanup(server.Close)
	return NewHTTPClient("token", server.URL, 5*time.Second), &asked
}

func numbers(client *HTTPClient) (out []int, err error) {
	err = client.EachIssuePage(context.Background(), "org", "repo", func(page []Issue) error {
		for _, issue := range page {
			out = append(out, issue.Number)
		}
		return nil
	})
	return out, err
}

// spec: work-entities / Observed work has one entity for each thing
func TestEachIssuePageReadsEveryPageWithoutPullRequests(t *testing.T) {
	client, asked := pagedGitHub(t, []string{
		`[{"id":9007199254740993,"number":1},{"id":2,"number":2,"pull_request":{}}]`, `[{"id":3,"number":3}]`, `[]`,
	}, "")
	got, err := numbers(client)
	if err != nil || fmt.Sprint(got) != "[1 3]" {
		t.Fatalf("issues = %v, %v; want [1 3]", got, err)
	}
	if want := "/repos/org/repo/issues?state=all&sort=created&direction=asc&per_page=100"; len(*asked) != 3 || (*asked)[0] != want {
		t.Errorf("asked %q, want %q and two more pages", *asked, want)
	}
	var id int64
	_ = client.EachIssuePage(t.Context(), "org", "repo", func(page []Issue) error { id = page[0].ID; return errors.New("stop") })
	if id != 9007199254740993 {
		t.Errorf("issue ID = %d: it must not go through a float", id)
	}
}

// spec: work-entities / A failed observation is never shown as no work
func TestEachIssuePageNeverEndsEarlyWithoutAnError(t *testing.T) {
	big := `[{"id":1,"number":1,"body":"` + strings.Repeat("x", maxIssuePageSize) + `"}]`
	for name, tc := range map[string]struct {
		pages []string
		link  string
		want  string
		read  string
	}{
		"another host":   {[]string{`[{"number":1}]`}, "https://example.net/issues?page=2", "another host: example.net", "[1]"},
		"another scheme": {[]string{`[{"number":1}]`}, "ftp://SELF", "another host", "[1]"},
		"the same page":  {[]string{`[{"number":1}]`}, "SELF", "earlier page", "[1]"},
		"cut short":      {[]string{`[{"number":1}]`, `[{"number":2}`}, "", "page 2", "[1]"},
		"too long":       {[]string{big}, "", "page 1", "[]"},
	} {
		t.Run(name, func(t *testing.T) {
			client, asked := pagedGitHub(t, tc.pages, tc.link)
			got, err := numbers(client)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want one with %q", err, tc.want)
			}
			if fmt.Sprint(got) != tc.read {
				t.Errorf("issues = %v, want %s", got, tc.read)
			}
			if len(*asked) > 2 {
				t.Errorf("asked %q", *asked)
			}
		})
	}
}

// What github_read gives a model, and what its cursors hash, has no GitHub ID.
//
// spec: work-entities / Observed work has one entity for each thing
func TestTheIssueIDStaysOutOfGithubRead(t *testing.T) {
	encoded, err := json.Marshal(Issue{ID: 42, Number: 1})
	if err != nil || strings.Contains(string(encoded), "42") {
		t.Errorf("encoded issue %s, %v", encoded, err)
	}
}
