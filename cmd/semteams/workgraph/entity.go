// Package workgraph keeps the portfolio's programs and projects and their
// GitHub issues in the graph, and stores the links that people make between
// them (#531). It reads GitHub and never writes to it.
package workgraph

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/payloadregistry"
	"github.com/c360studio/semengine/pkg/projection"
	semtypes "github.com/c360studio/semengine/pkg/types"
	"github.com/c360studio/semengine/vocabulary"

	"github.com/c360studio/semteams/cmd/semteams/tools/githubread"
	"github.com/c360studio/semteams/cmd/semteams/vocab"
)

const (
	typeItem    = "item"
	typeProject = "project"
	typeProgram = "program"

	kindGitHub    = "github"
	kindPortfolio = "portfolio"

	observedGroup = "observed"
	linksGroup    = "links"
	linksContract = "semteams.work-item-links"
)

// Entity is an observed item, project or program as the graph stores it, as
// work.item.v1, work.project.v1 or work.program.v1. Nothing sends it as a
// message: graph-ingest creates an entity only of a type that is registered
// (processor/graph-ingest/canonical_mutations.go:135-152 at SemEngine
// v0.1.0-beta.1).
type Entity struct {
	ID    string `json:"id"`
	Type  string `json:"type"` // item, project or program
	Kind  string `json:"kind"` // github or portfolio
	Title string `json:"title"`
	// Key names the record in its source now. It is not the identity.
	Key     string    `json:"key"`
	URL     string    `json:"url,omitempty"`
	State   string    `json:"state,omitempty"`
	PartOf  []string  `json:"part_of,omitempty"`
	WroteAt time.Time `json:"wrote_at"`
}

func messageType(entityType string) message.Type {
	return message.Type{Domain: "work", Category: entityType, Version: "v1"}
}

func observedContract(entityType string) string { return "semteams.work-" + entityType }

func (e *Entity) source() string { return "observed:" + e.Kind }

// EntityID returns the entity's ID.
func (e *Entity) EntityID() string { return e.ID }

// Schema returns the payload type of the entity's work type.
func (e *Entity) Schema() message.Type { return messageType(e.Type) }

// Triples returns everything that the observation states about the entity.
func (e *Entity) Triples() []message.Triple {
	var out []message.Triple
	state := func(predicate, value string) {
		if value != "" {
			out = append(out, message.Triple{
				Subject: e.ID, Predicate: predicate, Object: value, Source: e.source(), Timestamp: e.WroteAt, Confidence: 1,
			})
		}
	}
	state(vocabulary.DCTermsTitle, e.Title)
	state(vocab.WorkSourceAuthority, "observed")
	state(vocab.WorkSourceKind, e.Kind)
	state(vocab.WorkSourceKey, e.Key)
	state(vocab.WorkSourceURL, e.URL)
	state(vocab.WorkItemState, e.State)
	for _, parent := range e.PartOf {
		state(vocab.WorkRelationPartOf, parent)
	}
	return out
}

// Validate refuses an entity that lacks a field the work vocabulary requires.
func (e *Entity) Validate() error {
	if err := semtypes.ValidateEntityID(e.ID); err != nil {
		return err
	}
	for _, field := range []struct{ name, value string }{{"title", e.Title}, {"source kind", e.Kind}, {"source key", e.Key}} {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("no %s", field.name)
		}
	}
	if e.Type == typeItem {
		if e.URL == "" {
			return errors.New("no address")
		}
		if e.State != "open" && e.State != "closed" {
			return fmt.Errorf("state %q is neither open nor closed", e.State)
		}
	}
	if e.Type != typeProgram && len(e.PartOf) == 0 {
		return fmt.Errorf("the %s is part of nothing", e.Type)
	}
	return nil
}

// MarshalJSON encodes the fields.
func (e *Entity) MarshalJSON() ([]byte, error) {
	type alias Entity
	return json.Marshal((*alias)(e))
}

// UnmarshalJSON decodes the fields.
func (e *Entity) UnmarshalJSON(data []byte) error {
	type alias Entity
	return json.Unmarshal(data, (*alias)(e))
}

// RegisterPayloads declares the three payload types and their contracts.
func RegisterPayloads(reg *payloadregistry.Registry) error {
	for _, entityType := range []string{typeItem, typeProject, typeProgram} {
		kind := messageType(entityType)
		var contracts []projection.Contract
		for _, contract := range Contracts() {
			if contract.MessageType == kind {
				contracts = append(contracts, contract)
			}
		}
		if err := reg.Register(&payloadregistry.Registration{
			Domain: kind.Domain, Category: kind.Category, Version: kind.Version,
			Description:     "An observed " + entityType + " of the portfolio",
			Factory:         func() any { return &Entity{Type: entityType} },
			IndexingProfile: vocabulary.IndexingProfileControl,
			Contracts:       contracts,
		}); err != nil {
			return err
		}
	}
	return nil
}

