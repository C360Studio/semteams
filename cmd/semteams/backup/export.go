package backup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"time"

	"github.com/c360studio/semengine/graph"
	"github.com/c360studio/semengine/graph/kvcatalog"
	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semengine/vocabulary"
	"github.com/c360studio/semengine/vocabulary/export"
)

const (
	rdfType = "http://www.w3.org/1999/02/22-rdf-syntax-ns#type"
	// workEntities matches org.platform.system.work.type.instance.
	workEntities = "*.*.*.work.*.*"

	connectBudget = 10 * time.Second
	closeBudget   = 5 * time.Second
)

// exportWork writes the current values of every work entity to a new file. A
// new work type or predicate needs no change here once the vocabulary has it.
func exportWork(ctx context.Context, url, path string, out io.Writer) error {
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(fmt.Errorf("%s exists already: give a new file", path), err)
	}
	entities, err := readWork(ctx, url)
	if err != nil {
		return fmt.Errorf("the export failed: %w", err)
	}
	document, err := encodeWork(entities)
	if err != nil {
		return fmt.Errorf("the export failed: %w", err)
	}
	if err := writeNewFile(path, document); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Exported %d work entities to %s. The file can hold costs and names.\n", len(entities), path)
	return err
}

func readWork(ctx context.Context, url string) ([]graph.EntityState, error) {
	client, err := natsclient.NewClient(url, natsclient.WithMaxReconnects(0), natsclient.WithName("semteams-export"))
	if err != nil {
		return nil, err
	}
	connectCtx, cancel := context.WithTimeout(ctx, connectBudget)
	defer cancel()
	if err := client.Connect(connectCtx); err != nil {
		return nil, fmt.Errorf("connect to the NATS server in %s: %w", envNATSURLs, err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeBudget)
		defer cancel()
		_ = client.Close(closeCtx)
	}()

	reader, err := kvcatalog.OpenCatalogReader(ctx, client, graph.BucketEntityStates)
	if err != nil {
		return nil, err
	}
	keys, err := natsclient.FilteredKeys(ctx, reader, workEntities)
	if err != nil {
		return nil, fmt.Errorf("list the work entities: %w", err)
	}
	entities := make([]graph.EntityState, len(keys))
	for i, key := range keys {
		entry, err := reader.Get(ctx, key)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", key, err)
		}
		if err := graph.UnmarshalEntityState(key, entry.Value(), &entities[i]); err != nil {
			return nil, fmt.Errorf("read %s: %w", key, err)
		}
	}
	return entities, nil
}

// encodeWork writes the entities as JSON-LD and checks that no statement was
// left out, because the exporter skips one it cannot write without an error.
func encodeWork(entities []graph.EntityState) ([]byte, error) {
	var statements []message.Triple
	for _, entity := range entities {
		id, err := message.ParseEntityID(entity.ID)
		if err != nil {
			return nil, err
		}
		kind := vocabulary.GetEntityTypeMetadata(id.Domain + "." + id.Type)
		if kind == nil {
			return nil, fmt.Errorf("%s has a type that is not in the vocabulary", entity.ID)
		}
		statements = append(statements, message.Triple{Subject: entity.ID, Predicate: rdfType, Object: kind.ClassIRI})
		for _, statement := range entity.Triples {
			statements = append(statements, keepText(statement))
		}
	}
	var document bytes.Buffer
	if err := export.Serialize(&document, statements, export.JSONLD); err != nil {
		return nil, err
	}
	return asGraph(document.Bytes(), len(statements))
}

// asGraph gives the file one shape, a list of entities in "@graph", because the
// exporter writes a single entity without the list. It fails when the list
// holds another number of statements than were given to the exporter.
func asGraph(document []byte, statements int) ([]byte, error) {
	var top map[string]any
	decoder := json.NewDecoder(bytes.NewReader(document))
	decoder.UseNumber() // an amount keeps its digits
	if err := decoder.Decode(&top); err != nil {
		return nil, fmt.Errorf("read back the export: %w", err)
	}
	nodes, listed := top["@graph"].([]any)
	if !listed {
		only := maps.Clone(top)
		delete(only, "@context")
		nodes = []any{}
		if len(only) > 0 {
			nodes = append(nodes, only)
		}
		top = map[string]any{"@context": top["@context"], "@graph": nodes}
	}
	written := 0
	for _, node := range nodes {
		for name, value := range node.(map[string]any) {
			if several, ok := value.([]any); ok {
				written += len(several)
			} else if name != "@id" {
				written++
			}
		}
	}
	if written != statements {
		return nil, fmt.Errorf("%d of %d statements could not be written", statements-written, statements)
	}
	data, err := json.MarshalIndent(top, "", "  ")
	return append(data, '\n'), err
}

// keepText marks the value of a text predicate as text. Without the mark the
// exporter turns a title that is only a web address, or looks like an entity
// ID, into a link (vocabulary/export/object.go classifyString at SemEngine
// v0.1.0-beta.1).
func keepText(statement message.Triple) message.Triple {
	predicate := vocabulary.GetPredicateMetadata(statement.Predicate)
	_, text := statement.Object.(string)
	if text && statement.Datatype == "" && predicate != nil && predicate.DataType == vocabulary.DataTypeString {
		statement.Datatype = "xsd:string"
	}
	return statement
}

func writeNewFile(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if err = errors.Join(err, file.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}
