package workgraph

import (
	"context"
	"errors"
	"slices"

	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/pkg/projection"
	"github.com/google/uuid"

	"github.com/c360studio/semteams/cmd/semteams/vocab"
)

// maxAttempts bounds the retries of a write that met another write.
const maxAttempts = 5

// Graph is the part of the graph mutation client that this package uses.
type Graph interface {
	ReadAuthoritative(ctx context.Context, entityID string) (*graph.ExactEntity, error)
	Create(ctx context.Context, request projection.CreateMutation) (projection.MutationReceipt, error)
	Reconcile(ctx context.Context, request projection.ReconcileMutation) (projection.MutationReceipt, error)
}

func failedAs(err error, kind projection.MutationErrorKind) bool {
	var failure *projection.MutationError
	return errors.As(err, &failure) && failure.Kind == kind
}

// put stores an observed entity. Statements of other sources stay.
func put(ctx context.Context, g Graph, e *Entity) error {
	var err error
	for range maxAttempts {
		err = restate(ctx, g, observedContract(e.Type), observedGroup, e.ID, e.source(), func(stored []message.Triple) []message.Triple {
			want := e.Triples()
			for _, s := range stored {
				relation := s.Predicate == vocab.WorkRelationParent || s.Predicate == vocab.WorkRelationBlockedBy
				if e.relationsMissing && relation && !slices.ContainsFunc(want, func(w message.Triple) bool {
					return w.Predicate == s.Predicate && w.Object == s.Object
				}) {
					want = append(want, s)
				}
			}
			return want
		})
		if !failedAs(err, projection.MutationNotFound) {
			return err
		}
		_, err = g.Create(ctx, projection.CreateMutation{
			Contract: observedContract(e.Type), Entity: &graph.EntityState{ID: e.ID}, Triples: e.Triples(),
			Metadata: projection.MutationMetadata{RequestID: uuid.NewString(), Source: e.source(), Timestamp: e.WroteAt},
		})
		if !failedAs(err, projection.MutationConflict) {
			return err
		}
	}
	return err
}

// restate replaces what source says with the predicates of one contract group
// on an entity by what change makes of it. A statement whose value is already
// stored keeps its first time, and nothing is written when no value changes.
// When another write comes between, it reads again and calls change again.
func restate(
	ctx context.Context, g Graph, contract, group, id, source string, change func(stored []message.Triple) []message.Triple,
) error {
	var err error
	for range maxAttempts {
		var exact *graph.ExactEntity
		if exact, err = g.ReadAuthoritative(ctx, id); err != nil {
			return err
		}
		stored := statementsOf(exact.Entity.Triples, source, groupPredicates(contract, group))
		want := change(slices.Clone(stored))
		unchanged := len(want) == len(stored)
		for i, statement := range want {
			at := slices.IndexFunc(stored, func(s message.Triple) bool {
				return s.Predicate == statement.Predicate && s.Object == statement.Object
			})
			if at < 0 {
				unchanged = false
				continue
			}
			want[i] = stored[at]
		}
		if unchanged {
			return nil
		}
		// No time or request ID in the metadata: the kept statements have their own.
		_, err = g.Reconcile(ctx, projection.ReconcileMutation{
			Contract: contract, Group: group, EntityID: id, ExpectedRevision: exact.KVRevision, Desired: want,
			Metadata: projection.MutationMetadata{Source: source},
		})
		if !failedAs(err, projection.MutationRevisionConflict) {
			return err
		}
	}
	return err
}

func statementsOf(all []message.Triple, source string, predicates []string) []message.Triple {
	var out []message.Triple
	for _, t := range all {
		if t.Source == source && slices.Contains(predicates, t.Predicate) {
			out = append(out, t)
		}
	}
	return out
}

func groupPredicates(contract, group string) []string {
	for _, c := range Contracts() {
		if c.Name != contract {
			continue
		}
		for _, g := range c.Groups {
			if g.Name == group {
				return g.Predicates
			}
		}
	}
	return nil // the mutation client refuses an unknown contract or group
}
