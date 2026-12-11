// Package emitplan implements the SemTeams-local emit_plan tool.
// The tool is the producer side of ADR-038 PR C Phase C2's plan
// milestone: it writes marker triples on the planner's loop entity
// (so downstream rules and the chain milestone subscriber can match
// without parsing JSON), renders a markdown view of the plan to
// docs/plans/<slug>.md, and publishes the typed dev_via_spec.plan.v1
// payload on a stable JetStream subject for audit.
//
// Discipline note (commission-not-omission): this tool mirrors the
// emitartifact / emitspecartifact pattern exactly. The migration
// target is upstream's planned generic write_artifact (ADR-028 §What's
// not built here). When upstream ships, evaluate migration of all
// emit_*_artifact / emit_plan / emit_evidence_summary tools to the
// generic primitive — see ADR-038 D6.
//
// Persona contract: the planner persona supplies typed fields
// (title, goal, context, scope_in/out, epics, depends_on); the tool
// renders the markdown structure with stable headings. Persona owns
// substance; tool owns format. ADR-038 D3.
package emitplan

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"time"

	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/internal/agentic"
	agentictools "github.com/c360studio/semteams/internal/agentic/tools"

	"github.com/c360studio/semteams/cmd/semteams/devviaspec"
	"github.com/c360studio/semteams/cmd/semteams/research"
	"github.com/c360studio/semteams/cmd/semteams/slug"
)

// ToolName is the LLM-facing tool name.
const ToolName = "emit_plan"

// toolSource tags the triples this tool publishes.
const toolSource = "dev-via-spec-emit-plan"

// payloadSubjectPrefix is the JetStream subject namespace under
// which the typed Plan payload is published. Per-loop suffix matches
// the emit_research_artifact / emit_dev_via_spec_artifact convention.
const payloadSubjectPrefix = "dev_via_spec.plan"

// defaultOutputDir is the markdown render target when
// SEMTEAMS_PLAN_DIR is unset. Relative to process working
// directory (the repo root in normal operation).
const defaultOutputDir = ".artifacts/plans"

// envOutputDir is the operator override for the markdown output
// directory. Mirrors SEMTEAMS_RESEARCH_ARTIFACT_DIR — env var, not
// framework config, so it doesn't drift the upstream config schema.
const envOutputDir = "SEMTEAMS_PLAN_DIR"

// Predicate names stamped on the planner's loop entity. ADR-041
// Phase 3 retired the chain.plan.* milestone subscriber, so these
// triples are leaf-state on the researcher-plan loop only — no
// downstream chain-entity propagation. The researcher-architect
// phase that consumes the plan reads it via lineage triples
// (lineage.researcher-plan), not chain.plan.path.
const (
	predicateRevision    = "research.plan.revision"
	predicateEpicCount   = "research.plan.epic-count"
	predicateGeneratedAt = "research.plan.generated-at"
	predicatePath        = "research.plan.path"
)

// PayloadPublisher is the narrow surface the executor uses to
// publish the typed Plan payload onto a stable NATS subject.
// *natsclient.Client satisfies it via core Publish — no JetStream
// ack required (audit, not rule trigger).
type PayloadPublisher interface {
	Publish(ctx context.Context, subject string, data []byte) error
}

// Executor implements agentic.ToolExecutor for emit_plan.
type Executor struct {
	publisher   agentictools.TriplePublisher
	natsPublish PayloadPublisher
	platform    types.PlatformMeta
	logger      *slog.Logger
	outputDir   string
}

// NewExecutor constructs an Executor. outputDir is the directory
// where rendered markdown plans are written; if empty the env var
// SEMTEAMS_PLAN_DIR is checked, then the default "docs/plans".
func NewExecutor(publisher agentictools.TriplePublisher, natsPublish PayloadPublisher, platform types.PlatformMeta, logger *slog.Logger, outputDir string) *Executor {
	if logger == nil {
		logger = slog.Default()
	}
	if outputDir == "" {
		if envDir := strings.TrimSpace(os.Getenv(envOutputDir)); envDir != "" {
			outputDir = envDir
		} else {
			outputDir = defaultOutputDir
		}
	}
	return &Executor{
		publisher:   publisher,
		natsPublish: natsPublish,
		platform:    platform,
		logger:      logger,
		outputDir:   outputDir,
	}
}

