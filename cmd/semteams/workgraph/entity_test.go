package workgraph

import (
	"fmt"
	"strings"
	"testing"

	semtypes "github.com/c360studio/semengine/pkg/types"
	"github.com/stretchr/testify/require"

	"github.com/c360studio/semteams/cmd/semteams/tools/githubread"
)

var acme = authority{"acme", "dep1"}

func issue(id int64, repository string, number int) githubread.RepositoryIssue {
	return githubread.RepositoryIssue{
		ID: id, Number: number, Title: "Motor driver", State: "open", URL: fmt.Sprintf("https://github.com/%s/issues/%d", repository, number),
	}
}

// spec: work-entities / Observed work has one entity for each thing
func TestAnItemIsNamedByGitHubsOwnID(t *testing.T) {
	project := []string{"acme.dep1.portfolio.work.project.control"}
	get := func(i githubread.RepositoryIssue) *Entity {
		t.Helper()
		e, err := acme.item(i, project)
		require.NoError(t, err)
		return e
	}
	first := get(issue(7449809489, "Org/Old", 7))
	require.Equal(t, "acme.dep1.github.work.item.github-com-7449809489", first.ID)
	require.Equal(t, "org/old#7", first.Key)

	renamed := get(issue(7449809489, "Org/New", 7))
	require.Equal(t, first.ID, renamed.ID, "a rename keeps the entity")
	require.Equal(t, "org/new#7", renamed.Key)

	require.NotEqual(t, first.ID, get(issue(7449809490, "Org/Old", 7)).ID, "another issue at the same address")

	elsewhere := issue(7449809489, "Org/Old", 7)
	elsewhere.URL = "https://git.example.net/Org/Old/issues/7"
	require.Equal(t, "acme.dep1.github.work.item.git-example-net-7449809489", get(elsewhere).ID)
}

// spec: work-entities / A failed observation is never shown as no work
func TestAnItemWithoutARequiredFieldIsRefused(t *testing.T) {
	project := []string{"acme.dep1.portfolio.work.project.control"}
	for name, tc := range map[string]struct {
		damage   func(*githubread.RepositoryIssue)
		projects []string
		want     string
	}{
		"no ID":           {func(i *githubread.RepositoryIssue) { i.ID = 0 }, project, "no issue ID"},
		"no title":        {func(i *githubread.RepositoryIssue) { i.Title = " " }, project, "no title"},
		"no address":      {func(i *githubread.RepositoryIssue) { i.URL = "" }, project, "not the address of an issue"},
		"another address": {func(i *githubread.RepositoryIssue) { i.Number = 8 }, project, "not the address of issue 8"},
		"a parent without an ID": {func(i *githubread.RepositoryIssue) {
			i.Parent = &githubread.IssueRef{URL: i.URL}
		}, project, "parent: GitHub gave no issue ID"},
		"a blocker without an address": {func(i *githubread.RepositoryIssue) {
			i.Blocked = []githubread.IssueRef{{ID: 5}}
		}, project, "blocker: "},
		"unknown state": {func(i *githubread.RepositoryIssue) { i.State = "locked" }, project, "neither open nor closed"},
		"no project":    {func(*githubread.RepositoryIssue) {}, nil, "part of nothing"},
	} {
		t.Run(name, func(t *testing.T) {
			i := issue(1, "org/repo", 7)
			tc.damage(&i)
			_, err := acme.item(i, tc.projects)
			require.ErrorContains(t, err, tc.want)
		})
	}
	require.ErrorContains(t, acme.portfolioEntity(typeProgram, "alpha", " ").Validate(), "no title")
	require.ErrorContains(t, acme.portfolioEntity(typeProject, "alpha", "Alpha").Validate(), "part of nothing")
}

