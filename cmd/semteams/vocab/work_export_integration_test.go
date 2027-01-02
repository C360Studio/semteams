//go:build integration

package vocab_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/vocabulary"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/require"

	"github.com/c360studio/semteams/cmd/semteams/backup"
	"github.com/c360studio/semteams/cmd/semteams/vocab"
	"github.com/c360studio/semteams/internal/natstest"
)

// storeProgram writes a program's entities where graph-ingest keeps them.
func storeProgram(t *testing.T, p *program) (jetstream.KeyValue, string) {
	t.Helper()
	t.Cleanup(vocabulary.SnapshotRegistry())
	vocab.Register()
	b := natstest.New(t)
	t.Setenv("SEMTEAMS_NATS_URLS", b.URL)
	kv, err := b.CreateKVBucket(t.Context(), graph.BucketEntityStates)
	require.NoError(t, err)
	for id, triples := range p.entities() {
		data, err := graph.MarshalEntityState(&graph.EntityState{ID: id, Triples: triples,
			MessageType: message.Type{Domain: "work", Category: "fixture", Version: "v1"}})
		require.NoError(t, err)
		_, err = kv.Put(t.Context(), id, data)
		require.NoError(t, err)
	}
	return kv, filepath.Join(t.TempDir(), "work.jsonld")
}

func exportTo(t *testing.T, path string) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	return backup.Run(ctx, []string{"export", path}, "v-test", io.Discard)
}

// readExport reads the file as plain JSON into "name value" lines for each
// entity. A link's value is in angle brackets, text is in quotes, a day is bare.
func readExport(t *testing.T, path string) map[string][]string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var file struct {
		Graph []map[string]any `json:"@graph"`
	}
	require.NoError(t, json.Unmarshal(data, &file))
	shorten := strings.NewReplacer(
		"https://semengine.semanticstream.ing/entities/acme/dep1/", "",
		"https://semteams.semanticstream.ing/vocab/work#", "",
		"https://www.commoncoreontologies.org/", "cco:",
		"http://www.w3.org/1999/02/22-rdf-syntax-ns#", "rdf:")
	show := func(value any) string {
		switch v := value.(type) {
		case string:
			return fmt.Sprintf("%q", v)
		case float64:
			return fmt.Sprintf("%.0f", v)
		case map[string]any:
			if id, link := v["@id"]; link {
				return "<" + shorten.Replace(id.(string)) + ">"
			}
			return fmt.Sprint(v["@value"])
		}
		return fmt.Sprintf("unexpected %T", value)
	}
	out := map[string][]string{}
	for _, node := range file.Graph {
		lines := []string{}
		for name, value := range node {
			if name == "@id" {
				continue
			}
			values, several := value.([]any)
			if !several {
				values = []any{value}
			}
			for _, v := range values {
				lines = append(lines, shorten.Replace(name)+" "+show(v))
			}
		}
		slices.Sort(lines)
		out[shorten.Replace(node["@id"].(string))] = lines
	}
	return out
}

