package vocab

import (
	"fmt"

	"github.com/c360studio/semengine/vocabulary"
)

// WorkNamespace is the address SemTeams exports its own work terms under. It
// is local: SemTeams declares it, it is registered nowhere, and nothing
// promises that it resolves. Stored data never contains it.
const WorkNamespace = "https://semteams.semanticstream.ing/vocab/work#"

// The CCO v2.2 terms the work vocabulary maps to. The addresses are those of
// semvocab/catalog/cco at v0.2.2, under the symbol named on each line.
const (
	ccoPlan                     = "https://www.commoncoreontologies.org/ont00000974" // cco.Plan
	ccoObjective                = "https://www.commoncoreontologies.org/ont00000476" // cco.Objective
	ccoPerson                   = "https://www.commoncoreontologies.org/ont00001262" // cco.Person
	ccoInformationContentEntity = "https://www.commoncoreontologies.org/ont00000958" // cco.InformationContentEntity
	ccoIsAbout                  = "https://www.commoncoreontologies.org/ont00001808" // cco.IsAbout
)

// Entity types of the work vocabulary, as <domain>.<type> of an entity ID.
// Titles use SemEngine's vocabulary.DCTermsTitle on all of them.
const (
	WorkItemType     = "work.item"
	WorkProjectType  = "work.project"
	WorkProgramType  = "work.program"
	WorkGoalType     = "work.goal"
	WorkPersonType   = "work.person"
	WorkDocumentType = "work.document"
)

// Predicates of the work vocabulary.
//
// A writer sets the triple's Source and Timestamp, which say who asserted it
// and when. On a link (work.relation.*) Source may name a person, as
// operator:<person>. On a field that holds one value use one fixed source per
// writer: SemEngine replaces only the statements of the same source, so a
// second person's value would sit beside the first.
//
// Nothing may write a work.cost.* predicate until the graph read tools keep
// those values, and the documents they link to, out of model requests.
const (
	WorkSourceAuthority = "work.source.authority"
	WorkSourceKind      = "work.source.kind"
	WorkSourceKey       = "work.source.key"
	WorkSourceURL       = "work.source.url"

	WorkItemState     = "work.item.state"
	WorkItemStatus    = "work.item.status"
	WorkItemPriority  = "work.item.priority"
	WorkItemStartDate = "work.item.start-date"
	WorkItemDueDate   = "work.item.due-date"

	WorkCostEstimatedMinor      = "work.cost.estimated-minor"
	WorkCostActualMinor         = "work.cost.actual-minor"
	WorkCostCurrency            = "work.cost.currency"
	WorkCostEstimateSupportedBy = "work.cost.estimate-supported-by"
	WorkCostActualSupportedBy   = "work.cost.actual-supported-by"

	WorkRelationPartOf      = "work.relation.part-of"
	WorkRelationParent      = "work.relation.parent"
	WorkRelationBlockedBy   = "work.relation.blocked-by"
	WorkRelationAssignedTo  = "work.relation.assigned-to"
	WorkRelationServes      = "work.relation.serves"
	WorkRelationAbout       = "work.relation.about"
	WorkRelationEvidencedBy = "work.relation.evidenced-by"
)

// registerWork declares the work vocabulary. Like vocabulary.Register, it
// panics when a name is already declared with a different detail.
func registerWork() {
	if err := vocabulary.RegisterPack(workPack); err != nil {
		panic(fmt.Sprintf("register work vocabulary: %v", err))
	}
}