// ListTools returns the LLM-facing schema. Args mirror the Plan
// JSON shape directly; loop_id, slug, and produced_at are
// server-supplied — the LLM neither sees nor sets them.
func (e *Executor) ListTools() []agentic.ToolDefinition {
	// depends_on is retained on the schema (and the devviaspec.Plan
	// payload type) for forward-compat, but is vestigial for the only
	// live consumer: emit_plan is research-only (configs/rules/research/
	// {01,05}) and the research arc is plan-first, so there is no upstream
	// research artifact to depend on. The planner persona instructs leaving
	// it unset; when unset the "Depends on" markdown section is omitted.
	// (Pre-ADR-053-Phase-3c the server overrode any LLM guess with the
	// chain entity's canonical value; that chain read is now retired.)
	dependsOnSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"research_artifact_loop": map[string]any{"type": "string", "description": "Loop ID of the upstream research artifact this plan responds to."},
		},
	}
	return []agentic.ToolDefinition{{
		Name:        ToolName,
		Description: "Emit the planner's plan. Supplies typed fields (goal, context, scope_in/out, epics) that the tool renders as a deterministic markdown view, plus marker triples on the loop entity carrying counts and the rendered file path. Additive audit — call once per planner pass before the terminal decide() call; on retry after reviewer rejection, monotonically bump revision.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"revision":   map[string]any{"type": "integer", "minimum": 1, "description": "This pass's revision number, starting at 1 and monotonic across reviewer-rejection retries."},
				"title":      map[string]any{"type": "string", "description": "Optional one-line title for this plan (e.g. \"OSH Meshtastic driver plan\"). Used to derive a stable, human-readable slug for the rendered docs/plans/<slug>.md file. Empty falls back to a loop-id-suffixed slug; supplying a title is preferred for readable git history."},
				"goal":       map[string]any{"type": "string", "description": "Concrete, testable target capability (named interface, endpoint, component, or capability). Single string. Not 'build a driver' — something a downstream agent could verify."},
				"context":    map[string]any{"type": "string", "description": "Why the work matters, naming at least one actor from the upstream research artifact and identifying the integration boundary the work sits at. Single string."},
				"scope_in":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Work items that are explicitly in-scope. Each item is one decomposable description. Persona owns granularity."},
				"scope_out":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Work items explicitly excluded, each with a one-line rationale. Per the research-artifact integration_point coverage discipline."},
				"epics":      map[string]any{"type": "array", "minItems": research.MinSubtopics, "maxItems": research.MaxSubtopics, "items": map[string]any{"type": "string"}, "description": "Interface-level decomposition (1..4 items). Each epic grounds against an actor or integration boundary the context names and maps 1:1 to a parallel gather subtopic. Required (1..4) — a plan with no epics is a goal statement, not a plan."},
				"depends_on": dependsOnSchema,
			},
			"required": []string{"revision", "goal", "context", "epics"},
		},
	}}
}