// spec: backup-and-export / Work can be exported as JSON-LD
func TestExportWritesTheMixedProgram(t *testing.T) {
	p, _ := hardwareProgram()
	_, path := storeProgram(t, p)
	require.NoError(t, exportTo(t, path))
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	require.Error(t, exportTo(t, path), "a second export replaced the first")

	got := readExport(t, path)
	require.Subset(t, got["github/work/item/control-7"], []string{`source-authority "observed"`, `source-kind "github"`,
		`dc:identifier "example/control#7"`, `source-url "https://github.com/example/control/issues/7"`})
	require.Subset(t, got["semteams/work/item/motors"], []string{`source-authority "native"`, `source-kind "semteams"`})
	for id, lines := range got {
		got[id] = slices.DeleteFunc(lines, func(line string) bool {
			return strings.HasPrefix(line, "source-") || strings.HasPrefix(line, "dc:identifier")
		})
	}
	const goal, person = "rdf:type <cco:ont00000476>", "rdf:type <cco:ont00001262>"
	require.Equal(t, map[string][]string{
		"semteams/work/program/rover": {`dc:title "Rover"`, "rdf:type <Program>", "relation-serves <semteams/work/goal/ship>"},
		"semteams/work/project/chassis": {`dc:title "Chassis"`, "rdf:type <Project>",
			"relation-part-of <semteams/work/program/rover>", "relation-serves <semteams/work/goal/drive>"},
		"semteams/work/project/control": {`dc:title "Control software"`, "rdf:type <Project>", "relation-part-of <semteams/work/program/rover>"},
		"semteams/work/project/launch":  {`dc:title "Launch"`, "rdf:type <Project>", "relation-part-of <semteams/work/program/rover>"},
		"semteams/work/goal/ship":       {`dc:title "Ship the first rover"`, goal},
		"semteams/work/goal/drive":      {`dc:title "Drive one kilometre"`, goal, "relation-parent <semteams/work/goal/ship>"},
		"semteams/work/item/motors": {
			"cost-actual-minor 131900", "cost-actual-supported-by <drive/work/document/receipt>", `cost-currency "USD"`,
			"cost-estimate-supported-by <drive/work/document/quote>", "cost-estimated-minor 124050", `dc:title "Buy the motors"`,
			"item-due-date 2027-03-01", `item-priority "High"`, "item-start-date 2027-02-01", `item-state "closed"`, "rdf:type <Item>",
			"relation-assigned-to <semteams/work/person/buyer>", "relation-part-of <semteams/work/project/chassis>",
		},
		"semteams/work/item/mount": {`dc:title "Check the motor mount"`, "rdf:type <Item>", "relation-evidenced-by <drive/work/document/cad>",
			"relation-parent <semteams/work/item/motors>", "relation-part-of <semteams/work/project/chassis>"},
		"semteams/work/item/deck": {"cco:ont00001808 <drive/work/document/slides>", `dc:title "Review the launch deck"`, "rdf:type <Item>",
			"relation-part-of <semteams/work/project/launch>"},
		"github/work/item/control-7": {`dc:title "Motor driver"`, "rdf:type <Item>", "relation-blocked-by <semteams/work/item/motors>",
			"relation-part-of <semteams/work/project/chassis>", "relation-part-of <semteams/work/project/control>",
			"relation-serves <semteams/work/goal/drive>"},
		"semteams/work/person/buyer":  {`dc:title "The buyer"`, person},
		"drive/work/document/quote":   {`dc:title "Motor quote"`, "rdf:type <Document>"},
		"drive/work/document/receipt": {`dc:title "Motor receipt"`, "rdf:type <Document>"},
		"drive/work/document/slides":  {`dc:title "Launch deck"`, "rdf:type <Document>"},
		"drive/work/document/cad":     {`dc:title "Mount CAD export"`, "rdf:type <Document>"},
	}, got)
}

// spec: backup-and-export / Work can be exported as JSON-LD
func TestExportKeepsTextThatLooksLikeALink(t *testing.T) {
	p := &program{}
	goal := p.native("goal", "ship", "Ship it")
	page := p.native("item", "page", "https://example.com/spec")
	p.say(page, "work.relation.serves", goal)
	p.native("item", "id", goal)
	_, path := storeProgram(t, p)
	require.NoError(t, exportTo(t, path))

	got := readExport(t, path)
	require.Contains(t, got["semteams/work/item/page"], `dc:title "https://example.com/spec"`)
	require.Contains(t, got["semteams/work/item/page"], "relation-serves <semteams/work/goal/ship>")
	require.Contains(t, got["semteams/work/item/id"], `dc:title "acme.dep1.semteams.work.goal.ship"`)
}

// spec: backup-and-export / Work can be exported as JSON-LD
func TestExportOfOneEntityHasTheSameShape(t *testing.T) {
	p := &program{}
	p.native("person", "ada", "Ada")
	_, path := storeProgram(t, p)
	require.NoError(t, exportTo(t, path))
	require.Contains(t, readExport(t, path)["semteams/work/person/ada"], `dc:title "Ada"`)
}

// spec: backup-and-export / Work can be exported as JSON-LD
func TestExportFailsRatherThanLeaveSomethingOut(t *testing.T) {
	for _, tc := range []struct{ name, id, record, want string }{
		{"a record that is not valid", "acme.dep1.semteams.work.item.broken", `{"id":`, "acme.dep1.semteams.work.item.broken"},
		{"a type nobody declared", "acme.dep1.semteams.work.gadget.one",
			`{"id":"acme.dep1.semteams.work.gadget.one","triples":[],"message_type":{"domain":"work","category":"fixture","version":"v1"}}`,
			"acme.dep1.semteams.work.gadget.one"},
		{"a value that cannot be written", "acme.dep1.semteams.work.item.odd",
			`{"id":"acme.dep1.semteams.work.item.odd","triples":[{"subject":"acme.dep1.semteams.work.item.odd",` +
				`"predicate":"work.item.status","object":null,"source":"s","timestamp":"2027-01-01T00:00:00Z","confidence":1}],` +
				`"message_type":{"domain":"work","category":"fixture","version":"v1"}}`, "could not be written"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := hardwareProgram()
			kv, path := storeProgram(t, p)
			_, err := kv.PutString(t.Context(), tc.id, tc.record)
			require.NoError(t, err)
			err = exportTo(t, path)
			require.ErrorContains(t, err, tc.want)
			t.Log(err)
			require.NoFileExists(t, path)
		})
	}
}
