package contract

import (
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const frozenSemStreamsModule = "github.com/c360studio/semstreams"

// isSemStreamsPath reports whether path is the frozen module or one of its
// packages. A prefix such as github.com/c360studio/semstreamsx is not.
func isSemStreamsPath(path string) bool {
	return path == frozenSemStreamsModule || strings.HasPrefix(path, frozenSemStreamsModule+"/")
}

// semStreamsGuardSkipDir names directories that hold no repository Go source:
// VCS metadata, npm installs, nested worktrees, and build output.
func semStreamsGuardSkipDir(name string) bool {
	switch name {
	case ".git", "node_modules", ".worktrees", ".svelte-kit", "build", "dist":
		return true
	}
	return false
}

// findSemStreamsReintroductions walks root and returns one finding per Go
// import declaration of the frozen module or a subpackage, and per go.mod
// directive naming it. Imports are read with go/parser (ImportsOnly), which
// ignores build constraints, so test and build-tagged files are covered.
// Strings, comments and constants never count: only import declarations and
// go.mod directives do. A file that does not parse fails closed.
func findSemStreamsReintroductions(root string) ([]string, error) {
	var findings []string
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path != root && semStreamsGuardSkipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case strings.HasSuffix(d.Name(), ".go"):
			file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				return fmt.Errorf("parse imports of %s: %w", rel, err)
			}
			for _, imp := range file.Imports {
				importPath, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					return fmt.Errorf("unquote import in %s: %w", rel, err)
				}
				if isSemStreamsPath(importPath) {
					findings = append(findings, fmt.Sprintf("%s:%d imports %s", rel, fset.Position(imp.Pos()).Line, importPath))
				}
			}
		case d.Name() == "go.mod":
			modFindings, err := goModSemStreamsDirectives(path)
			if err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			for _, f := range modFindings {
				findings = append(findings, rel+" "+f)
			}
		}
		return nil
	})
	sort.Strings(findings)
	return findings, err
}

// goModSemStreamsDirectives reads one go.mod through `go mod edit -json`, so
// the module file is parsed by the toolchain rather than by a new dependency.
func goModSemStreamsDirectives(goModPath string) ([]string, error) {
	out, err := exec.Command("go", "mod", "edit", "-json", goModPath).Output()
	if err != nil {
		return nil, fmt.Errorf("go mod edit -json: %w", err)
	}
	type modPath struct {
		Path string `json:"Path"`
	}
	var mod struct {
		Require []modPath `json:"Require"`
		Exclude []modPath `json:"Exclude"`
		Replace []struct {
			Old modPath `json:"Old"`
			New modPath `json:"New"`
		} `json:"Replace"`
		Tool []modPath `json:"Tool"`
	}
	if err := json.Unmarshal(out, &mod); err != nil {
		return nil, fmt.Errorf("decode go mod edit -json: %w", err)
	}
	var findings []string
	for _, r := range mod.Require {
		if isSemStreamsPath(r.Path) {
			findings = append(findings, "requires "+r.Path)
		}
	}
	for _, e := range mod.Exclude {
		if isSemStreamsPath(e.Path) {
			findings = append(findings, "excludes "+e.Path)
		}
	}
	for _, r := range mod.Replace {
		if isSemStreamsPath(r.Old.Path) || isSemStreamsPath(r.New.Path) {
			findings = append(findings, "replaces "+r.Old.Path+" => "+r.New.Path)
		}
	}
	for _, tool := range mod.Tool {
		if isSemStreamsPath(tool.Path) {
			findings = append(findings, "tool "+tool.Path)
		}
	}
	return findings, nil
}

// TestNoSemStreamsImports fails, naming the file, when any Go file in the
// repository imports the frozen SemStreams module or any go.mod names it.
// Provenance constants, comments and fixture strings stay allowed; there is
// no exemption list (#404 design D5).
//
// spec: openspec/changes/semengine-swap/specs/runtime-composition/spec.md#Requirement: SemEngine-only module graph
func TestNoSemStreamsImports(t *testing.T) {
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatalf("findRepoRoot: %v", err)
	}
	findings, err := findSemStreamsReintroductions(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) > 0 {
		t.Fatalf("SemStreams was reintroduced; SemTeams builds on SemEngine only:\n  %s", strings.Join(findings, "\n  "))
	}
}

// TestNoSemStreamsImportsSensitivity proves the guard reads what it claims: a
// fixture tree with real imports (plain, test, build-tagged, subpackage) and
// go.mod directives is caught, and the provenance shapes the guard must allow
// (string constants, comments, lookalike modules) are not.
//
// spec: openspec/changes/semengine-swap/specs/runtime-composition/spec.md#Requirement: SemEngine-only module graph
func TestNoSemStreamsImportsSensitivity(t *testing.T) {
	root := t.TempDir()
	writeLedgerFixtureFiles(t, root, map[string]string{
		"go.mod":                    "module example.com/fixture\n\ngo 1.26\n\nrequire github.com/c360studio/semstreams v1.0.0\n\nreplace github.com/c360studio/semstreams/agentic => ../donor\n",
		"a/plain.go":                "package a\n\nimport \"github.com/c360studio/semstreams\"\n",
		"a/sub_test.go":             "package a\n\nimport (\n\t\"testing\"\n\tagentic \"github.com/c360studio/semstreams/agentic\"\n)\n",
		"b/tagged.go":               "//go:build integration\n\npackage b\n\nimport _ \"github.com/c360studio/semstreams/natsclient\"\n",
		"node_modules/x/ignored.go": "package x\n\nimport \"github.com/c360studio/semstreams\"\n",
		"c/provenance.go":           "package c\n\n// Copied from github.com/c360studio/semstreams/agentic.\nconst donor = \"github.com/c360studio/semstreams\"\n",
		"c/lookalike.go":            "package c\n\nimport \"github.com/c360studio/semstreamsx/agentic\"\n",
		"d/go.mod":                  "module example.com/d\n\ngo 1.26\n",
	})
	findings, err := findSemStreamsReintroductions(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"a/plain.go:3 imports github.com/c360studio/semstreams",
		"a/sub_test.go:5 imports github.com/c360studio/semstreams/agentic",
		"b/tagged.go:5 imports github.com/c360studio/semstreams/natsclient",
		"go.mod replaces github.com/c360studio/semstreams/agentic => ../donor",
		"go.mod requires github.com/c360studio/semstreams",
	}
	if strings.Join(findings, "\n") != strings.Join(want, "\n") {
		t.Fatalf("findings:\n  %s\nwant:\n  %s", strings.Join(findings, "\n  "), strings.Join(want, "\n  "))
	}

	writeLedgerFixtureFiles(t, root, map[string]string{"e/broken.go": "package e\n\nimport (\n"})
	if _, err := findSemStreamsReintroductions(root); err == nil || !strings.Contains(err.Error(), "e/broken.go") {
		t.Fatalf("an unparsable Go file must fail closed naming the file, got %v", err)
	}
}
