package workgraph

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/c360studio/semteams/cmd/semteams/portfolio"
	"github.com/c360studio/semteams/cmd/semteams/tools/githubread"
)

// Interval is the pause between two passes.
const Interval = 10 * time.Minute

// State says how much of a source the last pass read and stored. Only Complete
// lets a reader take a missing entity for one that does not exist.
type State string

// The states of an observed source.
const (
	Pending  State = "pending" // no pass has ended since the start
	Complete State = "complete"
	Partial  State = "partial" // something was stored, and something was not
	Failed   State = "failed"
)

// Status is the state of the portfolio document or of one repository.
type Status struct {
	Repository     string     `json:"repository,omitempty"`
	State          State      `json:"state"`
	Reason         string     `json:"reason,omitempty"`
	LastCompleteAt *time.Time `json:"last_complete_at,omitempty"`
}

// Issues reads every issue of a repository page by page. A nil error means that
// every page was read.
type Issues interface {
	EachIssuePage(ctx context.Context, owner, name string, visit func(repository string, page []githubread.RepositoryIssue) error) error
}

// Config is what an Observer needs.
type Config struct {
	Org, Platform string
	// Portfolio is nil when no portfolio document is configured.
	Portfolio *portfolio.Portfolio
	// Issues is nil when no GitHub token is configured.
	Issues Issues
	// OffReason and NoIssuesReason are what a reader is told in those cases.
	OffReason, NoIssuesReason string
	Graph                     Graph
	Logger                    *slog.Logger
}

// Observer copies the portfolio and its issues into the graph. It adds and
// updates and never removes: what is gone from its source stays as last seen.
type Observer struct {
	cfg Config
	ids authority

	mu           sync.Mutex
	portfolio    Status
	repositories []Status

	stop context.CancelFunc
	done chan struct{}
}

// repository is one configured repository and the projects that list it.
type repository struct {
	portfolio.Repository
	projects []string
}

// NewObserver returns an observer that has read nothing yet.
func NewObserver(cfg Config) *Observer {
	o := &Observer{cfg: cfg, ids: authority{cfg.Org, cfg.Platform}, portfolio: Status{State: Pending}}
	for _, r := range o.configured() {
		o.repositories = append(o.repositories, Status{Repository: r.Slug(), State: Pending})
	}
	return o
}

// configured lists each repository once, with every project that lists it.
func (o *Observer) configured() []repository {
	if o.cfg.Portfolio == nil {
		return nil
	}
	var out []repository
	at := map[string]int{}
	for _, program := range o.cfg.Portfolio.Programs {
		for _, project := range program.Projects {
			for _, r := range project.Repositories {
				key := portfolio.RepositoryKey(r.Owner, r.Name)
				if _, seen := at[key]; !seen {
					at[key] = len(out)
					out = append(out, repository{Repository: r})
				}
				out[at[key]].projects = append(out[at[key]].projects, o.ids.portfolioID(typeProject, project.ID))
			}
		}
	}
	return out
}

// Start makes a pass now and another one each interval after the last has
// ended, until Stop is called or ctx ends. Without a portfolio it does nothing.
func (o *Observer) Start(ctx context.Context, interval time.Duration) {
	if o.cfg.Portfolio == nil {
		o.cfg.Logger.Info("work observation is off", slog.String("reason", o.cfg.OffReason))
		return
	}
	ctx, o.stop = context.WithCancel(ctx)
	o.done = make(chan struct{})
	go func() {
		defer close(o.done)
		for {
			o.Pass(ctx)
			select {
			case <-ctx.Done():
				return
			case <-time.After(interval):
			}
		}
	}()
}

// Stop ends the pass in progress and waits for it, at most until ctx ends.
func (o *Observer) Stop(ctx context.Context) error {
	if o.stop == nil {
		return nil
	}
	o.stop()
	select {
	case <-o.done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("stop work observation: %w", ctx.Err())
	}
}

// Pass reads and stores everything once: programs, projects, then issues, so
// that what a project or an issue is part of comes first.
func (o *Observer) Pass(ctx context.Context) {
	o.finish(ctx, &o.portfolio, o.observePortfolio(ctx))
	for i, r := range o.configured() {
		if ctx.Err() != nil {
			return
		}
		o.finish(ctx, &o.repositories[i], o.observeRepository(ctx, r))
	}
}

