package workgraph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/pkg/projection"
	semtypes "github.com/c360studio/semengine/pkg/types"

	"github.com/c360studio/semteams/cmd/semteams/vocab"
	agenticdispatch "github.com/c360studio/semteams/internal/agentic/dispatch"
)

// relations are the links a person may make from an item, with the type that
// each one points at. The writer of goals or documents adds theirs.
var relations = map[string]struct{ predicate, target string }{
	"part-of":    {vocab.WorkRelationPartOf, typeProject},
	"parent":     {vocab.WorkRelationParent, typeItem},
	"blocked-by": {vocab.WorkRelationBlockedBy, typeItem},
}

func linkPredicates() []string {
	var out []string
	for _, r := range relations {
		out = append(out, r.predicate)
	}
	slices.Sort(out)
	return out
}

// Link is one link between two stored work entities, named by their entity IDs.
type Link struct {
	From     string `json:"from"`
	Relation string `json:"relation"`
	To       string `json:"to"`
}

// refusal is an answer that says what is wrong with a request.
type refusal struct {
	status        int
	code, problem string
}

func (r *refusal) Error() string { return r.problem }

func invalid(format string, args ...any) error {
	return &refusal{http.StatusBadRequest, "LINK_INVALID", fmt.Sprintf(format, args...)}
}

func notStored(id string) error {
	return &refusal{http.StatusNotFound, "ENTITY_NOT_STORED", fmt.Sprintf("%s is not a stored work entity", id)}
}

// check refuses a link that could not be right whatever is stored.
func (l Link) check() error {
	relation, known := relations[l.Relation]
	if !known {
		return invalid("relation %q is not one of blocked-by, parent, part-of", l.Relation)
	}
	for _, end := range []struct{ name, id, want string }{{"from", l.From, typeItem}, {"to", l.To, relation.target}} {
		parsed, err := semtypes.ParseEntityID(end.id)
		if err != nil {
			return invalid("%s: %q is not an entity ID; look it up by its work.source.key", end.name, end.id)
		}
		if parsed.Domain != "work" || parsed.Type != end.want {
			return invalid("%s: %s needs a work %s, and this is %s.%s", end.name, l.Relation, end.want, parsed.Domain, parsed.Type)
		}
	}
	if l.From == l.To {
		return invalid("an item cannot be linked to itself")
	}
	return nil
}

// linker stores people's links. Each is the person's own statement on the item
// it starts from, so neither an observation nor another person replaces it.
type linker struct{ graph Graph }

func linkSource(person string) string { return "operator:" + person }

// checkStored refuses a link that could not be right, or that has an end that is
// not a stored work entity of its type.
func (l linker) checkStored(ctx context.Context, link Link) error {
	if err := link.check(); err != nil {
		return err
	}
	// The ID alone does not show that an entity is a work entity: SemEngine
	// keeps containers under IDs of the same shape.
	for _, end := range []struct{ id, want string }{{link.From, typeItem}, {link.To, relations[link.Relation].target}} {
		exact, err := l.graph.ReadAuthoritative(ctx, end.id)
		if failedAs(err, projection.MutationNotFound) || (err == nil && exact.Entity.MessageType != messageType(end.want)) {
			return notStored(end.id)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// add stores the link and returns when this person first made it.
func (l linker) add(ctx context.Context, person string, link Link) (time.Time, error) {
	if err := l.checkStored(ctx, link); err != nil {
		return time.Time{}, err
	}
	made := time.Now().UTC()
	err := l.change(ctx, person, link, func(stored []message.Triple, is func(message.Triple) bool) []message.Triple {
		if at := slices.IndexFunc(stored, is); at >= 0 {
			made = stored[at].Timestamp
			return stored
		}
		return append(stored, message.Triple{
			Subject: link.From, Predicate: relations[link.Relation].predicate, Object: link.To,
			Source: linkSource(person), Timestamp: made, Confidence: 1,
		})
	})
	return made, err
}

// remove takes back this person's own statement of the link, if there is one.
func (l linker) remove(ctx context.Context, person string, link Link) error {
	if err := l.checkStored(ctx, link); err != nil {
		return err
	}
	return l.change(ctx, person, link, slices.DeleteFunc[[]message.Triple])
}

func (l linker) change(
	ctx context.Context, person string, link Link,
	edit func(stored []message.Triple, is func(message.Triple) bool) []message.Triple,
) error {
	is := func(t message.Triple) bool {
		return t.Predicate == relations[link.Relation].predicate && t.Object == link.To
	}
	err := restate(ctx, l.graph, linksContract, linksGroup, link.From, linkSource(person),
		func(stored []message.Triple) []message.Triple { return edit(stored, is) })
	if failedAs(err, projection.MutationNotFound) {
		return notStored(link.From)
	}
	return err
}

// maxLinkRequest is far more than three entity IDs need.
const maxLinkRequest = 4 << 10

// Routes returns the handler of every path under /work-graph/. Sign-in stands in
// front of it and sets the caller.
func (o *Observer) Routes() http.Handler {
	links := linker{o.cfg.Graph}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /work-graph/observation", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, o.report())
	})
	mux.HandleFunc("POST /work-graph/links", o.linkRoute(func(w http.ResponseWriter, r *http.Request, person string, link Link) error {
		made, err := links.add(r.Context(), person, link)
		if err != nil {
			return err
		}
		answer(w, http.StatusOK, struct {
			Link
			AssertedBy string    `json:"asserted_by"`
			AssertedAt time.Time `json:"asserted_at"`
		}{link, person, made})
		return nil
	}))
	mux.HandleFunc("DELETE /work-graph/links", o.linkRoute(func(w http.ResponseWriter, r *http.Request, person string, link Link) error {
		if err := links.remove(r.Context(), person, link); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}))
	return mux
}

// linkRoute reads the person and the link, and answers the error of handle.
func (o *Observer) linkRoute(handle func(http.ResponseWriter, *http.Request, string, Link) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		person, err := caller(r)
		var link Link
		if err == nil {
			body := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxLinkRequest))
			body.DisallowUnknownFields()
			if problem := body.Decode(&link); problem != nil {
				err = invalid("the body is not a link with from, relation and to: %v", problem)
			}
		}
		if err == nil {
			err = handle(w, r, person, link)
		}
		if err == nil {
			return
		}
		var refused *refusal
		if !errors.As(err, &refused) {
			o.cfg.Logger.ErrorContext(r.Context(), "work link", slog.String("method", r.Method), slog.String("from", link.From), slog.Any("error", err))
			refused = &refusal{http.StatusServiceUnavailable, "LINK_OUTCOME_UNKNOWN", "the graph did not confirm the change, so it may not be stored; send the same request again"}
		}
		answer(w, refused.status, map[string]string{"code": refused.code, "error": refused.problem})
	}
}

// caller is the ID of the person that sign-in found.
func caller(r *http.Request) (string, error) {
	id, err := semtypes.ParseEntityID(agenticdispatch.IdentityFromRequest(r, ""))
	if err != nil || id.Domain+"."+id.Type != vocab.WorkPersonType {
		return "", &refusal{http.StatusUnauthorized, "NOT_SIGNED_IN", "not signed in"}
	}
	return id.Instance, nil
}

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body) // the client is gone
}

// Middleware serves the paths under /work-graph/ and passes everything else on.
func Middleware(routes http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if routes != nil && strings.HasPrefix(r.URL.Path, "/work-graph/") {
				routes.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