var workPack = vocabulary.PackSpec{
	Name: "semteams-work",
	EntityTypes: []vocabulary.EntityTypeSpec{
		{
			DomainType:   WorkItemType,
			Description:  "A task: one piece of work, read from a source such as a GitHub issue or created in SemTeams",
			ClassIRI:     WorkNamespace + "Item",
			Superclasses: []string{ccoPlan},
		},
		{
			DomainType:   WorkProjectType,
			Description:  "A bounded effort within a program",
			ClassIRI:     WorkNamespace + "Project",
			Superclasses: []string{ccoPlan},
		},
		{
			DomainType:   WorkProgramType,
			Description:  "Related projects an operator manages together",
			ClassIRI:     WorkNamespace + "Program",
			Superclasses: []string{ccoPlan},
		},
		{
			DomainType:  WorkGoalType,
			Description: "A result that programs, projects and items serve; goals nest",
			ClassIRI:    ccoObjective,
		},
		{
			DomainType:  WorkPersonType,
			Description: "A person who does or asks for work",
			ClassIRI:    ccoPerson,
		},
		{
			DomainType:   WorkDocumentType,
			Description:  "A document, spreadsheet, drawing or export, kept where it lives",
			ClassIRI:     WorkNamespace + "Document",
			Superclasses: []string{ccoInformationContentEntity},
		},
	},
	Predicates: []vocabulary.PredicateSpec{
		// --- source of authority, on every work entity ---
		{
			Name:        WorkSourceAuthority,
			Description: "Who holds the record: observed (read from a source, never edited by SemTeams) or native (SemTeams is the record)",
			DataType:    vocabulary.DataTypeString,
			IRI:         WorkNamespace + "source-authority",
		},
		{
			Name:        WorkSourceKind,
			Description: "System the record lives in, such as github, portfolio, drive or semteams",
			DataType:    vocabulary.DataTypeString,
			IRI:         WorkNamespace + "source-kind",
		},
		{
			Name: WorkSourceKey,
			Description: "The record's own key in its source now, required when observed: owner/repo#number in lower case for a GitHub " +
				"item, otherwise prefixed (project:semteams, github:login). It finds the entity and is not its identity: after a " +
				"rename an entity that is no longer observed keeps its last key. Put a second source's key in core.identity.alias",
			DataType:      vocabulary.DataTypeString,
			IRI:           vocabulary.DcIdentifier,
			IsAlias:       true,
			AliasType:     vocabulary.AliasTypeExternal,
			AliasPriority: 1,
		},
		{
			Name:        WorkSourceURL,
			Description: "Address that opens the record in its source, required when observed in a source that gives records a web address",
			DataType:    vocabulary.DataTypeString,
			IRI:         WorkNamespace + "source-url",
		},

		// --- fields of an item ---
		{
			Name:        WorkItemState,
			Description: "Whether the item is open or closed (exactly one of the two words)",
			DataType:    vocabulary.DataTypeString,
			IRI:         WorkNamespace + "item-state",
		},
		{
			Name:        WorkItemStatus,
			Description: "Workflow status in the source's own words, such as a board column",
			DataType:    vocabulary.DataTypeString,
			IRI:         WorkNamespace + "item-status",
		},
		{
			Name:        WorkItemPriority,
			Description: "Priority in the source's own words",
			DataType:    vocabulary.DataTypeString,
			IRI:         WorkNamespace + "item-priority",
		},
		{
			Name:        WorkItemStartDate,
			Description: "Calendar day work starts, YYYY-MM-DD; write the triple with Datatype xsd:date",
			DataType:    vocabulary.DataTypeString,
			IRI:         WorkNamespace + "item-start-date",
		},
		{
			Name:        WorkItemDueDate,
			Description: "Calendar day the item is due, YYYY-MM-DD; write the triple with Datatype xsd:date",
			DataType:    vocabulary.DataTypeString,
			IRI:         WorkNamespace + "item-due-date",
		},

		// --- money ---
		{
			Name:        WorkCostEstimatedMinor,
			Description: "Estimated cost in whole minor units of work.cost.currency (cents for USD)",
			DataType:    vocabulary.DataTypeInt,
			IRI:         WorkNamespace + "cost-estimated-minor",
		},
		{
			Name:        WorkCostActualMinor,
			Description: "Actual cost in whole minor units of work.cost.currency (cents for USD)",
			DataType:    vocabulary.DataTypeInt,
			IRI:         WorkNamespace + "cost-actual-minor",
		},
		{
			Name:        WorkCostCurrency,
			Description: "ISO 4217 code of both costs on the entity; the same code throughout a deployment",
			DataType:    vocabulary.DataTypeString,
			IRI:         WorkNamespace + "cost-currency",
		},
		{
			Name:        WorkCostEstimateSupportedBy,
			Description: "Document behind the estimated cost, such as a quote",
			DataType:    vocabulary.DataTypeEntityID,
			IRI:         WorkNamespace + "cost-estimate-supported-by",
		},
		{
			Name:        WorkCostActualSupportedBy,
			Description: "Document behind the actual cost, such as a receipt",
			DataType:    vocabulary.DataTypeEntityID,
			IRI:         WorkNamespace + "cost-actual-supported-by",
		},

		// --- links ---
		{
			Name:        WorkRelationPartOf,
			Description: "Item to project, or project to program; an item may be part of several projects",
			DataType:    vocabulary.DataTypeEntityID,
			IRI:         WorkNamespace + "relation-part-of",
		},
		{
			Name:        WorkRelationParent,
			Description: "Nesting within one type: sub-item to item, or goal to the goal above it",
			DataType:    vocabulary.DataTypeEntityID,
			IRI:         WorkNamespace + "relation-parent",
		},
		{
			Name:        WorkRelationBlockedBy,
			Description: "Item to an item that must finish first",
			DataType:    vocabulary.DataTypeEntityID,
			IRI:         WorkNamespace + "relation-blocked-by",
		},
		{
			Name:        WorkRelationAssignedTo,
			Description: "Item to the person who has it",
			DataType:    vocabulary.DataTypeEntityID,
			IRI:         WorkNamespace + "relation-assigned-to",
		},
		{
			Name:        WorkRelationServes,
			Description: "Program, project or item to a goal it serves",
			DataType:    vocabulary.DataTypeEntityID,
			IRI:         WorkNamespace + "relation-serves",
		},
		{
			Name:        WorkRelationAbout,
			Description: "Item to a document it concerns",
			DataType:    vocabulary.DataTypeEntityID,
			IRI:         ccoIsAbout,
		},
		{
			Name:        WorkRelationEvidencedBy,
			Description: "Item to a document that shows its result",
			DataType:    vocabulary.DataTypeEntityID,
			IRI:         WorkNamespace + "relation-evidenced-by",
		},
	},
}
