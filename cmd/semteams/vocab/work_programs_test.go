package vocab_test

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/vocabulary"
	"github.com/c360studio/semengine/vocabulary/export"
	"github.com/c360studio/semteams/cmd/semteams/portfolio"
	"github.com/c360studio/semteams/cmd/semteams/vocab"
)

var (
	fixtureTime = time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	calendarDay = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// program is a set of work entities written as statements.
type program struct{ triples []message.Triple }

func entityID(system, kind, instance string) string {
	return "acme.dep1." + system + ".work." + kind + "." + instance
}

func (p *program) say(subject, predicate string, object any) {
	p.triples = append(p.triples, message.Triple{
		Subject: subject, Predicate: predicate, Object: object,
		Source: "operator:one", Timestamp: fixtureTime, Confidence: 1,
	})
}

func (p *program) sayDay(subject, predicate, day string) {
	p.say(subject, predicate, day)
	p.triples[len(p.triples)-1].Datatype = "xsd:date"
}

func (p *program) native(kind, instance, title string) string {
	id := entityID("semteams", kind, instance)
	p.say(id, "dc.terms.title", title)
	p.say(id, "work.source.authority", "native")
	p.say(id, "work.source.kind", "semteams")
	return id
}

func (p *program) observed(source, kind, instance, title, key, url string) string {
	id := entityID(source, kind, instance)
	p.say(id, "dc.terms.title", title)
	p.say(id, "work.source.authority", "observed")
	p.say(id, "work.source.kind", source)
	p.say(id, "work.source.key", key)
	if url != "" {
		p.say(id, "work.source.url", url)
	}
	return id
}

// objects follows a link forward, subjects follows it back.
func (p *program) objects(subject, predicate string) []string {
	var out []string
	for _, t := range p.triples {
		if t.Subject == subject && t.Predicate == predicate {
			out = append(out, fmt.Sprint(t.Object))
		}
	}
	slices.Sort(out)
	return out
}

func (p *program) subjects(predicate, object string) []string {
	var out []string
	for _, t := range p.triples {
		if t.Predicate == predicate && t.Object == object {
			out = append(out, t.Subject)
		}
	}
	slices.Sort(out)
	return out
}

func (p *program) entities() map[string][]message.Triple {
	out := map[string][]message.Triple{}
	for _, t := range p.triples {
		out[t.Subject] = append(out[t.Subject], t)
	}
	return out
}

// check returns every way the program breaks the work vocabulary. It knows
// nothing about which program it reads.
func (p *program) check() []string {
	var problems []string
	entities := p.entities()
	currencies := map[string]bool{}
	for id, triples := range entities {
		parsed, err := message.ParseEntityID(id)
		if err != nil || vocabulary.GetEntityTypeMetadata(parsed.Domain+"."+parsed.Type) == nil {
			problems = append(problems, id+": not a declared work entity type")
		}
		state := &graph.EntityState{ID: id, Triples: triples,
			MessageType: message.Type{Domain: "work", Category: "fixture", Version: "v1"}}
		if _, err := graph.MarshalEntityState(state); err != nil {
			problems = append(problems, id+": "+err.Error())
		}
		for _, t := range triples {
			if problem := checkValue(t, entities); problem != "" {
				problems = append(problems, id+" "+t.Predicate+": "+problem)
			}
			if t.Predicate == "work.cost.currency" {
				currencies[fmt.Sprint(t.Object)] = true
			}
		}
		problems = append(problems, p.checkSource(id)...)
		priced := len(p.objects(id, "work.cost.estimated-minor"))+len(p.objects(id, "work.cost.actual-minor")) > 0
		if priced && len(p.objects(id, "work.cost.currency")) != 1 {
			problems = append(problems, id+": a cost without one currency")
		}
	}
	if len(currencies) > 1 {
		problems = append(problems, fmt.Sprintf("more than one currency: %v", currencies))
	}
	return problems
}

func (p *program) checkSource(id string) []string {
	authority := p.objects(id, "work.source.authority")
	located := len(p.objects(id, "work.source.key")) == 1 && len(p.objects(id, "work.source.url")) == 1
	switch {
	case len(p.objects(id, "work.source.kind")) != 1:
		return []string{id + ": no source kind"}
	case slices.Equal(authority, []string{"native"}):
		return nil
	case slices.Equal(authority, []string{"observed"}) && located:
		return nil
	case slices.Equal(authority, []string{"observed"}) && len(p.objects(id, "work.source.key")) == 1 &&
		slices.Equal(p.objects(id, "work.source.kind"), []string{"portfolio"}):
		return nil // the portfolio document is a file on the server
	default:
		return []string{fmt.Sprintf("%s: authority %v with key and URL %t", id, authority, located)}
	}
}

func checkValue(t message.Triple, entities map[string][]message.Triple) string {
	meta := vocabulary.GetPredicateMetadata(t.Predicate)
	if meta == nil {
		return "not declared"
	}
	text, isText := t.Object.(string)
	switch meta.DataType {
	case vocabulary.DataTypeEntityID:
		if _, known := entities[text]; !known {
			return fmt.Sprintf("%v is not an entity of the program", t.Object)
		}
	case vocabulary.DataTypeInt:
		// Stored numbers come back from JSON as float64.
		switch n := t.Object.(type) {
		case int:
		case float64:
			if n != math.Trunc(n) {
				return fmt.Sprintf("%v is not a whole number", n)
			}
		default:
			return fmt.Sprintf("%v is not a number", n)
		}
	case vocabulary.DataTypeString:
		if !isText || text == "" {
			return fmt.Sprintf("%v is not text", t.Object)
		}
	}
	if strings.HasSuffix(t.Predicate, "-date") && (!calendarDay.MatchString(text) || t.Datatype != "xsd:date") {
		return text + " is not a calendar day"
	}
	if t.Predicate == "work.item.state" && text != "open" && text != "closed" {
		return text + " is neither open nor closed"
	}
	return ""
}

// answer is one question about a program with its answer written by hand.
type answer struct {
	question string
	got      func(p *program) []string
	want     []string
}

func forward(subject, predicate string, want ...string) answer {
	return answer{subject + " " + predicate, func(p *program) []string { return p.objects(subject, predicate) }, want}
}

func back(predicate, object string, want ...string) answer {
	return answer{"what " + predicate + " " + object, func(p *program) []string { return p.subjects(predicate, object) }, want}
}

func (p *program) wrongAnswers(answers []answer) []string {
	var wrong []string
	for _, a := range answers {
		if got := a.got(p); !slices.Equal(got, a.want) {
			wrong = append(wrong, fmt.Sprintf("%s = %v, want %v", a.question, got, a.want))
		}
	}
	return wrong
}

// softwareProgram is the C360 program of configs/portfolio-c360.json with a
// few of its GitHub issues.
func softwareProgram(t *testing.T) (*program, []answer) {
	t.Helper()
	doc, err := portfolio.LoadFile("../../../configs/portfolio-c360.json")
	if err != nil {
		t.Fatal(err)
	}
	const issues = "https://github.com/C360Studio/semteams/issues/"
	p := &program{}
	for _, prog := range doc.Programs {
		programID := p.observed("portfolio", "program", prog.ID, prog.Name, "program:"+prog.ID, "")
		for _, project := range prog.Projects {
			id := p.observed("portfolio", "project", project.ID, project.Name, "project:"+project.ID, "")
			p.say(id, "work.relation.part-of", programID)
		}
	}
	epic := p.observed("github", "item", "semteams-492", "Work system", "c360studio/semteams#492", issues+"492")
	pack := p.observed("github", "item", "semteams-490", "Work vocabulary", "c360studio/semteams#490", issues+"490")
	writer := p.observed("github", "item", "semteams-464", "Run reference writer", "c360studio/semteams#464", issues+"464")
	person := p.observed("github", "person", "octocat", "Octo Cat", "github:octocat", "https://github.com/octocat")
	goal := p.native("goal", "one-work-system", "One system for all work")
	semteams := "acme.dep1.portfolio.work.project.semteams"
	for _, item := range []string{epic, pack, writer} {
		p.say(item, "work.relation.part-of", semteams)
		p.say(item, "work.item.state", "open")
	}
	p.say(pack, "work.item.status", "In Progress")
	p.say(pack, "work.relation.parent", epic)
	p.say(writer, "work.relation.blocked-by", pack)
	p.say(pack, "work.relation.assigned-to", person)
	p.say(epic, "work.relation.serves", goal)

	return p, []answer{
		back("work.relation.part-of", "acme.dep1.portfolio.work.program.c360",
			"acme.dep1.portfolio.work.project.semengine",
			"acme.dep1.portfolio.work.project.semstreams",
			"acme.dep1.portfolio.work.project.semteams"),
		back("work.relation.part-of", semteams,
			"acme.dep1.github.work.item.semteams-464",
			"acme.dep1.github.work.item.semteams-490",
			"acme.dep1.github.work.item.semteams-492"),
		back("work.relation.parent", epic, "acme.dep1.github.work.item.semteams-490"),
		forward(writer, "work.relation.blocked-by", "acme.dep1.github.work.item.semteams-490"),
		back("work.relation.serves", goal, "acme.dep1.github.work.item.semteams-492"),
		back("work.source.key", "c360studio/semteams#490", "acme.dep1.github.work.item.semteams-490"),
	}
}

// hardwareProgram is an invented program that mixes software with parts, a
// launch document and money.
func hardwareProgram() (*program, []answer) {
	p := &program{}
	rover := p.native("program", "rover", "Rover")
	chassis := p.native("project", "chassis", "Chassis")
	control := p.native("project", "control", "Control software")
	launch := p.native("project", "launch", "Launch")
	for _, project := range []string{chassis, control, launch} {
		p.say(project, "work.relation.part-of", rover)
	}

	ship := p.native("goal", "ship", "Ship the first rover")
	drive := p.native("goal", "drive", "Drive one kilometre")
	p.say(drive, "work.relation.parent", ship)
	p.say(rover, "work.relation.serves", ship)
	p.say(chassis, "work.relation.serves", drive)

	motors := p.native("item", "motors", "Buy the motors")
	mount := p.native("item", "mount", "Check the motor mount")
	deck := p.native("item", "deck", "Review the launch deck")
	firmware := p.observed("github", "item", "control-7", "Motor driver", "example/control#7", "https://github.com/example/control/issues/7")
	p.say(motors, "work.relation.part-of", chassis)
	p.say(mount, "work.relation.part-of", chassis)
	p.say(mount, "work.relation.parent", motors)
	p.say(deck, "work.relation.part-of", launch)
	p.say(firmware, "work.relation.part-of", chassis)
	p.say(firmware, "work.relation.part-of", control)
	p.say(firmware, "work.relation.blocked-by", motors)
	p.say(firmware, "work.relation.serves", drive)
	p.say(motors, "work.item.state", "closed")
	p.say(motors, "work.item.priority", "High")
	p.sayDay(motors, "work.item.start-date", "2027-02-01")
	p.sayDay(motors, "work.item.due-date", "2027-03-01")

	buyer := p.native("person", "buyer", "The buyer")
	p.say(motors, "work.relation.assigned-to", buyer)

	document := func(instance, title string) string {
		return p.observed("drive", "document", instance, title, "drive:"+instance, "https://drive.example/"+instance)
	}
	quote := document("quote", "Motor quote")
	receipt := document("receipt", "Motor receipt")
	slides := document("slides", "Launch deck")
	cad := document("cad", "Mount CAD export")
	p.say(motors, "work.cost.estimated-minor", 124050)
	p.say(motors, "work.cost.actual-minor", 131900)
	p.say(motors, "work.cost.currency", "USD")
	p.say(motors, "work.cost.estimate-supported-by", quote)
	p.say(motors, "work.cost.actual-supported-by", receipt)
	p.say(deck, "work.relation.about", slides)
	p.say(mount, "work.relation.evidenced-by", cad)

	return p, []answer{
		back("work.relation.part-of", rover,
			"acme.dep1.semteams.work.project.chassis",
			"acme.dep1.semteams.work.project.control",
			"acme.dep1.semteams.work.project.launch"),
		forward(firmware, "work.relation.part-of",
			"acme.dep1.semteams.work.project.chassis",
			"acme.dep1.semteams.work.project.control"),
		back("work.relation.parent", motors, "acme.dep1.semteams.work.item.mount"),
		forward(firmware, "work.relation.blocked-by", "acme.dep1.semteams.work.item.motors"),
		back("work.relation.parent", ship, "acme.dep1.semteams.work.goal.drive"),
		back("work.relation.serves", ship, "acme.dep1.semteams.work.program.rover"),
		back("work.relation.serves", drive,
			"acme.dep1.github.work.item.control-7",
			"acme.dep1.semteams.work.project.chassis"),
		forward(deck, "work.relation.about", "acme.dep1.drive.work.document.slides"),
		forward(mount, "work.relation.evidenced-by", "acme.dep1.drive.work.document.cad"),
		forward(motors, "work.cost.estimate-supported-by", "acme.dep1.drive.work.document.quote"),
		forward(motors, "work.cost.actual-supported-by", "acme.dep1.drive.work.document.receipt"),
	}
}

// spec: work-vocabulary / One vocabulary expresses both reference programs
func TestReferenceProgramsFitTheWorkVocabulary(t *testing.T) {
	t.Cleanup(vocabulary.SnapshotRegistry())
	vocab.Register()

	software, softwareAnswers := softwareProgram(t)
	hardware, hardwareAnswers := hardwareProgram()
	for _, tc := range []struct {
		name    string
		program *program
		answers []answer
	}{
		{"software", software, softwareAnswers},
		{"hardware and software", hardware, hardwareAnswers},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, problem := range append(tc.program.check(), tc.program.wrongAnswers(tc.answers)...) {
				t.Error(problem)
			}
		})
	}
}