// Contracts declares what this package writes: the observed values of each
// type, and people's links on items only. None has a work.cost.* predicate, so
// the mutation client refuses a cost. Whoever adds one must first keep costs
// out of what the graph read tools give a model (work-vocabulary spec).
func Contracts() []projection.Contract {
	contract := func(name, entityType, group string, predicates ...string) projection.Contract {
		return projection.Contract{
			Name: name, MessageType: messageType(entityType), EntityPattern: "*.*.*.work." + entityType + ".*",
			Groups: []projection.PredicateGroup{{Name: group, Mode: projection.ModeReconcile, Predicates: predicates}},
		}
	}
	source := []string{vocabulary.DCTermsTitle, vocab.WorkSourceAuthority, vocab.WorkSourceKind, vocab.WorkSourceKey}
	with := func(more ...string) []string { return append(append([]string{}, source...), more...) }
	return []projection.Contract{
		contract(observedContract(typeProgram), typeProgram, observedGroup, source...),
		contract(observedContract(typeProject), typeProject, observedGroup, with(vocab.WorkRelationPartOf)...),
		contract(observedContract(typeItem), typeItem, observedGroup,
			with(vocab.WorkSourceURL, vocab.WorkItemState, vocab.WorkRelationPartOf)...),
		contract(linksContract, typeItem, linksGroup, linkPredicates()...),
	}
}

// authority is the deployment that entity IDs belong to.
type authority struct{ org, platform string }

// portfolioEntity builds a program or project. The operator's ID is all the
// identity it has.
func (a authority) portfolioEntity(entityType, id, title string, partOf ...string) *Entity {
	return &Entity{
		ID: a.portfolioID(entityType, id), Type: entityType, Kind: kindPortfolio,
		Title: title, Key: entityType + ":" + id, PartOf: partOf,
	}
}

var notInSlug = regexp.MustCompile(`[^a-z0-9]+`)

// portfolioID ends in a readable part and a hash of the typed ID, because a
// portfolio ID is free text and two of them can have one readable part.
func (a authority) portfolioID(entityType, id string) string {
	slug := notInSlug.ReplaceAllString(strings.ToLower(id), "-")
	slug = strings.Trim(slug[:min(len(slug), 80)], "-")
	if slug != "" {
		slug += "-"
	}
	sum := sha256.Sum256([]byte(entityType + ":" + id))
	return a.org + "." + a.platform + "." + kindPortfolio + ".work." + entityType + "." + slug + hex.EncodeToString(sum[:8])
}

// item builds the entity of an issue that is part of projects. Its identity is
// GitHub's own ID of the issue on that host, so a renamed repository keeps its
// items, and another issue at an old address is another item.
func (a authority) item(issue githubread.Issue, projects []string) (*Entity, error) {
	if issue.ID <= 0 {
		return nil, errors.New("GitHub gave no issue ID")
	}
	host, repository, err := issueAddress(issue)
	if err != nil {
		return nil, err
	}
	e := &Entity{
		ID: a.org + "." + a.platform + "." + kindGitHub + ".work." + typeItem + "." +
			strings.ReplaceAll(host, ".", "-") + "-" + strconv.FormatInt(issue.ID, 10),
		Type: typeItem, Kind: kindGitHub, Title: issue.Title,
		Key: repository + "#" + strconv.Itoa(issue.Number), URL: issue.HTMLURL, State: issue.State, PartOf: projects,
	}
	return e, e.Validate()
}

var issuePath = regexp.MustCompile(`^/([^/]+/[^/]+)/issues/([0-9]+)$`)

// issueAddress returns the host and the owner/name, in lower case, of the
// issue's web address.
func issueAddress(issue githubread.Issue) (host, repository string, err error) {
	address, err := url.Parse(issue.HTMLURL)
	if err != nil {
		return "", "", fmt.Errorf("address: %w", err)
	}
	match := issuePath.FindStringSubmatch(address.Path)
	if address.Hostname() == "" || match == nil || match[2] != strconv.Itoa(issue.Number) {
		return "", "", fmt.Errorf("address %q is not the address of issue %d", issue.HTMLURL, issue.Number)
	}
	return strings.ToLower(address.Hostname()), strings.ToLower(match[1]), nil
}