// Execute parses, validates, renders, stamps triples, publishes payload.
func (e *Executor) Execute(ctx context.Context, call agentic.ToolCall) (agentic.ToolResult, error) {
	if call.Name != ToolName {
		return agentic.ToolResult{
			CallID:    call.ID,
			Name:      call.Name,
			Error:     fmt.Sprintf("unknown tool: %s", call.Name),
			ErrorKind: agentic.ToolErrorNotFound,
		}, nil
	}
	if call.LoopID == "" {
		return agentic.ToolResult{
			CallID:    call.ID,
			Name:      call.Name,
			Error:     "emit_plan invoked without a loop_id; cannot resolve calling loop entity",
			ErrorKind: agentic.ToolErrorInternal,
		}, nil
	}

	plan, err := parseArgsIntoPlan(call.Arguments, call.LoopID)
	if err != nil {
		return agentic.ToolResult{
			CallID:    call.ID,
			Name:      call.Name,
			Error:     err.Error(),
			ErrorKind: agentic.ToolErrorInvalidArgs,
		}, nil
	}
	if err := plan.Validate(); err != nil {
		return agentic.ToolResult{
			CallID:    call.ID,
			Name:      call.Name,
			Error:     fmt.Sprintf("plan validation failed: %v", err),
			ErrorKind: agentic.ToolErrorInvalidArgs,
		}, nil
	}

	loopEntityID := agentic.LoopExecutionEntityID(e.platform.Org, e.platform.Platform, call.LoopID)
	now := plan.ProducedAt

	// Render markdown BEFORE triples so a partial-state retry never
	// stamps a path that doesn't exist on disk. Slug is deterministic
	// per (title, date), so re-renders idempotently overwrite.
	plan.Slug = slug.DeriveDated(plan.Title, call.LoopID, "plan", now)
	relPath, renderErr := e.renderMarkdown(plan)
	if renderErr != nil {
		return agentic.ToolResult{
			CallID:    call.ID,
			Name:      call.Name,
			Error:     fmt.Sprintf("render plan markdown: %v", renderErr),
			ErrorKind: agentic.ToolErrorInternal,
		}, nil
	}

	triples := buildTriples(loopEntityID, plan, relPath, now)
	for _, triple := range triples {
		if err := e.publisher.Append(ctx, []message.Triple{triple}); err != nil {
			return agentic.ToolResult{
				CallID:    call.ID,
				Name:      call.Name,
				Error:     fmt.Sprintf("publish %s triple: %v", triple.Predicate, err),
				ErrorKind: agentic.ToolErrorNetwork,
			}, nil
		}
	}

	subject := payloadSubjectPrefix + "." + call.LoopID
	payloadBytes, err := json.Marshal(plan)
	if err != nil {
		return agentic.ToolResult{
			CallID:    call.ID,
			Name:      call.Name,
			Error:     fmt.Sprintf("marshal plan payload: %v", err),
			ErrorKind: agentic.ToolErrorInternal,
		}, nil
	}
	if err := e.natsPublish.Publish(ctx, subject, payloadBytes); err != nil {
		return agentic.ToolResult{
			CallID:    call.ID,
			Name:      call.Name,
			Error:     fmt.Sprintf("publish plan payload to %s: %v", subject, err),
			ErrorKind: agentic.ToolErrorNetwork,
		}, nil
	}

	resultJSON, _ := json.Marshal(map[string]any{
		"loop_id":         plan.LoopID,
		"revision":        plan.Revision,
		"slug":            plan.Slug,
		"path":            relPath,
		"epic_count":      len(plan.Epics),
		"payload_subject": subject,
		"loop_entity_id":  loopEntityID,
	})

	e.logger.Info("emit_plan published",
		slog.String("loop_id", plan.LoopID),
		slog.Int("revision", plan.Revision),
		slog.Int("epics", len(plan.Epics)),
		slog.String("path", relPath),
		slog.String("subject", subject))

	return agentic.ToolResult{
		CallID:  call.ID,
		Name:    call.Name,
		Content: string(resultJSON),
		Metadata: map[string]any{
			"loop_entity_id": loopEntityID,
			"revision":       plan.Revision,
			"path":           relPath,
		},
	}, nil
}

