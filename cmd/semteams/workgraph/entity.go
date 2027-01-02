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
	Key    string   `json:"key"`
	URL    string   `json:"url,omitempty"`
	State  string   `json:"state,omitempty"`
	PartOf []string `json:"part_of,omitempty"`
	// Parent and BlockedBy are the IDs of other items, which need not be stored:
	// they can be outside the portfolio, or not read yet.
	Parent    string    `json:"parent,omitempty"`
	BlockedBy []string  `json:"blocked_by,omitempty"`
	WroteAt   time.Time `json:"wrote_at"`

	// relationsMissing keeps the observed parent and blockers that are stored,
	// because GitHub did not list all that it has.
	relationsMissing bool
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
	state(vocab.WorkRelationParent, e.Parent)
	for _, blocker := range e.BlockedBy {
		state(vocab.WorkRelationBlockedBy, blocker)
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
			with(vocab.WorkSourceURL, vocab.WorkItemState, vocab.WorkRelationPartOf,
				vocab.WorkRelationParent, vocab.WorkRelationBlockedBy)...),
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
func (a authority) item(issue githubread.RepositoryIssue, projects []string) (*Entity, error) {
	id, address, err := a.itemID(issue.ID, issue.URL)
	if err != nil {
		return nil, err
	}
	if address.number != strconv.Itoa(issue.Number) {
		return nil, fmt.Errorf("address %q is not the address of issue %d", issue.URL, issue.Number)
	}
	e := &Entity{
		ID: id, Type: typeItem, Kind: kindGitHub, Title: issue.Title, Key: address.repository + "#" + address.number,
		URL: issue.URL, State: issue.State, PartOf: projects, relationsMissing: issue.RelationsMissing,
	}
	if issue.Parent != nil {
		if e.Parent, _, err = a.itemID(issue.Parent.ID, issue.Parent.URL); err != nil {
			return nil, fmt.Errorf("parent: %w", err)
		}
	}
	for _, blocker := range issue.Blocked {
		blockerID, _, err := a.itemID(blocker.ID, blocker.URL)
		if err != nil {
			return nil, fmt.Errorf("blocker: %w", err)
		}
		e.BlockedBy = append(e.BlockedBy, blockerID)
	}
	return e, e.Validate()
}

// issueAddress is the web address of an issue, with the names in lower case.
type issueAddress struct{ host, repository, number string }

var issuePath = regexp.MustCompile(`^/([^/]+/[^/]+)/issues/([0-9]+)$`)

// dnsName has no underscore, which hostInID uses for a hyphen: a dot and a
// hyphen that became one character would give two servers one ID.
var (
	dnsName  = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)
	hostInID = strings.NewReplacer("-", "_", ".", "-")
)

// itemID returns the entity ID of the issue with GitHub's ID id at address.
func (a authority) itemID(id int64, address string) (string, issueAddress, error) {
	if id <= 0 {
		return "", issueAddress{}, errors.New("GitHub gave no issue ID")
	}
	parsed, err := url.Parse(address)
	if err != nil {
		return "", issueAddress{}, fmt.Errorf("address: %w", err)
	}
	match := issuePath.FindStringSubmatch(parsed.Path)
	if parsed.Hostname() == "" || match == nil {
		return "", issueAddress{}, fmt.Errorf("%q is not the address of an issue", address)
	}
	if !dnsName.MatchString(parsed.Hostname()) {
		return "", issueAddress{}, fmt.Errorf("%q does not name a host by its DNS name", address)
	}
	at := issueAddress{strings.ToLower(parsed.Hostname()), strings.ToLower(match[1]), match[2]}
	return a.org + "." + a.platform + "." + kindGitHub + ".work." + typeItem + "." +
		hostInID.Replace(at.host) + "-" + strconv.FormatInt(id, 10), at, nil
}
