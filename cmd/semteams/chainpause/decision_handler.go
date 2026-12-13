package chainpause

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/natsclient"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/internal/agentic/agentrun"
	agvocab "github.com/c360studio/semteams/internal/agentic/vocab"
)

// DecisionVerb is the operator's resolution of a chain pause.
type DecisionVerb string

// Verb constants for the v1 closed operator namespace (ADR-037 §D2).
// apply_fix_and_retry is v2-reserved; no v3 verbs are defined yet.
const (
	VerbRetry DecisionVerb = "retry"
	VerbKill  DecisionVerb = "kill"
	VerbDefer DecisionVerb = "defer"
)

// Sentinel errors for verb validation. HTTP handlers use errors.Is to pick 400
// vs 500 status without brittle string matching (R4).
var (
	// ErrInvalidVerb is returned when the verb is not in the v1 closed set.
	ErrInvalidVerb = errors.New("decision verb not in v1 closed set")
	// ErrReservedVerb is returned when the verb is reserved for a future version.
	ErrReservedVerb = errors.New("decision verb reserved for future version")
)

// DecisionRequest is the HTTP body for POST /teams-loop/chain-pause/decide.
// Verb namespace is closed per ADR-037 §D2; the validator rejects unknown values.
type DecisionRequest struct {
	// FailedLoopID is the loop that triggered the pause.
	FailedLoopID string `json:"failed_loop_id"`
	// Verb is the operator's decision: retry | kill | defer.
	// v2-reserved: apply_fix_and_retry.
	// v3-reserved: (none in v1 scope).
	Verb string `json:"verb"`
	// Reason is free-text rationale, bounded at 1024 chars.
	Reason string `json:"reason,omitempty"`
	// UserID is optional; resolves via X-User-Id header first (ADR-030 identity seam).
	UserID string `json:"user_id,omitempty"`
}

// DecisionResponse is the HTTP response body for a successful decision.
type DecisionResponse struct {
	FailedLoopID string `json:"failed_loop_id"`
	Verb         string `json:"verb"`
	Accepted     bool   `json:"accepted"`
	Message      string `json:"message,omitempty"`
	Timestamp    string `json:"timestamp"`
}

// TaskPublisher is the narrow surface for re-publishing a TaskMessage on retry.
// The production wire is the NATS client publishing to the AGENT stream's
// agent.task.* subject; tests inject an in-memory recorder.
type TaskPublisher interface {
	PublishTask(ctx context.Context, subject string, task *agentic.TaskMessage) error
}

// DecisionHandler handles operator decisions arriving at
// POST /teams-loop/chain-pause/decide. Only "operator" authority is wired in v1;
// the validator rejects coordinator and auto values at the HTTP boundary per ADR-037 §D3.
//
// The decision audit trail (chain.decision.*) lands on the failed loop's run,
// read from the loop's run anchor. A retry starts a self-origin linked run at
// its pack's first step (retry.go; openspec/changes/archive/2026-12-12-chainpause-retry-run).
type DecisionHandler struct {
	publisher TriplePublisher
	tasks     TaskPublisher
	entities  EntityReader
	runs      agentrun.MintableManager
	rules     RuleReader
	tools     ToolLister
	platform  types.PlatformMeta
	logger    *slog.Logger
}

// EntityReader reads a graph entity's predicate→objects map, keeping every
// object of a repeated predicate. An absent entity is an empty map.
// chain.NATSEntityReader satisfies it.
type EntityReader interface {
	ReadEntityAll(ctx context.Context, entityID string) (map[string][]any, error)
}

// DecisionDeps are the DecisionHandler's collaborators: the triple and task
// publishers, the graph reader, the agent-run lifecycle manager the retry
// mints with, the effective rule set the retry reads its pack's first step
// from, and the tool registry that step's tool names resolve against.
type DecisionDeps struct {
	Publisher TriplePublisher
	Tasks     TaskPublisher
	Entities  EntityReader
	Runs      agentrun.MintableManager
	Rules     RuleReader
	Tools     ToolLister
	Platform  types.PlatformMeta
	Logger    *slog.Logger
}

// NewDecisionHandler constructs a DecisionHandler.
func NewDecisionHandler(deps DecisionDeps) *DecisionHandler {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &DecisionHandler{
		publisher: deps.Publisher,
		tasks:     deps.Tasks,
		entities:  deps.Entities,
		runs:      deps.Runs,
		rules:     deps.Rules,
		tools:     deps.Tools,
		platform:  deps.Platform,
		logger:    logger,
	}
}

