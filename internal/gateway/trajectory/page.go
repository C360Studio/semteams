// The strict page check in this file is adapted from frozen SemStreams
// gateway/graph-gateway/component.go:2092-2120 at
// 8b99efe9c66a4faa4fa509f9f62cc6bad8392128, used under the MIT License:
//
// Copyright (c) 2025 C360
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.

package trajectory

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/c360studio/semteams/internal/agentic"
)

// requiredPageKeys are the TrajectoryPage keys a responder must send even when
// their values are zero, so a page that silently dropped a field is refused
// rather than answered with Go zero values.
var requiredPageKeys = []string{
	"schema_version", "loop_id", "coverage", "observed_totals", "terminal_observed", "facts",
}

// validatePage refuses anything but exactly one TrajectoryPage with no unknown
// fields, no trailing value, v1 observed-coverage metadata and every required
// key. The caller answers the responder's bytes verbatim only when it passes.
func validatePage(data []byte) error {
	var page agentic.TrajectoryPage
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&page); err != nil {
		return fmt.Errorf("decode agentic.query.trajectory response: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("multiple JSON values are not admitted")
		}
		return fmt.Errorf("decode agentic.query.trajectory response trailer: %w", err)
	}
	if page.SchemaVersion != agentic.TrajectorySchemaV1 || page.LoopID == "" || page.Coverage != "observed" {
		return errors.New("agentic.query.trajectory response has invalid page metadata")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return fmt.Errorf("inspect agentic.query.trajectory response: %w", err)
	}
	for _, required := range requiredPageKeys {
		if _, ok := fields[required]; !ok {
			return fmt.Errorf("agentic.query.trajectory response missing %q", required)
		}
	}
	return nil
}
