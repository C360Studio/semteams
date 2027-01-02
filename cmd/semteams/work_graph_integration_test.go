//go:build integration

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/pkg/projection"
	"github.com/c360studio/semengine/types"
	"github.com/stretchr/testify/require"

	"github.com/c360studio/semteams/cmd/semteams/signin"
	"github.com/c360studio/semteams/cmd/semteams/workgraph"
	agenticdispatch "github.com/c360studio/semteams/internal/agentic/dispatch"
)

// gitHub is a stand-in for GitHub's GraphQL that serves two issues a page.
type gitHub struct {
	server  *httptest.Server
	mu      sync.Mutex
	issues  map[string][]map[string]any // by owner/name in lower case
	renamed map[string]string
	status  map[string]int  // by owner/name and page, such as org/control?2
	errors  map[string]bool // the same: the answer holds the issues and an error
	asked   int
}

func startGitHub(t *testing.T) *gitHub {
	g := &gitHub{issues: map[string][]map[string]any{}, renamed: map[string]string{}, status: map[string]int{}, errors: map[string]bool{}}
	g.server = httptest.NewServer(http.HandlerFunc(g.serve))
	t.Cleanup(g.server.Close)
	return g
}

func (g *gitHub) serve(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.asked++
	var question struct {
		Variables struct{ Owner, Name, After string }
	}
	if err := json.NewDecoder(r.Body).Decode(&question); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	name := strings.ToLower(question.Variables.Owner + "/" + question.Variables.Name)
	if now, moved := g.renamed[name]; moved {
		name = now
	}
	page := 1
	_, _ = fmt.Sscan(question.Variables.After, &page)
	at := fmt.Sprintf("%s?%d", name, page)
	if status := g.status[at]; status != 0 {
		w.WriteHeader(status)
		return
	}
	all := g.issues[name]
	from, to := min(2*(page-1), len(all)), min(2*page, len(all))
	answer := map[string]any{"data": map[string]any{"repository": map[string]any{
		"nameWithOwner": name,
		"issues": map[string]any{
			"pageInfo": map[string]any{"hasNextPage": to < len(all), "endCursor": fmt.Sprint(page + 1)}, "nodes": append([]map[string]any{}, all[from:to]...),
		},
	}}}
	if g.errors[at] {
		answer["errors"] = []map[string]any{{"message": "Something went wrong"}}
	}
	_ = json.NewEncoder(w).Encode(answer)
}

func (g *gitHub) change(edit func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	edit()
}

func ghIssue(id int, repository string, number int, title string) map[string]any {
	issue := ghRef(id, repository, number)
	issue["number"], issue["title"], issue["state"] = number, title, "OPEN"
	relate(issue, nil)
	return issue
}

func ghRef(id int, repository string, number int) map[string]any {
	return map[string]any{"fullDatabaseId": fmt.Sprint(id), "url": fmt.Sprintf("https://github.com/%s/issues/%d", repository, number)}
}

// relate gives an issue its parent, which may be nil, and its blockers.
func relate(issue, parent map[string]any, blockers ...map[string]any) {
	issue["parent"] = parent
	issue["blockedBy"] = map[string]any{"totalCount": len(blockers), "nodes": append([]map[string]any{}, blockers...)}
}

// observe makes one pass as the product composes it and returns the observer.
func observe(t *testing.T, rig *ruleRig, g workgraph.Graph) *workgraph.Observer {
	t.Helper()
	observer, err := newWorkObserver(types.PlatformMeta{Org: rig.org, Platform: rig.platform}, g, quietLogger())
	require.NoError(t, err)
	observer.Pass(rig.ctx)
	return observer
}

type sourceState struct {
	Repository     string     `json:"repository"`
	State          string     `json:"state"`
	Reason         string     `json:"reason"`
	LastCompleteAt *time.Time `json:"last_complete_at"`
}

// states returns the portfolio's state under "" and each repository's by name.
func states(t *testing.T, observer *workgraph.Observer) map[string]sourceState {
	t.Helper()
	var body struct {
		Portfolio    sourceState
		Repositories []sourceState
	}
	require.NoError(t, json.Unmarshal([]byte(observation(t, observer)), &body))
	out := map[string]sourceState{"": body.Portfolio}
	for _, s := range body.Repositories {
		out[s.Repository] = s
	}
	return out
}