// spec: work-vocabulary / Work entities name their source of authority
func TestProgramCheckFindsABrokenProgram(t *testing.T) {
	t.Cleanup(vocabulary.SnapshotRegistry())
	vocab.Register()

	motors := entityID("semteams", "item", "motors")
	firmware := entityID("github", "item", "control-7")
	drop := func(p *program, subject, predicate string) {
		p.triples = slices.DeleteFunc(p.triples, func(t message.Triple) bool {
			return t.Subject == subject && t.Predicate == predicate
		})
	}
	for _, tc := range []struct {
		name   string
		damage func(p *program)
		want   string
	}{
		{"undeclared predicate", func(p *program) { p.say(motors, "work.item.colour", "red") }, "not declared"},
		{"missing authority", func(p *program) { drop(p, motors, "work.source.authority") }, "authority []"},
		{"observed without a key", func(p *program) { drop(p, firmware, "work.source.key") }, "key and URL false"},
		{"GitHub item without an address", func(p *program) { drop(p, firmware, "work.source.url") }, "key and URL false"},
		{"fraction of a cent", func(p *program) { p.say(motors, "work.cost.actual-minor", 1319.5) }, "not a whole number"},
		{"second currency", func(p *program) {
			p.say(entityID("semteams", "item", "deck"), "work.cost.currency", "EUR")
		}, "more than one currency"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := hardwareProgram()
			tc.damage(p)
			if got := strings.Join(p.check(), "\n"); !strings.Contains(got, tc.want) {
				t.Errorf("check() = %q, want a problem with %q", got, tc.want)
			}
		})
	}
}