// outcome is what one pass did with one source.
type outcome struct {
	stored   int
	problems []error
}

// store puts one entity and notes the problem, which names the entity.
func (o *Observer) store(ctx context.Context, done *outcome, name string, e *Entity, err error) {
	if err == nil {
		err = e.Validate()
	}
	if err == nil {
		e.WroteAt = time.Now().UTC()
		err = put(ctx, o.cfg.Graph, e)
	}
	if err != nil {
		done.problems = append(done.problems, fmt.Errorf("%s: %w", name, err))
		return
	}
	done.stored++
}

func (o *Observer) observePortfolio(ctx context.Context) outcome {
	var done outcome
	for _, program := range o.cfg.Portfolio.Programs {
		e := o.ids.portfolioEntity(typeProgram, program.ID, program.Name)
		o.store(ctx, &done, e.Key, e, nil)
	}
	for _, program := range o.cfg.Portfolio.Programs {
		for _, project := range program.Projects {
			e := o.ids.portfolioEntity(typeProject, project.ID, project.Name, o.ids.portfolioID(typeProgram, program.ID))
			o.store(ctx, &done, e.Key, e, nil)
		}
	}
	return done
}

func (o *Observer) observeRepository(ctx context.Context, r repository) outcome {
	if o.cfg.Issues == nil {
		return outcome{problems: []error{errors.New(o.cfg.NoIssuesReason)}}
	}
	var done outcome
	configured := portfolio.RepositoryKey(r.Owner, r.Name)
	err := o.cfg.Issues.EachIssuePage(ctx, r.Owner, r.Name, func(current string, page []githubread.RepositoryIssue) error {
		// GitHub also answers to the old name of a renamed repository. Storing under
		// it would let two entries for one repository overwrite each other's projects.
		if current = strings.ToLower(current); current != configured {
			return fmt.Errorf("the portfolio lists %s, and GitHub answers as %s: put the new name in the portfolio document", configured, current)
		}
		for _, issue := range page {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			e, err := o.ids.item(issue, r.projects)
			name := fmt.Sprintf("%s#%d", configured, issue.Number)
			o.store(ctx, &done, name, e, err)
			if issue.RelationsMissing {
				done.problems = append(done.problems, fmt.Errorf("%s: GitHub did not list all its blockers", name))
			}
		}
		return nil
	})
	if err != nil {
		done.problems = append([]error{err}, done.problems...)
	}
	return done
}

// finish records what a pass did. A pass cut short by a stop says nothing about
// the source.
func (o *Observer) finish(ctx context.Context, status *Status, done outcome) {
	if ctx.Err() != nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	before := *status
	status.Reason = ""
	switch {
	case len(done.problems) == 0:
		now := time.Now().UTC()
		status.State, status.LastCompleteAt = Complete, &now
	case done.stored > 0:
		status.State = Partial
	default:
		status.State = Failed
	}
	if n := len(done.problems); n > 0 {
		status.Reason = done.problems[0].Error()
		if n > 1 {
			status.Reason += fmt.Sprintf(" (and %d more)", n-1)
		}
	}
	if before.State == status.State && before.Reason == status.Reason {
		return
	}
	name := status.Repository
	if name == "" {
		name = "portfolio document"
	}
	level := slog.LevelInfo
	if status.State != Complete {
		level = slog.LevelWarn
	}
	o.cfg.Logger.Log(ctx, level, "work observation", slog.String("source", name), slog.String("state", string(status.State)),
		slog.Int("stored", done.stored), slog.String("reason", status.Reason))
}

// report is the answer of GET /work-graph/observation.
type report struct {
	Observation  string   `json:"observation"` // on or off
	Reason       string   `json:"reason,omitempty"`
	Portfolio    *Status  `json:"portfolio,omitempty"`
	Repositories []Status `json:"repositories,omitempty"`
}

func (o *Observer) report() report {
	if o.cfg.Portfolio == nil {
		return report{Observation: "off", Reason: o.cfg.OffReason}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	document := o.portfolio
	return report{Observation: "on", Portfolio: &document, Repositories: slices.Clone(o.repositories)}
}