// Two servers whose names differ only in a hyphen and a dot stay apart, as
// subjects and as targets, and a name that could not be told apart is refused.
//
// spec: work-entities / Observed work has one entity for each thing
func TestHostsThatLookAlikeStayApart(t *testing.T) {
	seen := map[string]string{}
	for _, host := range []string{"git.lab.example.com", "git-lab.example.com", "git.lab-example.com", "git--lab.example.com"} {
		i := issue(42, "org/repo", 7)
		i.URL = "https://" + host + "/org/repo/issues/7"
		i.Parent = &githubread.IssueRef{ID: 42, URL: i.URL}
		i.Blocked = []githubread.IssueRef{*i.Parent}
		e, err := acme.item(i, []string{"acme.dep1.portfolio.work.project.control"})
		require.NoError(t, err, host)
		require.NoError(t, semtypes.ValidateEntityID(e.ID))
		require.Empty(t, seen[e.ID], "%s and %s", host, seen[e.ID])
		seen[e.ID] = host
		require.Equal(t, e.ID, e.Parent)
		require.Equal(t, []string{e.ID}, e.BlockedBy)
	}
	_, _, err := acme.itemID(42, "https://git_lab.example.com/org/repo/issues/7")
	require.ErrorContains(t, err, "DNS name")
}

// The ID of a target comes from the target's own address, not the item's.
//
// spec: work-entities / An item has the parent and blockers that GitHub reports
func TestAnItemNamesItsTargetsByTheirOwnID(t *testing.T) {
	i := issue(1, "org/repo", 7)
	i.Parent = &githubread.IssueRef{ID: 2, URL: "https://github.com/Other/Place/issues/3"}
	i.Blocked = []githubread.IssueRef{{ID: 4, URL: "https://git.example.net/a/b/issues/5"}}
	e, err := acme.item(i, []string{"acme.dep1.portfolio.work.project.control"})
	require.NoError(t, err)
	require.Equal(t, "acme.dep1.github.work.item.github-com-2", e.Parent)
	require.Equal(t, []string{"acme.dep1.github.work.item.git-example-net-4"}, e.BlockedBy)
}

// spec: work-entities / Observed work has one entity for each thing
func TestPortfolioIDsThatLookAlikeStayApart(t *testing.T) {
	seen := map[string]string{}
	for _, id := range []string{"a-b", "a b", "a.b", "A-B", "a--b", "-a-b-", "ロボット", "機体", "*", ">", strings.Repeat("long ", 60), strings.Repeat("long ", 61)} {
		entityID := acme.portfolioID(typeProject, id)
		require.NoError(t, semtypes.ValidateEntityID(entityID), id)
		require.Empty(t, seen[entityID], "%q and %q", id, seen[entityID])
		seen[entityID] = id
		require.Equal(t, entityID, acme.portfolioID(typeProject, id), "the same ID every time")
	}
	require.Regexp(t, `^acme\.dep1\.portfolio\.work\.project\.semteams-[0-9a-f]{16}$`, acme.portfolioID(typeProject, "semteams"))
}

// The lists are written by hand: a cost or a link to a goal or document has to
// be added here on purpose.
//
// spec: work-entities / Observed work has one entity for each thing
// spec: work-entities / A person can link two work entities
func TestWhatTheContractsAllow(t *testing.T) {
	source := []string{"dc.terms.title", "work.source.authority", "work.source.kind", "work.source.key"}
	want := map[string][]string{
		"semteams.work-program":    source,
		"semteams.work-project":    append([]string{"work.relation.part-of"}, source...),
		"semteams.work-item":       append([]string{"work.relation.part-of", "work.relation.parent", "work.relation.blocked-by", "work.source.url", "work.item.state"}, source...),
		"semteams.work-item-links": {"work.relation.part-of", "work.relation.parent", "work.relation.blocked-by"},
	}
	got := map[string][]string{}
	for _, c := range Contracts() {
		require.Empty(t, c.BirthPredicates)
		for _, g := range c.Groups {
			got[c.Name] = append(got[c.Name], g.Predicates...)
		}
	}
	require.Len(t, got, len(want))
	for name, predicates := range want {
		require.ElementsMatch(t, predicates, got[name], name)
	}
}