// spec: work-vocabulary / Each cost links to its own documents
func TestSwappedCostDocumentsAreNoticed(t *testing.T) {
	p, answers := hardwareProgram()
	for i := range p.triples {
		switch p.triples[i].Predicate {
		case "work.cost.estimate-supported-by":
			p.triples[i].Predicate = "work.cost.actual-supported-by"
		case "work.cost.actual-supported-by":
			p.triples[i].Predicate = "work.cost.estimate-supported-by"
		}
	}
	if wrong := p.wrongAnswers(answers); len(wrong) != 2 {
		t.Errorf("swapping the quote and the receipt gave %d wrong answers, want 2: %v", len(wrong), wrong)
	}
}

// spec: work-vocabulary / Money and calendar days keep their exact value
func TestCostAndDaySurviveStorageAndExport(t *testing.T) {
	t.Cleanup(vocabulary.SnapshotRegistry())
	vocab.Register()

	p, _ := hardwareProgram()
	motors := entityID("semteams", "item", "motors")
	stored, err := graph.MarshalEntityState(&graph.EntityState{ID: motors, Triples: p.entities()[motors],
		MessageType: message.Type{Domain: "work", Category: "fixture", Version: "v1"}})
	if err != nil {
		t.Fatal(err)
	}
	var read graph.EntityState
	if err := json.Unmarshal(stored, &read); err != nil {
		t.Fatal(err)
	}
	rdf, err := export.SerializeToString(read.Triples, export.NTriples)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<https://semteams.semanticstream.ing/vocab/work#cost-estimated-minor> "124050"^^<http://www.w3.org/2001/XMLSchema#integer>`,
		`<https://semteams.semanticstream.ing/vocab/work#item-due-date> "2027-03-01"^^<http://www.w3.org/2001/XMLSchema#date>`,
	} {
		if !strings.Contains(rdf, want) {
			t.Errorf("exported RDF lacks %s:\n%s", want, rdf)
		}
	}
}
