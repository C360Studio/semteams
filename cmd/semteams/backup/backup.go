package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/c360studio/semengine/graph"
	"github.com/nats-io/jsm.go"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

const notIncluded = `Not in the backup, so copy these yourself: the configuration file, the portfolio file, the sign-in file,
secrets, and report files that agents wrote to disk.
The backup is not encrypted. It holds names, chats, document text and costs: keep it on an encrypted disk.
`

// takeBackup copies every stream once. SemTeams and every other writer should be
// stopped. Comparing the streams before and after catches one that is working,
// and cannot prove that none is running.
func takeBackup(ctx context.Context, nc *nats.Conn, dir, version string, out io.Writer) (err error) {
	js, err := jetstream.New(nc)
	if err != nil {
		return err
	}
	platform, err := platformID(ctx, js)
	if err != nil {
		return err
	}
	if err := prepareDirectory(dir); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(fmt.Errorf("the backup failed: %w", err), os.RemoveAll(filepath.Join(dir, streamsDir)))
		}
	}()

	before, err := readStates(ctx, js, leftOut)
	if err != nil {
		return err
	}
	if err := copyStreams(ctx, nc, dir, slices.Sorted(maps.Keys(before)), out); err != nil {
		return err
	}
	after, err := readStates(ctx, js, leftOut)
	if err != nil {
		return err
	}
	if changed := changes(before, after); len(changed) > 0 {
		return fmt.Errorf("something changed during the copy (%s): stop SemTeams and anything else that uses this NATS server, "+
			"then try again", strings.Join(changed, "; "))
	}

	m := manifest{
		Format: manifestFormat, CreatedAt: time.Now().UTC(), SemTeamsVersion: version,
		NATSVersion: nc.ConnectedServerVersion(), PlatformID: platform, Streams: map[string]streamRecord{},
	}
	for name, state := range before {
		m.Streams[name] = recordOf(state)
	}
	if m.Files, err = hashFiles(dir); err != nil {
		return err
	}
	if err := writeManifest(dir, m); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Backed up %s to %s.\n%s", platform, dir, notIncluded)
	return err
}

// platformID reads the deployment's ID, which SemEngine keeps in the
// configuration bucket (platformIdentityRecord in config/manager.go at
// v0.1.0-beta.1). A server without one never ran SemTeams.
func platformID(ctx context.Context, js jetstream.JetStream) (string, error) {
	buckets := js.KeyValueStoreNames(ctx)
	var ids []string
	for bucket := range buckets.Name() {
		if !strings.HasPrefix(bucket, graph.BucketSemEngineConfig+"_") {
			continue
		}
		kv, err := js.KeyValue(ctx, bucket)
		if err != nil {
			return "", fmt.Errorf("open %s: %w", bucket, err)
		}
		entry, err := kv.Get(ctx, "platform_identity")
		if err != nil {
			return "", fmt.Errorf("read the platform ID in %s: %w", bucket, err)
		}
		var record struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(entry.Value(), &record); err != nil || record.ID == "" {
			return "", fmt.Errorf("the platform ID in %s cannot be read", bucket)
		}
		ids = append(ids, record.ID)
	}
	if err := buckets.Error(); err != nil {
		return "", fmt.Errorf("list the buckets: %w", err)
	}
	if len(ids) == 0 {
		return "", fmt.Errorf("the NATS server in %s holds no SemTeams configuration, so there is nothing to back up", envNATSURLs)
	}
	slices.Sort(ids)
	return strings.Join(ids, ", "), nil
}

// prepareDirectory creates dir, or takes an empty one, for its owner only.
func prepareDirectory(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if len(entries) > 0 {
		return fmt.Errorf("%s is not empty: give a new directory", dir)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.Chmod(dir, 0o700)
}

func copyStreams(ctx context.Context, nc *nats.Conn, dir string, names []string, out io.Writer) error {
	manager, err := jsm.New(nc)
	if err != nil {
		return err
	}
	for _, name := range names {
		stream, err := manager.LoadStream(name)
		if err != nil {
			return fmt.Errorf("open stream %s: %w", name, err)
		}
		target := filepath.Join(dir, streamsDir, name)
		if _, err := stream.SnapshotToDirectory(ctx, target, jsm.SnapshotConsumers(), jsm.SnapshotHealthCheck()); err != nil {
			return fmt.Errorf("copy stream %s: %w", name, err)
		}
		files, err := os.ReadDir(target)
		if err != nil {
			return err
		}
		for _, file := range files {
			if err := os.Chmod(filepath.Join(target, file.Name()), 0o600); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintf(out, "copied %s\n", name); err != nil {
			return err
		}
	}
	return nil
}
