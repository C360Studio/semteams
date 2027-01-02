package signin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/payloadregistry"
	"github.com/c360studio/semengine/pkg/projection"
	semtypes "github.com/c360studio/semengine/pkg/types"
	"github.com/c360studio/semengine/vocabulary"
	"github.com/google/uuid"

	"github.com/c360studio/semteams/cmd/semteams/vocab"
)

const (
	personContract = "semteams.work-person"
	personGroup    = "person"
	// personSource is one fixed source, so a new name replaces the old one.
	personSource = "semteams-sign-in"
)

func personType() message.Type {
	return message.Type{Domain: "work", Category: "person", Version: "v1"}
}

// PersonEntity is a person as the graph stores them, as work.person.v1. Nothing
// sends it as a message: graph-ingest creates an entity only of a type that is
// registered (processor/graph-ingest/canonical_mutations.go:135-152 at
// SemEngine v0.1.0-beta.1).
type PersonEntity struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	WrittenAt time.Time `json:"written_at"`
}

// EntityID returns the entity's ID.
func (e *PersonEntity) EntityID() string { return e.ID }

// Triples returns everything the graph holds about the person.
func (e *PersonEntity) Triples() []message.Triple {
	fact := func(predicate, value string) message.Triple {
		return message.Triple{
			Subject: e.ID, Predicate: predicate, Object: value, Source: personSource, Timestamp: e.WrittenAt, Confidence: 1,
		}
	}
	return []message.Triple{
		fact(vocabulary.DCTermsTitle, e.Name),
		fact(vocab.WorkSourceAuthority, "native"),
		fact(vocab.WorkSourceKind, "semteams"),
	}
}

// Schema returns work.person.v1.
func (e *PersonEntity) Schema() message.Type { return personType() }

// Validate checks the ID and the name.
func (e *PersonEntity) Validate() error {
	if e.Name == "" {
		return errors.New("a person needs a name")
	}
	return semtypes.ValidateEntityID(e.ID)
}

// MarshalJSON encodes the fields.
func (e *PersonEntity) MarshalJSON() ([]byte, error) {
	type alias PersonEntity
	return json.Marshal((*alias)(e))
}

// UnmarshalJSON decodes the fields.
func (e *PersonEntity) UnmarshalJSON(data []byte) error {
	type alias PersonEntity
	return json.Unmarshal(data, (*alias)(e))
}

// RegisterPayloads declares work.person.v1 and its contract.
func RegisterPayloads(reg *payloadregistry.Registry) error {
	kind := personType()
	return reg.Register(&payloadregistry.Registration{
		Domain: kind.Domain, Category: kind.Category, Version: kind.Version,
		Description:     "A person who may sign in to SemTeams",
		Factory:         func() any { return &PersonEntity{} },
		IndexingProfile: vocabulary.IndexingProfileControl,
		Contracts:       []projection.Contract{PersonContract()},
	})
}

// PersonContract declares what startup writes about a person. It has no place
// for an account, an email or a role: those stay in the sign-in file.
func PersonContract() projection.Contract {
	return projection.Contract{
		Name:          personContract,
		MessageType:   personType(),
		EntityPattern: "*.*.semteams.work.person.*",
		Groups: []projection.PredicateGroup{{
			Name:       personGroup,
			Mode:       projection.ModeReconcile,
			Predicates: []string{vocabulary.DCTermsTitle, vocab.WorkSourceAuthority, vocab.WorkSourceKind},
		}},
	}
}

// PersonWriter is the part of the graph mutation client that WritePeople uses.
type PersonWriter interface {
	ReadAuthoritative(ctx context.Context, entityID string) (*graph.ExactEntity, error)
	Create(ctx context.Context, request projection.CreateMutation) (projection.MutationReceipt, error)
	Reconcile(ctx context.Context, request projection.ReconcileMutation) (projection.MutationReceipt, error)
}

// EntityID is the person's graph entity, and the identity recorded on their
// runs and approvals.
func (s *Service) EntityID(p Person) string {
	return s.org + "." + s.platform + ".semteams.work.person." + p.ID
}

// WritePeople writes one graph entity for each listed person. Someone who was
// removed from the file keeps their entity, because earlier runs name it.
func (s *Service) WritePeople(ctx context.Context, writer PersonWriter) error {
	for _, p := range s.settings.People {
		if err := s.writePerson(ctx, writer, p); err != nil {
			return fmt.Errorf("write person %s to the graph: %w", p.ID, err)
		}
	}
	return nil
}

func (s *Service) writePerson(ctx context.Context, writer PersonWriter, p Person) error {
	id, now := s.EntityID(p), time.Now().UTC()
	facts := (&PersonEntity{ID: id, Name: p.Name, WrittenAt: now}).Triples()
	metadata := projection.MutationMetadata{RequestID: uuid.NewString(), Source: personSource, Timestamp: now}

	stored, err := writer.ReadAuthoritative(ctx, id)
	var failure *projection.MutationError
	if errors.As(err, &failure) && failure.Kind == projection.MutationNotFound {
		_, err = writer.Create(ctx, projection.CreateMutation{
			Contract: personContract, Entity: &graph.EntityState{ID: id}, Triples: facts, Metadata: metadata,
		})
		return err
	}
	if err != nil {
		return err
	}
	_, err = writer.Reconcile(ctx, projection.ReconcileMutation{
		Contract: personContract, Group: personGroup, EntityID: id,
		ExpectedRevision: stored.KVRevision, Desired: facts, Metadata: metadata,
	})
	return err
}
