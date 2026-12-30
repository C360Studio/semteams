package agenticmodel_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// responsesFixtureDir is where TestOpenAIResponses_CaptureFixtures writes and
// where the responses package's TestResponses_GoldenFixture_Parity reads.
//
// It and checkResponsesCapture live outside the live_llm-tagged recorder file
// so that CI, which never builds that tag, still covers them.
var responsesFixtureDir = filepath.Join("..", "modelwire", "responses", "testdata")

// checkResponsesCapture reports why a capture into dir must not start. Without
// overwrite, any committed fixture stops the whole run: the recorded requests
// and responses belong to one conversation, so filling in only the missing
// files would pair a new request with an old response.
func checkResponsesCapture(dir string, overwrite bool) error {
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("fixture directory: %w", err)
	}
	if overwrite {
		return nil
	}
	existing, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return fmt.Errorf("list fixtures in %s: %w", dir, err)
	}
	if len(existing) > 0 {
		return fmt.Errorf("%s already holds %d fixtures; set CAPTURE_OVERWRITE=1 to replace them", dir, len(existing))
	}
	return nil
}

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestCheckResponsesCapture(t *testing.T) {
	empty := t.TempDir()
	occupied := t.TempDir()
	if err := os.WriteFile(filepath.Join(occupied, "request_simple_text.json"), []byte("sentinel"), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(empty, "missing")

	tests := []struct {
		name      string
		dir       string
		overwrite bool
		wantErr   bool
	}{
		{"empty directory", empty, false, false},
		{"existing fixture is protected", occupied, false, true},
		{"existing fixture with overwrite", occupied, true, false},
		{"missing directory", missing, false, true},
		{"missing directory with overwrite", missing, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkResponsesCapture(tt.dir, tt.overwrite); (err != nil) != tt.wantErr {
				t.Errorf("checkResponsesCapture() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestResponsesFixtureDirHoldsCommittedFixtures(t *testing.T) {
	if _, err := os.Stat(filepath.Join(responsesFixtureDir, "request_simple_text.json")); err != nil {
		t.Errorf("recorder does not target the committed fixtures: %v", err)
	}
}