// workID finds an entity by its key through the stored statements, as an
// operator does with GET /graph/triples.
func workIDs(t *testing.T, rig *ruleRig, key string) []string {
	t.Helper()
	js, err := rig.broker.Client.JetStream()
	require.NoError(t, err)
	bucket, err := js.KeyValue(rig.ctx, graph.BucketEntityStates)
	require.NoError(t, err)
	keys, err := bucket.Keys(rig.ctx)
	require.NoError(t, err)
	var out []string
	for _, id := range keys {
		if strings.Contains(id, ".work.") && slices.Contains(rig.values(id, "work.source.key"), key) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

func workID(t *testing.T, rig *ruleRig, key string) string {
	t.Helper()
	ids := workIDs(t, rig, key)
	require.Len(t, ids, 1, key)
	return ids[0]
}

const roverPortfolio = `{"programs":[{"id":"rover","name":"Rover","projects":[
	{"id":"chassis","name":"Chassis","repositories":[{"owner":"Org","name":"Control"}]},
	{"id":"software","name":"Software","repositories":[{"owner":"org","name":"control"},{"owner":"org","name":"parts"}]}]}]}`

// spec: work-entities / Observed work has one entity for each thing
// spec: work-entities / A failed observation is never shown as no work
func TestThePortfolioIsObserved(t *testing.T) {
	rig := startRuleRig(t, []string{"research/09-loop-failed-run-outcome.json"}, nil)
	gh := startGitHub(t)
	gh.issues["org/control"] = []map[string]any{
		ghIssue(11, "Org/Control", 1, "Motor driver"), ghIssue(12, "Org/Control", 2, "Brake"), ghIssue(14, "Org/Control", 4, "Lamp"),
	}
	gh.issues["org/parts"] = []map[string]any{ghIssue(21, "org/parts", 1, "Buy motors")}
	setWorkEnv(t, roverPortfolio, "token", gh.server.URL)

	observer := observe(t, rig, rig.rt.mutation)
	for name, s := range states(t, observer) {
		require.Equal(t, "complete", s.State, name)
		require.NotNil(t, s.LastCompleteAt, name)
	}
	program, chassis, software := workID(t, rig, "program:rover"), workID(t, rig, "project:chassis"), workID(t, rig, "project:software")
	motor, brake, lamp := workID(t, rig, "org/control#1"), workID(t, rig, "org/control#2"), workID(t, rig, "org/control#4")
	buy := workID(t, rig, "org/parts#1")
	facts := func(id string) map[string][]any { return personFacts(rig, id) }
	require.Equal(t, map[string][]any{
		"dc.terms.title": {"Rover"}, "work.source.authority": {"observed"}, "work.source.kind": {"portfolio"}, "work.source.key": {"program:rover"},
	}, facts(program))
	require.Equal(t, map[string][]any{
		"dc.terms.title": {"Chassis"}, "work.source.authority": {"observed"}, "work.source.kind": {"portfolio"},
		"work.source.key": {"project:chassis"}, "work.relation.part-of": {program},
	}, facts(chassis))
	motorFacts := map[string][]any{
		"dc.terms.title": {"Motor driver"}, "work.source.authority": {"observed"}, "work.source.kind": {"github"},
		"work.source.key": {"org/control#1"}, "work.source.url": {"https://github.com/Org/Control/issues/1"},
		"work.item.state": {"open"}, "work.relation.part-of": {chassis, software},
	}
	require.Equal(t, motorFacts, facts(motor))
	require.Equal(t, []string{software}, rig.values(buy, "work.relation.part-of"))

	// Again after a restart: the same entities, and nothing is written.
	all := []string{program, chassis, software, motor, brake, lamp, buy}
	revisions := func() (out []uint64) {
		for _, id := range all {
			out = append(out, rig.read(id).KVRevision)
		}
		return out
	}
	before := revisions()
	rig.restart()
	observer = observe(t, rig, rig.rt.mutation)
	require.Equal(t, before, revisions())
	require.Equal(t, motor, workID(t, rig, "org/control#1"))

	// An issue changes: its entity has the new values only, and the value that
	// did not change keeps its time.
	authority := rig.read(motor).Entity.GetTriple("work.source.authority").Timestamp
	gh.change(func() {
		gh.issues["org/control"][0]["title"], gh.issues["org/control"][0]["state"] = "Motor driver v2", "CLOSED"
	})
	observer.Pass(rig.ctx)
	motorFacts["dc.terms.title"], motorFacts["work.item.state"] = []any{"Motor driver v2"}, []any{"closed"}
	require.Equal(t, sortedFacts(motorFacts), sortedFacts(facts(motor)))
	require.Equal(t, authority, rig.read(motor).Entity.GetTriple("work.source.authority").Timestamp)
	require.Equal(t, before[4], rig.read(brake).KVRevision)

	// The second page fails: page one is updated, page two stays, and the other
	// repository is read.
	completed := states(t, observer)["Org/Control"].LastCompleteAt
	gh.change(func() {
		gh.status["org/control?2"] = http.StatusInternalServerError
		gh.issues["org/control"][1]["title"] = "Brake v2"
		gh.issues["org/parts"][0]["title"] = "Buy two motors"
	})
	observer.Pass(rig.ctx)
	state := states(t, observer)["Org/Control"]
	require.Equal(t, "partial", state.State)
	require.Contains(t, state.Reason, "500")
	require.Equal(t, completed, state.LastCompleteAt)
	require.Equal(t, []string{"Brake v2"}, rig.values(brake, "dc.terms.title"))
	require.Equal(t, []string{"Lamp"}, rig.values(lamp, "dc.terms.title"))
	require.Equal(t, "complete", states(t, observer)["org/parts"].State)
	require.Equal(t, []string{"Buy two motors"}, rig.values(buy, "dc.terms.title"))

	// GitHub refuses: failed, and everything is still there.
	gh.change(func() { gh.status["org/control?1"] = http.StatusForbidden })
	observer.Pass(rig.ctx)
	state = states(t, observer)["Org/Control"]
	require.Equal(t, "failed", state.State)
	require.Contains(t, state.Reason, "403")
	require.Equal(t, completed, state.LastCompleteAt)
	require.Equal(t, motor, workID(t, rig, "org/control#1"))

	// One issue cannot be stored: the others are, and the state names it.
	gh.change(func() {
		clear(gh.status)
		gh.issues["org/control"][0]["title"] = ""
		gh.issues["org/control"][2]["title"] = "Lamp v2"
	})
	observer.Pass(rig.ctx)
	state = states(t, observer)["Org/Control"]
	require.Equal(t, "partial", state.State)
	require.Contains(t, state.Reason, "org/control#1")
	require.Equal(t, []string{"Lamp v2"}, rig.values(lamp, "dc.terms.title"))
	require.Equal(t, []string{"Motor driver v2"}, rig.values(motor, "dc.terms.title"))

	// A lost graph is built again with the same IDs.
	gh.change(func() { gh.issues["org/control"][0]["title"] = "Motor driver v2" })
	for _, id := range all {
		_, err := rig.rt.mutation.Delete(rig.ctx, projection.DeleteMutation{EntityID: id, ExpectedRevision: rig.read(id).KVRevision})
		require.NoError(t, err)
	}
	observer.Pass(rig.ctx)
	require.Equal(t, "complete", states(t, observer)["Org/Control"].State)
	require.Equal(t, sortedFacts(motorFacts), sortedFacts(facts(motor)))
	require.Equal(t, all, []string{
		workID(t, rig, "program:rover"), workID(t, rig, "project:chassis"), workID(t, rig, "project:software"), workID(t, rig, "org/control#1"),
		workID(t, rig, "org/control#2"), workID(t, rig, "org/control#4"), workID(t, rig, "org/parts#1"),
	})

	// The graph cannot store one project: the document is partial.
	observer = observe(t, rig, refusingGraph{rig.rt.mutation, chassis})
	state = states(t, observer)[""]
	require.Equal(t, "partial", state.State)
	require.Contains(t, state.Reason, "project:chassis")

	// Without a token GitHub is not asked.
	asked := gh.asked
	setWorkEnv(t, roverPortfolio, "", gh.server.URL)
	observer = observe(t, rig, rig.rt.mutation)
	require.Equal(t, asked, gh.asked)
	require.Equal(t, "complete", states(t, observer)[""].State)
	require.Equal(t, "failed", states(t, observer)["org/parts"].State)
	require.Contains(t, states(t, observer)["org/parts"].Reason, "SEMTEAMS_GITHUB_TOKEN")
}

func sortedFacts(facts map[string][]any) map[string][]string {
	out := map[string][]string{}
	for predicate, values := range facts {
		for _, v := range values {
			out[predicate] = append(out[predicate], fmt.Sprint(v))
		}
		slices.Sort(out[predicate])
	}
	return out
}

// refusingGraph fails every read of one entity.
type refusingGraph struct {
	workgraph.Graph
	id string
}

func (g refusingGraph) ReadAuthoritative(ctx context.Context, id string) (*graph.ExactEntity, error) {
	if id == g.id {
		return nil, errors.New("refused")
	}
	return g.Graph.ReadAuthoritative(ctx, id)
}

// racingGraph lets another write in before the first reconcile.
type racingGraph struct {
	workgraph.Graph
	first sync.Once
	other func()
}

func (g *racingGraph) Reconcile(ctx context.Context, request projection.ReconcileMutation) (projection.MutationReceipt, error) {
	g.first.Do(g.other)
	return g.Graph.Reconcile(ctx, request)
}

// sendLink sends one request as person and returns the status and the body.
func sendLink(rig *ruleRig, observer *workgraph.Observer, method, person, from, relation, to string) (int, map[string]any) {
	body := fmt.Sprintf(`{"from":%q,"relation":%q,"to":%q}`, from, relation, to)
	r := httptest.NewRequestWithContext(rig.ctx, method, "/work-graph/links", strings.NewReader(body))
	if person != "" {
		r = r.WithContext(agenticdispatch.WithIdentity(r.Context(), fmt.Sprintf("%s.%s.semteams.work.person.%s", rig.org, rig.platform, person)))
	}
	rec := httptest.NewRecorder()
	observer.Routes().ServeHTTP(rec, r)
	answer := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &answer)
	return rec.Code, answer
}

// links returns the people's links of an item, as source, relation and target.
func links(rig *ruleRig, id string) map[string]time.Time {
	out := map[string]time.Time{}
	for _, tr := range rig.read(id).Entity.Triples {
		if strings.HasPrefix(tr.Source, "operator:") {
			out[fmt.Sprintf("%s %s %v", tr.Source, tr.Predicate, tr.Object)] = tr.Timestamp
		}
	}
	return out
}

// The observation's relations are checked by source, apart from people's.
//
// spec: work-entities / An item has the parent and blockers that GitHub reports
func TestParentsAndBlockersAreObserved(t *testing.T) {
	rig := startRuleRig(t, []string{"research/09-loop-failed-run-outcome.json"}, nil)
	gh := startGitHub(t)
	// Chassis is read first and points at Parts, which is not stored yet.
	gh.issues["org/chassis"] = []map[string]any{ghIssue(1, "org/chassis", 1, "Frame"), ghIssue(2, "org/chassis", 2, "Axle"), ghIssue(3, "org/chassis", 3, "Seat")}
	gh.issues["org/parts"] = []map[string]any{ghIssue(21, "org/parts", 1, "Order everything"), ghIssue(22, "org/parts", 2, "Buy steel")}
	frame := gh.issues["org/chassis"][0]
	relate(frame, ghRef(21, "org/parts", 1), ghRef(2, "org/chassis", 2), ghRef(22, "org/parts", 2))
	relate(gh.issues["org/chassis"][2], nil, ghRef(99, "else/where", 5))
	portfolio := func(more string) string {
		return `{"programs":[{"id":"rover","name":"Rover","projects":[{"id":"chassis","name":"Chassis","repositories":[
			{"owner":"org","name":"chassis"},{"owner":"org","name":"parts"}` + more + `]}]}]}`
	}
	setWorkEnv(t, portfolio(""), "token", gh.server.URL)
	observer := observe(t, rig, rig.rt.mutation)
	for name, s := range states(t, observer) {
		require.Equal(t, "complete", s.State, "%s: %s", name, s.Reason)
	}
	item := func(id int) string {
		return fmt.Sprintf("%s.%s.github.work.item.github-com-%d", rig.org, rig.platform, id)
	}
	// relations gives the parent and the blockers that source states.
	relations := func(id, source string) (out []string) {
		for _, tr := range rig.read(id).Entity.Triples {
			if tr.Source == source && (tr.Predicate == "work.relation.parent" || tr.Predicate == "work.relation.blocked-by") {
				out = append(out, fmt.Sprintf("%s %v", strings.TrimPrefix(tr.Predicate, "work.relation."), tr.Object))
			}
		}
		slices.Sort(out)
		return out
	}
	observed := func(id int) []string { return relations(item(id), "observed:github") }

	all := []string{"blocked-by " + item(2), "blocked-by " + item(22), "parent " + item(21)}
	require.Equal(t, all, observed(1))
	for _, key := range []string{"org/chassis#2", "org/parts#1", "org/parts#2"} {
		workID(t, rig, key) // every target is a stored item
	}
	// Outside the portfolio: the ID is there, and no entity has it.
	require.Equal(t, []string{"blocked-by " + item(99)}, observed(3))
	require.Empty(t, workIDs(t, rig, "else/where#5"))

	// Nothing changed, so nothing is written.
	revision := rig.read(item(1)).KVRevision
	observer.Pass(rig.ctx)
	require.Equal(t, revision, rig.read(item(1)).KVRevision)

	// An answer with an error is not used, though it holds issues without relations.
	gh.change(func() {
		relate(frame, nil)
		frame["title"] = "Frame v2"
		gh.errors["org/chassis?1"] = true
	})
	observer.Pass(rig.ctx)
	require.Equal(t, all, observed(1))
	require.Equal(t, []string{"Frame"}, rig.values(item(1), "dc.terms.title"))
	state := states(t, observer)["org/chassis"]
	require.Equal(t, "failed", state.State)
	require.Contains(t, state.Reason, "Something went wrong")

	// Nor is an answer that lacks a relation field, though it has no error in it.
	completed := states(t, observer)["org/chassis"].LastCompleteAt
	require.NotNil(t, completed)
	for _, field := range []string{"parent", "blockedBy"} {
		gh.change(func() {
			clear(gh.errors)
			relate(frame, nil)
			delete(frame, field)
		})
		observer.Pass(rig.ctx)
		require.Equal(t, all, observed(1), field)
		state = states(t, observer)["org/chassis"]
		require.Equal(t, "failed", state.State, field)
		require.Equal(t, completed, state.LastCompleteAt, field)
	}

	// A short list adds and keeps, the parent too; the rest of the issue is updated.
	gh.change(func() {
		relate(frame, nil, ghRef(3, "org/chassis", 3))
		frame["blockedBy"].(map[string]any)["totalCount"] = 3
	})
	observer.Pass(rig.ctx)
	require.Equal(t, completed, states(t, observer)["org/chassis"].LastCompleteAt)
	require.Equal(t, []string{"blocked-by " + item(2), "blocked-by " + item(22), "blocked-by " + item(3), "parent " + item(21)}, observed(1))
	require.Equal(t, []string{"Frame v2"}, rig.values(item(1), "dc.terms.title"))
	state = states(t, observer)["org/chassis"]
	require.Equal(t, "partial", state.State)
	require.Contains(t, state.Reason, "org/chassis#1")

	// Ada states two of the relations too. GitHub drops all but one blocker.
	for _, to := range []int{2, 22} {
		status, _ := sendLink(rig, observer, http.MethodPost, "ada", item(1), "blocked-by", item(to))
		require.Equal(t, http.StatusOK, status)
	}
	made := links(rig, item(1))
	gh.change(func() { relate(frame, nil, ghRef(22, "org/parts", 2)) })
	observer.Pass(rig.ctx)
	require.Equal(t, "complete", states(t, observer)["org/chassis"].State)
	require.Equal(t, []string{"blocked-by " + item(22)}, observed(1))
	require.Equal(t, made, links(rig, item(1)))
	// Ada takes hers back, and the observation's stays.
	status, _ := sendLink(rig, observer, http.MethodDelete, "ada", item(1), "blocked-by", item(22))
	require.Equal(t, http.StatusNoContent, status)
	require.Equal(t, []string{"blocked-by " + item(22)}, observed(1))
	require.Equal(t, []string{"blocked-by " + item(2)}, relations(item(1), "operator:ada"))

	// The portfolio takes in the other repository: the same ID is an item now.
	gh.change(func() { gh.issues["else/where"] = []map[string]any{ghIssue(99, "else/where", 5, "Wheels")} })
	setWorkEnv(t, portfolio(`,{"owner":"else","name":"where"}`), "token", gh.server.URL)
	observe(t, rig, rig.rt.mutation)
	require.Equal(t, item(99), workID(t, rig, "else/where#5"))
	require.Equal(t, []string{"blocked-by " + item(99)}, observed(3))
}

// spec: work-entities / A person can link two work entities
// spec: work-entities / Observed work has one entity for each thing
func TestPeopleLinkWorkItems(t *testing.T) {
	rig := startRuleRig(t, []string{"research/09-loop-failed-run-outcome.json"}, nil)
	gh := startGitHub(t)
	gh.issues["org/old"] = []map[string]any{ghIssue(7001, "org/old", 7, "Motor driver"), ghIssue(7002, "org/old", 8, "Brake")}
	gh.issues["org/parts"] = []map[string]any{
		ghIssue(21, "org/parts", 1, "Buy motors"), ghIssue(22, "org/parts", 2, "Buy wire"), ghIssue(23, "org/parts", 3, "Buy lamps"),
	}
	portfolio := func(repository string) string {
		return fmt.Sprintf(`{"programs":[{"id":"rover","name":"Rover","projects":[
			{"id":"control","name":"Control","repositories":[{"owner":"org","name":%q}]},
			{"id":"parts","name":"Parts","repositories":[{"owner":"org","name":"parts"}]}]}]}`, repository)
	}
	setWorkEnv(t, portfolio("old"), "token", gh.server.URL)
	observer := observe(t, rig, rig.rt.mutation)
	motor, brake := workID(t, rig, "org/old#7"), workID(t, rig, "org/old#8")
	buy, wire, lamps := workID(t, rig, "org/parts#1"), workID(t, rig, "org/parts#2"), workID(t, rig, "org/parts#3")
	program, control, parts := workID(t, rig, "program:rover"), workID(t, rig, "project:control"), workID(t, rig, "project:parts")
	settings := &signin.Settings{People: []signin.Person{{ID: "ada", Name: "Ada"}}}
	require.NoError(t, signin.New(settings, rig.org, rig.platform, quietLogger()).WritePeople(rig.ctx, rig.rt.mutation))
	ada := fmt.Sprintf("%s.%s.semteams.work.person.ada", rig.org, rig.platform)

	// Every relation between every pair of stored types. Exactly three fit.
	ends := map[string]string{"item": wire, "other item": lamps, "project": control, "program": program, "person": ada}
	var accepted []string
	for _, relation := range []string{"part-of", "parent", "blocked-by", "assigned-to", "serves", "about", "evidenced-by", "work.cost.currency", "work.relation.parent", ""} {
		for fromType, from := range ends {
			for toType, to := range ends {
				status, answer := sendLink(rig, observer, http.MethodPost, "ada", from, relation, to)
				switch status {
				case http.StatusOK:
					accepted = append(accepted, fromType+" "+relation+" "+toType)
				default:
					require.Equal(t, http.StatusBadRequest, status, "%s %s %s", from, relation, to)
					require.NotEmpty(t, answer["error"])
				}
			}
		}
	}
	require.ElementsMatch(t, []string{
		"item part-of project", "other item part-of project", "item parent other item", "other item parent item",
		"item blocked-by other item", "other item blocked-by item",
	}, accepted)
	for _, id := range []string{program, control, ada} {
		require.Empty(t, links(rig, id))
	}

	// Other refusals store nothing.
	// The ID that SemEngine gives a type's container; the rig stores it as another type.
	container := fmt.Sprintf("%s.%s.github.work.item.group", rig.org, rig.platform)
	rig.seed(container, map[string]any{"entity.type.class": "hierarchy.container"})
	absent := fmt.Sprintf("%s.%s.github.work.item.github-com-999", rig.org, rig.platform)
	for name, tc := range map[string]struct {
		from, to string
		status   int
	}{
		"to is not stored":    {motor, absent, http.StatusNotFound},
		"from is not stored":  {absent, motor, http.StatusNotFound},
		"to is a container":   {motor, container, http.StatusNotFound},
		"a key":               {motor, "org/parts#1", http.StatusBadRequest},
		"from is a container": {container, motor, http.StatusNotFound},
	} {
		for _, method := range []string{http.MethodPost, http.MethodDelete} {
			status, answer := sendLink(rig, observer, method, "ada", tc.from, "blocked-by", tc.to)
			require.Equal(t, tc.status, status, "%s %s", method, name)
			require.NotEmpty(t, answer["error"], "%s %s", method, name)
		}
	}
	require.Empty(t, links(rig, motor))
	status, _ := sendLink(rig, observer, http.MethodPost, "", motor, "blocked-by", buy)
	require.Equal(t, http.StatusUnauthorized, status)

	// Repeating keeps the first time.
	status, answer := sendLink(rig, observer, http.MethodPost, "ada", motor, "blocked-by", buy)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "ada", answer["asserted_by"])
	blockedByBuy := "operator:ada work.relation.blocked-by " + buy
	made := links(rig, motor)[blockedByBuy]
	require.False(t, made.IsZero())
	revision := rig.read(motor).KVRevision
	status, answer = sendLink(rig, observer, http.MethodPost, "ada", motor, "blocked-by", buy)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, made.Format(time.RFC3339Nano), answer["asserted_at"])
	require.Equal(t, revision, rig.read(motor).KVRevision)

	// Two people state one link, and one takes theirs back, twice.
	for _, method := range []string{http.MethodPost, http.MethodDelete, http.MethodDelete} {
		status, _ = sendLink(rig, observer, method, "bo", motor, "blocked-by", buy)
		require.Less(t, status, 300, method)
	}
	require.Equal(t, map[string]time.Time{blockedByBuy: made}, links(rig, motor))
	// Nobody takes back what the observation states.
	status, _ = sendLink(rig, observer, http.MethodDelete, "bo", motor, "part-of", control)
	require.Equal(t, http.StatusNoContent, status)
	require.Equal(t, []string{control}, rig.values(motor, "work.relation.part-of"))

	// One of several: the others stay, with their time.
	for _, step := range [][2]string{{http.MethodPost, wire}, {http.MethodPost, lamps}, {http.MethodDelete, wire}} {
		status, _ = sendLink(rig, observer, step[0], "ada", motor, "blocked-by", step[1])
		require.Less(t, status, 300)
	}
	status, _ = sendLink(rig, observer, http.MethodPost, "ada", motor, "part-of", parts)
	require.Equal(t, http.StatusOK, status)
	want := links(rig, motor)
	require.Len(t, want, 3)
	require.Equal(t, made, want[blockedByBuy])
	require.Contains(t, want, "operator:ada work.relation.blocked-by "+lamps)
	require.Contains(t, want, "operator:ada work.relation.part-of "+parts)

	// The issue changes: the links outlive the next observation.
	gh.change(func() { gh.issues["org/old"][0]["title"] = "Motor driver v2" })
	observer.Pass(rig.ctx)
	require.Equal(t, []string{"Motor driver v2"}, rig.values(motor, "dc.terms.title"))
	require.Equal(t, want, links(rig, motor))

	// A link and an observation at one moment, each losing the race once.
	gh.change(func() { gh.issues["org/old"][1]["title"] = "Brake v2" })
	racing := observe(t, rig, &racingGraph{Graph: rig.rt.mutation, other: func() {
		status, _ := sendLink(rig, observer, http.MethodPost, "ada", brake, "blocked-by", wire)
		require.Equal(t, http.StatusOK, status)
	}})
	require.Equal(t, "complete", states(t, racing)["org/old"].State)
	gh.change(func() { gh.issues["org/old"][1]["title"] = "Brake v3" })
	setWorkEnv(t, portfolio("old"), "token", gh.server.URL)
	late, err := newWorkObserver(types.PlatformMeta{Org: rig.org, Platform: rig.platform},
		&racingGraph{Graph: rig.rt.mutation, other: func() { observer.Pass(rig.ctx) }}, quietLogger())
	require.NoError(t, err)
	status, _ = sendLink(rig, late, http.MethodPost, "ada", brake, "blocked-by", lamps)
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, []string{"Brake v3"}, rig.values(brake, "dc.terms.title"))
	require.ElementsMatch(t, []string{wire, lamps}, rig.values(brake, "work.relation.blocked-by"))

	// The graph does not answer: not "an end is missing".
	deaf, err := newWorkObserver(types.PlatformMeta{Org: rig.org, Platform: rig.platform}, deafGraph{}, quietLogger())
	require.NoError(t, err)
	for _, method := range []string{http.MethodPost, http.MethodDelete} {
		status, answer = sendLink(rig, deaf, method, "ada", motor, "blocked-by", buy)
		require.Equal(t, http.StatusServiceUnavailable, status, method)
		require.Contains(t, answer["error"], "send the same request again", method)
	}

	// The repository is renamed. Under the old name nothing changes.
	gh.change(func() {
		gh.renamed["org/old"] = "org/new"
		gh.issues["org/new"] = []map[string]any{ghIssue(7001, "org/new", 7, "Motor driver v3"), ghIssue(7002, "org/new", 8, "Brake v3")}
	})
	revision = rig.read(motor).KVRevision
	observer.Pass(rig.ctx)
	state := states(t, observer)["org/old"]
	require.Equal(t, "failed", state.State)
	require.Contains(t, state.Reason, "org/old")
	require.Contains(t, state.Reason, "org/new")
	require.Equal(t, revision, rig.read(motor).KVRevision)

	// The portfolio gets the new name, and SemTeams restarts.
	rig.restart()
	setWorkEnv(t, portfolio("new"), "token", gh.server.URL)
	observer = observe(t, rig, rig.rt.mutation)
	require.Equal(t, "complete", states(t, observer)["org/new"].State)
	require.Equal(t, motor, workID(t, rig, "org/new#7"))
	require.Empty(t, workIDs(t, rig, "org/old#7"))
	require.Equal(t, []string{"https://github.com/org/new/issues/7"}, rig.values(motor, "work.source.url"))
	require.Equal(t, want, links(rig, motor))

	// Another issue takes the old address.
	gh.change(func() {
		delete(gh.renamed, "org/old")
		gh.issues["org/old"] = []map[string]any{ghIssue(8001, "org/old", 7, "Unrelated")}
	})
	setWorkEnv(t, portfolio("old"), "token", gh.server.URL)
	observe(t, rig, rig.rt.mutation)
	stranger := workID(t, rig, "org/old#7")
	require.NotEqual(t, motor, stranger)
	require.Empty(t, links(rig, stranger))
	require.Equal(t, want, links(rig, motor))

	// The portfolio moves to another server, whose name looks like the first one's
	// when dots and hyphens are not told apart, and whose issue has the same ID.
	onServer := func(host, title string) string {
		t.Helper()
		gh.change(func() {
			moved := ghIssue(42, "org/old", 9, title)
			moved["url"] = "https://" + host + "/org/old/issues/9"
			gh.issues["org/old"] = []map[string]any{moved}
		})
		require.Equal(t, "complete", states(t, observe(t, rig, rig.rt.mutation))["org/old"].State)
		ids := workIDs(t, rig, "org/old#9")
		return ids[slices.IndexFunc(ids, func(id string) bool { return rig.values(id, "dc.terms.title")[0] == title })]
	}
	first := onServer("git.lab.example.com", "On the first server")
	status, _ = sendLink(rig, observer, http.MethodPost, "ada", first, "parent", buy)
	require.Equal(t, http.StatusOK, status)
	second := onServer("git-lab.example.com", "On the second server")
	require.NotEqual(t, first, second)
	require.Empty(t, links(rig, second))
	require.Equal(t, []string{"On the first server"}, rig.values(first, "dc.terms.title"))

	// Through the product's middleware the caller is who sign-in says.
	off, err := signin.Load("off", "", "")
	require.NoError(t, err)
	var chain http.Handler = http.NotFoundHandler()
	middleware := productMiddleware(signin.New(off, rig.org, rig.platform, quietLogger()), nil, observer.Routes(), quietLogger())
	for i := len(middleware) - 1; i >= 0; i-- {
		chain = middleware[i](chain)
	}
	r := httptest.NewRequestWithContext(rig.ctx, http.MethodPost, "/work-graph/links",
		strings.NewReader(fmt.Sprintf(`{"from":%q,"relation":"parent","to":%q}`, stranger, buy)))
	r.Header.Set("X-User-Id", "someone")
	rec := httptest.NewRecorder()
	chain.ServeHTTP(rec, r)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Contains(t, links(rig, stranger), "operator:local-operator work.relation.parent "+buy)

	// The client itself refuses a cost.
	_, err = rig.rt.mutation.Reconcile(rig.ctx, projection.ReconcileMutation{
		Contract: "semteams.work-item", Group: "observed", EntityID: motor,
		Desired:  []message.Triple{{Subject: motor, Predicate: "work.cost.currency", Object: "USD"}},
		Metadata: projection.MutationMetadata{Source: "observed:github", Timestamp: time.Now()},
	})
	require.ErrorContains(t, err, "work.cost.currency")
}
