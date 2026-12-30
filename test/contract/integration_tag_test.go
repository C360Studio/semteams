package contract

import (
	"go/build"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// goFilesTheIntegrationTagExcludes lists the Go files under root that a build selects without the
// integration tag and not with it. It skips the directories ./... skips, and ui/node_modules.
func goFilesTheIntegrationTagExcludes(root string) ([]string, error) {
	untagged := build.Default
	untagged.BuildTags = []string{"race"}
	tagged := build.Default
	tagged.BuildTags = []string{"race", "integration"}

	var excluded []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != root && (name == "testdata" || name == "node_modules" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") {
			return nil
		}
		without, err := untagged.MatchFile(filepath.Dir(path), name)
		if err != nil {
			return err
		}
		with, err := tagged.MatchFile(filepath.Dir(path), name)
		if err != nil {
			return err
		}
		if without && !with {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			excluded = append(excluded, filepath.ToSlash(rel))
		}
		return nil
	})
	return excluded, err
}

// The gate runs the Go tests once, with -tags=integration (#505), so a file built only without the
// tag would be tested nowhere.
//
// spec: openspec/specs/repository-governance/spec.md#Requirement: Repository CI runs the obvious repository checks
func TestIntegrationTagExcludesNoGoFile(t *testing.T) {
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatalf("findRepoRoot: %v", err)
	}
	excluded, err := goFilesTheIntegrationTagExcludes(repoRoot)
	if err != nil {
		t.Fatalf("scan Go files: %v", err)
	}
	if len(excluded) > 0 {
		t.Errorf("the gate tests Go only with -tags=integration, so these files are never tested; "+
			"drop the constraint that excludes integration: %s", strings.Join(excluded, ", "))
	}

	t.Run("detects_excluded_files", func(t *testing.T) {
		root := t.TempDir()
		for rel, constraint := range map[string]string{
			"plain_test.go":        "",
			"tagged_test.go":       "//go:build integration\n\n",
			"other_tag_test.go":    "//go:build live_llm\n\n",
			"excluded_test.go":     "//go:build !integration\n\n",
			"pkg/combined_test.go": "//go:build !integration && !live_llm\n\n",
			"testdata/skipped.go":  "//go:build !integration\n\n",
		} {
			path := filepath.Join(root, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatalf("mkdir for %s: %v", rel, err)
			}
			if err := os.WriteFile(path, []byte(constraint+"package p\n"), 0o644); err != nil {
				t.Fatalf("write %s: %v", rel, err)
			}
		}
		got, err := goFilesTheIntegrationTagExcludes(root)
		if err != nil {
			t.Fatalf("scan fixture: %v", err)
		}
		want := []string{"excluded_test.go", "pkg/combined_test.go"}
		if !slices.Equal(got, want) {
			t.Errorf("excluded files = %v, want %v", got, want)
		}
	})
}
