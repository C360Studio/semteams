package githubread

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// maxIssuePage caps one answer of EachIssuePage. 100 issues with 50 blockers
// each stay well below it.
const maxIssuePage = 4 << 20

// RepositoryIssue is an issue with the relations that GitHub reports for it.
type RepositoryIssue struct {
	// ID is GitHub's own ID of the issue, the `id` of its REST API. It stays the
	// same when the repository is renamed. It is 0 when GitHub gave none.
	ID      int64
	Number  int
	Title   string
	URL     string
	State   string // open or closed
	Parent  *IssueRef
	Blocked []IssueRef // the issues that block this one
	// RelationsMissing says that GitHub counts more blockers than it listed, so
	// that Parent and Blocked may not be all that the issue has.
	RelationsMissing bool
}

// IssueRef names an issue, which may be in another repository.
type IssueRef struct {
	ID  int64  `json:"fullDatabaseId,string"`
	URL string `json:"url"`
}

const issuePageQuery = `query($owner: String!, $name: String!, $after: String) {
  repository(owner: $owner, name: $name) {
    nameWithOwner
    issues(first: 100, after: $after, orderBy: {field: CREATED_AT, direction: ASC}) {
      pageInfo { hasNextPage endCursor }
      nodes {
        fullDatabaseId number title url state
        parent { fullDatabaseId url }
        blockedBy(first: 50) { totalCount nodes { fullDatabaseId url } }
      }
    }
  }
}`

type issuePage struct {
	Data struct {
		Repository *struct {
			NameWithOwner string `json:"nameWithOwner"`
			Issues        struct {
				PageInfo struct {
					HasNextPage *bool  `json:"hasNextPage"`
					EndCursor   string `json:"endCursor"`
				} `json:"pageInfo"`
				Nodes []*struct {
					IssueRef
					Number int    `json:"number"`
					Title  string `json:"title"`
					State  string `json:"state"`
					// Parent is raw to tell an issue without a parent, which is null,
					// from an answer without the field.
					Parent    json.RawMessage `json:"parent"`
					BlockedBy struct {
						TotalCount *int        `json:"totalCount"`
						Nodes      []*IssueRef `json:"nodes"`
					} `json:"blockedBy"`
				} `json:"nodes"`
			} `json:"issues"`
		} `json:"repository"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// EachIssuePage reads every issue of a repository, open and closed, oldest
// first, and hands each page to visit with the repository's name as GitHub
// spells it now. It ends at the first error, visit's included, and only a nil
// error means that every page was read. An answer that holds an error, or lacks
// a field that a whole answer has, is not handed over, whatever else it holds.
func (c *HTTPClient) EachIssuePage(
	ctx context.Context, owner, name string, visit func(repository string, page []RepositoryIssue) error,
) error {
	cursors := map[string]bool{}
	var after *string
	for {
		answer, err := c.issuePage(ctx, map[string]any{"owner": owner, "name": name, "after": after})
		if err != nil {
			return fmt.Errorf("issues of %s/%s, page %d: %w", owner, name, len(cursors)+1, err)
		}
		repository := answer.Data.Repository
		if repository.Issues.Nodes == nil || repository.Issues.PageInfo.HasNextPage == nil {
			return fmt.Errorf("issues of %s/%s, page %d: GitHub left out the list of issues", owner, name, len(cursors)+1)
		}
		page := make([]RepositoryIssue, 0, len(repository.Issues.Nodes))
		for _, node := range repository.Issues.Nodes {
			if node == nil {
				return fmt.Errorf("issues of %s/%s, page %d: GitHub left out an issue", owner, name, len(cursors)+1)
			}
			if node.Parent == nil || node.BlockedBy.TotalCount == nil || node.BlockedBy.Nodes == nil {
				return fmt.Errorf("issues of %s/%s, page %d: GitHub left out the relations of issue %d", owner, name, len(cursors)+1, node.Number)
			}
			issue := RepositoryIssue{ID: node.ID, Number: node.Number, Title: node.Title, URL: node.URL, State: strings.ToLower(node.State)}
			if err := json.Unmarshal(node.Parent, &issue.Parent); err != nil {
				return fmt.Errorf("issues of %s/%s, page %d: parent of issue %d: %w", owner, name, len(cursors)+1, node.Number, err)
			}
			for _, blocker := range node.BlockedBy.Nodes {
				if blocker != nil {
					issue.Blocked = append(issue.Blocked, *blocker)
				}
			}
			issue.RelationsMissing = len(issue.Blocked) < *node.BlockedBy.TotalCount
			page = append(page, issue)
		}
		if err := visit(repository.NameWithOwner, page); err != nil {
			return err
		}
		if !*repository.Issues.PageInfo.HasNextPage {
			return nil
		}
		next := repository.Issues.PageInfo.EndCursor
		if next == "" || cursors[next] {
			return fmt.Errorf("issues of %s/%s: page %d does not lead to a new page", owner, name, len(cursors)+1)
		}
		cursors[next] = true
		after = &next
	}
}

func (c *HTTPClient) issuePage(ctx context.Context, variables map[string]any) (*issuePage, error) {
	question, err := json.Marshal(map[string]any{"query": issuePageQuery, "variables": variables})
	if err != nil {
		return nil, err
	}
	endpoint := c.apiBase + "/graphql"
	if server, own := strings.CutSuffix(c.apiBase, "/api/v3"); own { // GitHub Enterprise Server
		endpoint = server + "/api/graphql"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(question))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxIssuePage+1))
	if err != nil {
		return nil, fmt.Errorf("read answer: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		var refusal struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &refusal) // the status says enough
		if refusal.Message == "" {
			refusal.Message = http.StatusText(resp.StatusCode)
		}
		return nil, &APIError{StatusCode: resp.StatusCode, Message: refusal.Message}
	}
	if len(body) > maxIssuePage {
		return nil, fmt.Errorf("the answer is longer than %d bytes", maxIssuePage)
	}
	var answer issuePage
	if err := json.Unmarshal(body, &answer); err != nil {
		return nil, fmt.Errorf("decode answer: %w", err)
	}
	if len(answer.Errors) > 0 {
		return nil, fmt.Errorf("GitHub: %s", answer.Errors[0].Message)
	}
	if answer.Data.Repository == nil {
		return nil, errors.New("GitHub gave no repository")
	}
	return &answer, nil
}
