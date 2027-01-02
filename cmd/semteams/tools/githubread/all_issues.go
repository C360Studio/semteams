package githubread

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// maxIssuePageSize caps one page of EachIssuePage. 100 issues with long
// descriptions come close to maxResponseBodySize (793 KB was measured).
const maxIssuePageSize = 16 << 20

// EachIssuePage reads every issue of a repository, open and closed, oldest
// first, and hands each page to visit without its pull requests. It follows
// GitHub's own next-page link, on the API's host only, and ends at the first
// error, visit's included. Only a nil error means that every page was read.
func (c *HTTPClient) EachIssuePage(ctx context.Context, owner, repo string, visit func([]Issue) error) error {
	path := fmt.Sprintf("/repos/%s/%s/issues", url.PathEscape(owner), url.PathEscape(repo))
	next := c.apiBase + path + "?state=all&sort=created&direction=asc&per_page=100"
	seen := map[string]bool{}
	for next != "" {
		if seen[next] {
			return fmt.Errorf("read %s: page %d links back to an earlier page", path, len(seen))
		}
		seen[next] = true
		var raw []restIssue
		header, err := c.get(ctx, next, path, maxIssuePageSize, &raw)
		if err != nil {
			return fmt.Errorf("page %d: %w", len(seen), err)
		}
		page := make([]Issue, 0, len(raw))
		for _, item := range raw {
			if item.PullRequest == nil {
				page = append(page, item.issue())
			}
		}
		if err := visit(page); err != nil {
			return err
		}
		if next, err = c.nextPage(header); err != nil {
			return fmt.Errorf("after page %d: %w", len(seen), err)
		}
	}
	return nil
}

// nextPage returns the address that the Link header gives for the next page, or
// "" on the last one. The token goes with the request, so an address on another
// host is an error.
func (c *HTTPClient) nextPage(header http.Header) (string, error) {
	for _, link := range strings.Split(strings.Join(header.Values("Link"), ","), ",") {
		target, params, _ := strings.Cut(strings.TrimSpace(link), ";")
		if !strings.Contains(params, `rel="next"`) {
			continue
		}
		next, err := url.Parse(strings.Trim(target, "<>"))
		if err != nil {
			return "", fmt.Errorf("next-page link: %w", err)
		}
		base, err := url.Parse(c.apiBase)
		if err != nil {
			return "", fmt.Errorf("API address: %w", err)
		}
		if next.Scheme != base.Scheme || next.Host != base.Host {
			return "", fmt.Errorf("next-page link names another host: %s", next.Host)
		}
		return next.String(), nil
	}
	return "", nil
}