// parseArgsIntoPlan builds a devviaspec.Plan from LLM args. loop_id
// and produced_at are server-supplied; LLM-claimed values are
// stripped (mirrors emitartifact pattern).
func parseArgsIntoPlan(raw map[string]any, loopID string) (*devviaspec.Plan, error) {
	clean := make(map[string]any, len(raw))
	for k, v := range raw {
		if k == "loop_id" || k == "produced_at" || k == "slug" {
			continue
		}
		clean[k] = v
	}
	clean["loop_id"] = loopID
	clean["produced_at"] = time.Now().UTC()

	bytes, err := json.Marshal(clean)
	if err != nil {
		return nil, fmt.Errorf("marshal tool args: %v", err)
	}
	var plan devviaspec.Plan
	if err := json.Unmarshal(bytes, &plan); err != nil {
		return nil, fmt.Errorf("unmarshal tool args into plan: %v", err)
	}
	return &plan, nil
}

// buildTriples assembles the deterministic triple set in publish order.
// Counts and references only — never free-text content (ADR-028 §Layer 2).
func buildTriples(loopEntityID string, p *devviaspec.Plan, relPath string, now time.Time) []message.Triple {
	base := func(pred string, obj any) message.Triple {
		return message.Triple{
			Subject:    loopEntityID,
			Predicate:  pred,
			Object:     obj,
			Source:     toolSource,
			Timestamp:  now,
			Confidence: 1.0,
		}
	}
	return []message.Triple{
		base(predicateRevision, p.Revision),
		base(predicateEpicCount, len(p.Epics)),
		base(predicateGeneratedAt, now.UTC().Format(time.RFC3339Nano)),
		base(predicatePath, relPath),
	}
}

// renderMarkdown writes the plan to outputDir/<Slug>.md. Same overwrite
// policy as emitartifact / emitspecartifact: same slug → same file →
// idempotent on retry. Returns the path written (relative when
// outputDir is relative, absolute when outputDir is absolute);
// downstream consumers must tolerate both shapes.
func (e *Executor) renderMarkdown(p *devviaspec.Plan) (string, error) {
	if err := os.MkdirAll(e.outputDir, 0o755); err != nil {
		return "", fmt.Errorf("create output dir %s: %w", e.outputDir, err)
	}
	tmpl, err := template.New("plan").Funcs(template.FuncMap{
		"add": func(i, n int) int { return i + n },
	}).Parse(planTemplateText)
	if err != nil {
		return "", fmt.Errorf("parse plan markdown template: %w", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, p); err != nil {
		return "", fmt.Errorf("execute plan markdown template: %w", err)
	}

	filename := p.Slug + ".md"
	fullPath := filepath.Join(e.outputDir, filename)
	if err := os.WriteFile(fullPath, buf.Bytes(), 0o644); err != nil {
		return "", fmt.Errorf("write plan file %s: %w", fullPath, err)
	}
	return filepath.Join(e.outputDir, filename), nil
}

// planTemplateText renders the plan with stable headings. Persona
// supplies content via typed fields; this template is the only
// markdown-formatting authority. Sections track the Plan struct
// layout: title (or fallback heading), revision metadata, goal,
// context, scope (in/out), epics, depends-on if present.
const planTemplateText = `# {{ if .Title }}{{ .Title }}{{ else }}Plan{{ end }}

> Loop: ` + "`{{ .LoopID }}`" + `  ·  Revision: **{{ .Revision }}**  ·  Produced: {{ .ProducedAt.UTC.Format "2006-01-02 15:04 UTC" }}

## Goal

{{ .Goal }}

## Context

{{ .Context }}

{{ if .ScopeIn }}## Scope — In
{{ range $i, $s := .ScopeIn }}
- {{ $s }}{{ end }}
{{ end }}
{{ if .ScopeOut }}## Scope — Out
{{ range $i, $s := .ScopeOut }}
- {{ $s }}{{ end }}
{{ end }}
## Epics
{{ range $i, $e := .Epics }}
{{ add $i 1 }}. {{ $e }}{{ end }}
{{ if .DependsOn.ResearchArtifactLoop }}
## Depends on

- Research artifact loop: ` + "`{{ .DependsOn.ResearchArtifactLoop }}`" + `
{{ end }}
`
