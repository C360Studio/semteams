package backup

import (
	"context"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nats-io/jsm.go"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// restoreBackup fills an empty NATS server from a whole backup and checks the
// result against the manifest.
func restoreBackup(ctx context.Context, nc *nats.Conn, dir, version string, out io.Writer) error {
	m, err := readManifest(dir)
	if err != nil {
		return err
	}
	js, err := jetstream.New(nc)
	if err != nil {
		return err
	}
	present, err := readStates(ctx, js, nil)
	if err != nil {
		return err
	}
	if len(present) > 0 {
		return fmt.Errorf("the NATS server is in use (it holds %s): restore only into an empty one, with SemTeams stopped",
			strings.Join(slices.Sorted(maps.Keys(present)), ", "))
	}
	if err := warnAboutVersions(m, version, nc.ConnectedServerVersion(), out); err != nil {
		return err
	}
	if err := fillStreams(ctx, nc, js, dir, m, out); err != nil {
		return fmt.Errorf("the restore did not finish, so the NATS server holds only part of the backup: "+
			"delete its NATS storage before you try again: %w", err)
	}
	return reportRestore(m, out)
}

func warnAboutVersions(m manifest, version, natsVersion string, out io.Writer) error {
	for _, v := range []struct{ name, then, now string }{
		{"SemTeams", m.SemTeamsVersion, version}, {"NATS", m.NATSVersion, natsVersion},
	} {
		if v.then == v.now {
			continue
		}
		if _, err := fmt.Fprintf(out, "Warning: the backup was made with %s %s and this is %s. Restoring into another version is not tested.\n",
			v.name, v.then, v.now); err != nil {
			return err
		}
	}
	return nil
}

func fillStreams(ctx context.Context, nc *nats.Conn, js jetstream.JetStream, dir string, m manifest, out io.Writer) error {
	manager, err := jsm.New(nc)
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(m.Streams)) {
		if _, _, err := manager.RestoreSnapshotFromDirectory(ctx, name, filepath.Join(dir, streamsDir, name)); err != nil {
			return fmt.Errorf("restore stream %s: %w", name, err)
		}
		if _, err := fmt.Fprintf(out, "restored %s\n", name); err != nil {
			return err
		}
	}
	states, err := readStates(ctx, js, nil)
	if err != nil {
		return err
	}
	if wrong := differences(m.Streams, states); len(wrong) > 0 {
		return fmt.Errorf("these streams are not as in the backup: %s", strings.Join(wrong, ", "))
	}
	return nil
}

// differences names every stream that is not as its record says. Messages past
// their limit may be gone, so their count is not compared.
func differences(want map[string]streamRecord, states map[string]streamState) []string {
	got := map[string]streamRecord{}
	for name, state := range states {
		got[name] = recordOf(state)
	}
	var wrong []string
	for _, name := range slices.Sorted(maps.Keys(want)) {
		expected, actual := want[name], got[name]
		if expected.Limit != "" {
			expected.Messages = actual.Messages
		}
		if expected != actual {
			wrong = append(wrong, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(got)) {
		if _, listed := want[name]; !listed {
			wrong = append(wrong, name)
		}
	}
	return wrong
}

func reportRestore(m manifest, out io.Writer) error {
	var expiring []string
	for _, name := range slices.Sorted(maps.Keys(m.Streams)) {
		if limit := m.Streams[name].Limit; limit != "" {
			expiring = append(expiring, fmt.Sprintf("  %s (%s)", name, limit))
		}
	}
	_, err := fmt.Fprintf(out, `Restored %s from the backup of %s.
These streams keep messages for a limited time. What was older than that is gone:
%s
Work that was running when the backup was made can run again, model calls included, or need you to start it again.
Never run this deployment and the old one together: they have the same platform ID.
`, m.PlatformID, m.CreatedAt.Format("2006-01-02 15:04 MST"), strings.Join(expiring, "\n"))
	return err
}
