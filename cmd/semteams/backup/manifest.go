package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	manifestName   = "manifest.json"
	streamsDir     = "streams"
	manifestFormat = 1
)

// manifest lists what a whole backup holds. It is written last, so a backup
// without one did not finish. It shows damage, not tampering: whoever can edit
// the backup can edit the manifest.
type manifest struct {
	Format          int                     `json:"format"`
	CreatedAt       time.Time               `json:"created_at"`
	SemTeamsVersion string                  `json:"semteams_version"`
	NATSVersion     string                  `json:"nats_version"`
	PlatformID      string                  `json:"platform_id"`
	Streams         map[string]streamRecord `json:"streams"`
	// Files maps each file's path, with forward slashes, to its SHA-256.
	Files map[string]string `json:"files"`
}

type streamRecord struct {
	LastSeq   uint64 `json:"last_sequence"`
	Messages  uint64 `json:"messages"`
	Limit     string `json:"messages_kept_for,omitempty"`
	Consumers int    `json:"durable_consumers"`
}

func recordOf(state streamState) streamRecord {
	return streamRecord{LastSeq: state.LastSeq, Messages: state.Messages, Limit: state.Limit, Consumers: len(state.Consumers)}
}

// hashFiles returns the SHA-256 of every file in dir except the manifest.
func hashFiles(dir string) (map[string]string, error) {
	hashes := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		name, err := filepath.Rel(dir, path)
		if err != nil || name == manifestName {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer func() { _ = file.Close() }()
		sum := sha256.New()
		if _, err := io.Copy(sum, file); err != nil {
			return err
		}
		hashes[filepath.ToSlash(name)] = hex.EncodeToString(sum.Sum(nil))
		return nil
	})
	return hashes, err
}

// writeManifest writes the manifest in one step, through a rename.
func writeManifest(dir string, m manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	unfinished := filepath.Join(dir, manifestName+".tmp")
	if err := os.WriteFile(unfinished, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(unfinished, filepath.Join(dir, manifestName))
}

// readManifest reads a backup's manifest and refuses a backup that is not
// exactly what the manifest lists.
func readManifest(dir string) (manifest, error) {
	var m manifest
	data, err := os.ReadFile(filepath.Join(dir, manifestName))
	if errors.Is(err, fs.ErrNotExist) {
		return m, fmt.Errorf("%s has no %s, so it is not a backup or the backup was not finished", dir, manifestName)
	}
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("read %s: %w", manifestName, err)
	}
	if m.Format != manifestFormat {
		return m, fmt.Errorf("the backup has format %d, and this SemTeams reads format %d", m.Format, manifestFormat)
	}
	found, err := hashFiles(dir)
	if err != nil {
		return m, fmt.Errorf("read the backup: %w", err)
	}
	var problems []error
	for _, name := range slices.Sorted(maps.Keys(m.Files)) {
		if hash, ok := found[name]; !ok {
			problems = append(problems, fmt.Errorf("%s is missing", name))
		} else if hash != m.Files[name] {
			problems = append(problems, fmt.Errorf("%s was changed or damaged", name))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(found)) {
		if _, listed := m.Files[name]; !listed {
			problems = append(problems, fmt.Errorf("%s does not belong to the backup", name))
		}
	}
	if len(problems) > 0 {
		return m, fmt.Errorf("the backup cannot be used: %w", errors.Join(problems...))
	}
	return m, nil
}