// HandleDecision processes an operator's retry/kill/defer decision.
// Unknown or reserved verbs and ErrInvalidDecision map to HTTP 400,
// ErrRetryStarted to 409. A retry is validated before anything is written.
func (h *DecisionHandler) HandleDecision(ctx context.Context, req DecisionRequest, actor string) error {
	switch DecisionVerb(req.Verb) {
	case VerbRetry, VerbKill, VerbDefer:
		// Valid v1 verbs — proceed.
	case "apply_fix_and_retry":
		// Reserved for v2; explicitly named so the error message is actionable.
		return fmt.Errorf("verb %q: %w (reserved for v2): valid verbs are retry, kill, defer", req.Verb, ErrReservedVerb)
	default:
		return fmt.Errorf("verb %q: %w: valid verbs are retry, kill, defer", req.Verb, ErrInvalidVerb)
	}

	reason := sanitiseReason(req.Reason)
	// failed_loop_id is untrusted operator HTTP input, so use the non-panicking
	// constructor: a dotted/malformed id is refused here (HTTP 400).
	loopEntityID, err := agentic.TryLoopExecutionEntityID(h.platform.Org, h.platform.Platform, req.FailedLoopID)
	if err != nil {
		return invalidf("failed_loop_id %q: %v", req.FailedLoopID, err)
	}
	loop, err := h.entities.ReadEntityAll(ctx, loopEntityID)
	if err != nil {
		return fmt.Errorf("chainpause.DecisionHandler: read failed loop entity %q: %w", req.FailedLoopID, err)
	}
	entityID, ok := failedRunAnchor(loop)
	if !ok {
		return invalidf("failed loop %q has no single run anchor (%s or %s); not part of a run",
			req.FailedLoopID, agvocab.LoopRunEntityID, predicateLineageRunLoopEntity)
	}
	var plan retryPlan
	if DecisionVerb(req.Verb) == VerbRetry {
		if plan, err = h.planRetry(ctx, req.FailedLoopID, entityID, loop); err != nil {
			return err
		}
	}
	now := time.Now().UTC()

	// Write the decision audit trail (§D5 chain.decision.*).
	if err := h.writeDecisionTriples(ctx, entityID, req.Verb, actor, reason, now); err != nil {
		h.logger.Warn("chain-pause: partial decision triple write",
			slog.String("failed_loop_id", req.FailedLoopID),
			slog.String("verb", req.Verb),
			slog.String("error", err.Error()))
		// Do not return: the action (retry/kill/defer) must still be dispatched.
	}

	switch DecisionVerb(req.Verb) {
	case VerbRetry:
		return h.retry(ctx, plan, now)
	case VerbKill:
		return h.kill(ctx, entityID, now)
	case VerbDefer:
		return h.deferChain(ctx, entityID, now)
	}
	return nil // unreachable: switch above is exhaustive
}

// kill terminates the chain cleanly. Writes chain.killed audit triple;
// no further rules fire on the failed lineage (per ADR-037 §D7).
func (h *DecisionHandler) kill(ctx context.Context, entityID string, now time.Time) error {
	return h.publisher.Append(ctx, []message.Triple{{
		Subject:    entityID,
		Predicate:  "chain.decision.killed-at",
		Object:     now.Format(time.RFC3339),
		Source:     "chainpause",
		Timestamp:  now,
		Confidence: 1.0,
	}})
}

// deferChain preserves chain state for later. The operator re-issues a retry
// decision via the same endpoint to resume.
func (h *DecisionHandler) deferChain(ctx context.Context, entityID string, now time.Time) error {
	return h.publisher.Append(ctx, []message.Triple{{
		Subject:    entityID,
		Predicate:  "chain.decision.deferred-at",
		Object:     now.Format(time.RFC3339),
		Source:     "chainpause",
		Timestamp:  now,
		Confidence: 1.0,
	}})
}

// writeDecisionTriples writes the §D5 chain.decision.* audit trail.
// Returns the first write error if any; all triples are attempted regardless.
func (h *DecisionHandler) writeDecisionTriples(ctx context.Context, entityID, verb, actor, reason string, now time.Time) error {
	triples := []message.Triple{
		{Subject: entityID, Predicate: "chain.decision.verb", Object: verb},
		{Subject: entityID, Predicate: "chain.decision.authority", Object: "operator"},
		{Subject: entityID, Predicate: "chain.decision.actor", Object: actor},
		{Subject: entityID, Predicate: "chain.decision.reason", Object: reason},
		{Subject: entityID, Predicate: "chain.decision.decided-at", Object: now.Format(time.RFC3339)},
	}
	var firstErr error
	for i := range triples {
		triples[i].Source = "chainpause"
		triples[i].Timestamp = now
		triples[i].Confidence = 1.0
		if err := h.publisher.Append(ctx, triples[i:i+1]); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// sanitiseReason caps the free-text reason at 1024 bytes and strips control
// characters. Same discipline as ADR-030 sanitiseIdentity.
func sanitiseReason(s string) string {
	const maxBytes = 1024
	clean := sanitiseErrorShape(s) // reuse control-char stripper
	if len(clean) > maxBytes {
		clean = clean[:maxBytes] + "…"
	}
	return clean
}

// NATSTaskPublisher is a TaskPublisher backed by the shared NATS client.
// Publishes agent.task.* messages to the AGENT JetStream so the agentic-loop
// consumer picks them up. Messages are wrapped in a BaseMessage envelope — the
// same pattern that agentic-dispatch uses — so the downstream consumer can
// decode them correctly (C1 fix; ADR-037 §D7).
type NATSTaskPublisher struct {
	client *natsclient.Client
}

// NewNATSTaskPublisher constructs a TaskPublisher backed by the given NATS client.
func NewNATSTaskPublisher(client *natsclient.Client) *NATSTaskPublisher {
	return &NATSTaskPublisher{client: client}
}

// PublishTask wraps the TaskMessage in a BaseMessage envelope and publishes it
// to the AGENT JetStream via PublishToStream. This matches agentic-dispatch's
// publish pattern (component.go:741-749) so the agentic-loop consumer decodes
// the message correctly. Using core Publish (non-stream) or a bare JSON marshal
// silently drops the message at the consumer.
func (p *NATSTaskPublisher) PublishTask(ctx context.Context, subject string, task *agentic.TaskMessage) error {
	baseMsg := message.NewBaseMessage(task.Schema(), task, "chainpause-retry")
	data, err := json.Marshal(baseMsg)
	if err != nil {
		return fmt.Errorf("marshal base message: %w", err)
	}
	return p.client.PublishToStream(ctx, subject, data)
}
