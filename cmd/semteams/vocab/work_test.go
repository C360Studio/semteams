package vocab_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/c360studio/semengine/vocabulary"
	"github.com/c360studio/semteams/cmd/semteams/vocab"
)

// The addresses are written out here rather than taken from the package, so a
// mistyped one fails. CCO v2.2: ont00000974 "Plan", ont00000476 "Objective",
// ont00001262 "Person", ont00000958 "Information Content Entity",
// ont00001808 "is about".
const (
	localNS = "https://semteams.semanticstream.ing/vocab/work#"
	ccoNS   = "https://www.commoncoreontologies.org/"
)

type workTerm struct{ dataType, iri string }

var expectedWorkPredicates = map[string]workTerm{
	"work.source.authority":           {"string", localNS + "source-authority"},
	"work.source.kind":                {"string", localNS + "source-kind"},
	"work.source.key":                 {"string", "http://purl.org/dc/terms/identifier"},
	"work.source.url":                 {"string", localNS + "source-url"},
	"work.item.state":                 {"string", localNS + "item-state"},
	"work.item.status":                {"string", localNS + "item-status"},
	"work.item.priority":              {"string", localNS + "item-priority"},
	"work.item.start-date":            {"string", localNS + "item-start-date"},
	"work.item.due-date":              {"string", localNS + "item-due-date"},
	"work.cost.estimated-minor":       {"int", localNS + "cost-estimated-minor"},
	"work.cost.actual-minor":          {"int", localNS + "cost-actual-minor"},
	"work.cost.currency":              {"string", localNS + "cost-currency"},
	"work.cost.estimate-supported-by": {"entity_id", localNS + "cost-estimate-supported-by"},
	"work.cost.actual-supported-by":   {"entity_id", localNS + "cost-actual-supported-by"},
	"work.relation.part-of":           {"entity_id", localNS + "relation-part-of"},
	"work.relation.parent":            {"entity_id", localNS + "relation-parent"},
	"work.relation.blocked-by":        {"entity_id", localNS + "relation-blocked-by"},
	"work.relation.assigned-to":       {"entity_id", localNS + "relation-assigned-to"},
	"work.relation.serves":            {"entity_id", localNS + "relation-serves"},
	"work.relation.about":             {"entity_id", ccoNS + "ont00001808"},
	"work.relation.evidenced-by":      {"entity_id", localNS + "relation-evidenced-by"},
}

var expectedWorkTypes = map[string]struct {
	class        string
	superclasses []string
}{
	"work.item":     {localNS + "Item", []string{ccoNS + "ont00000974"}},
	"work.project":  {localNS + "Project", []string{ccoNS + "ont00000974"}},
	"work.program":  {localNS + "Program", []string{ccoNS + "ont00000974"}},
	"work.goal":     {ccoNS + "ont00000476", nil},
	"work.person":   {ccoNS + "ont00001262", nil},
	"work.document": {localNS + "Document", []string{ccoNS + "ont00000958"}},
}

func registerOnEmptyRegistry(t *testing.T) {
	t.Helper()
	t.Cleanup(vocabulary.SnapshotRegistry())
	vocabulary.ClearRegistry()
	vocab.Register()
	vocab.Register()
}

// spec: work-vocabulary / Work entity types and predicates are declared at boot
func TestRegisterDeclaresWorkVocabulary(t *testing.T) {
	registerOnEmptyRegistry(t)

	var got []string
	for _, name := range vocabulary.ListRegisteredPredicates() {
		if strings.HasPrefix(name, "work.") {
			got = append(got, name)
		}
	}
	slices.Sort(got)
	if want := slices.Sorted(maps.Keys(expectedWorkPredicates)); !slices.Equal(got, want) {
		t.Fatalf("work predicates = %v, want %v", got, want)
	}
	for name, want := range expectedWorkPredicates {
		meta := vocabulary.GetPredicateMetadata(name)
		if meta.DataType != want.dataType {
			t.Errorf("%s: DataType = %q, want %q", name, meta.DataType, want.dataType)
		}
		if meta.Description == "" {
			t.Errorf("%s has no description", name)
		}
	}
	if got, want := vocabulary.ListRegisteredEntityTypes(), slices.Sorted(maps.Keys(expectedWorkTypes)); !slices.Equal(got, want) {
		t.Errorf("entity types = %v, want %v", got, want)
	}
}

// spec: work-vocabulary / Work entity types and predicates are declared at boot
func TestRegisterRefusesAConflictingWorkPredicate(t *testing.T) {
	t.Cleanup(vocabulary.SnapshotRegistry())
	vocabulary.ClearRegistry()
	vocabulary.Register("work.cost.actual-minor", vocabulary.WithDataType(vocabulary.DataTypeFloat))

	defer func() {
		if msg := fmt.Sprint(recover()); !strings.Contains(msg, "work.cost.actual-minor") {
			t.Errorf("Register panic = %q, want one naming work.cost.actual-minor", msg)
		}
	}()
	vocab.Register()
}

// spec: work-vocabulary / Work entities name their source of authority
func TestWorkSourceKeyIdentifiesItsEntity(t *testing.T) {
	t.Cleanup(vocabulary.SnapshotRegistry())
	vocab.Register()

	aliases := vocabulary.DiscoverAliasPredicates()
	for _, name := range []string{"work.source.key", "core.identity.alias"} {
		if _, ok := aliases[name]; !ok {
			t.Errorf("%s is not an alias that identifies an entity: %v", name, aliases)
		}
	}
}

// spec: work-vocabulary / Every work term has an export address
func TestWorkTermsHaveExportAddresses(t *testing.T) {
	registerOnEmptyRegistry(t)

	usedBy := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(expectedWorkPredicates)) {
		meta := vocabulary.GetPredicateMetadata(name)
		if meta == nil {
			t.Errorf("%s is not registered", name)
			continue
		}
		iri := meta.StandardIRI
		if want := expectedWorkPredicates[name].iri; iri != want {
			t.Errorf("%s: IRI = %q, want %q", name, iri, want)
		}
		if other, taken := usedBy[iri]; taken {
			t.Errorf("%s and %s share the IRI %q", name, other, iri)
		}
		usedBy[iri] = name
	}
	for key, want := range expectedWorkTypes {
		meta := vocabulary.GetEntityTypeMetadata(key)
		if meta == nil {
			t.Errorf("%s is not registered", key)
			continue
		}
		if meta.ClassIRI != want.class || !slices.Equal(meta.Superclasses, want.superclasses) {
			t.Errorf("%s: class %q under %v, want %q under %v",
				key, meta.ClassIRI, meta.Superclasses, want.class, want.superclasses)
		}
	}
}

// spec: work-vocabulary / The run-to-issue reference is declared
func TestRunIssueRefIsDeclared(t *testing.T) {
	registerOnEmptyRegistry(t)

	if err := vocabulary.RequireDeclaredPredicate("run.issue.ref"); err != nil {
		t.Fatal(err)
	}
	if got := vocabulary.GetPredicateMetadata("run.issue.ref").DataType; got != "string" {
		t.Errorf("run.issue.ref DataType = %q, want string", got)
	}
}
