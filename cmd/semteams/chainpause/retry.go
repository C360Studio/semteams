package chainpause

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/c360studio/semengine/message"
	rulepkg "github.com/c360studio/semengine/processor/rule"
	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/internal/agentic/agentrun"
	agvocab "github.com/c360studio/semteams/internal/agentic/vocab"
	"github.com/google/uuid"
)

// Sentinel errors the HTTP handler maps to a status (design D3 of
// openspec/changes/archive/2026-12-12-chainpause-retry-run).
var (
	// ErrInvalidDecision marks a decision whose input cannot be acted on:
	// a malformed loop id, a loop outside any run, or a loop that is not a
	// failed live-pack loop under a coordinator-rooted run. HTTP 400.
	ErrInvalidDecision = errors.New("decision input cannot be acted on")
	// ErrRetryStarted marks a repeated retry whose retry run already left
	// "dispatched": nothing is published into it. HTTP 409.
	ErrRetryStarted = errors.New("retry run already started")
)

// Run-graph predicates the retry reads or writes. The parent link is the
// agent-run lifecycle's own predicate (internal/agentic/agentrun/agentrun.go:86);
// the handoff and lineage predicates are registered in cmd/semteams/vocab.
const (
	predicateRunParentEntityID     = "agent.run.parent-entity-id"
	predicateRunHandoff            = "agent.run.handoff"
	predicateLineageRunLoopEntity  = "agent.lineage.run-loop-entity-id"
	maxParentRunHops               = 32 // matches agentrun's ancestry bound (agentrun.go:381)
	entityInstanceToken            = "$entity.instance"
	retryRunPhaseBeforeHandoff     = "dispatched"
	coordinatorRole                = "coordinator"
	retryTaskIDPrefix              = "chain-retry-"
	retryPromptHeaderFormat        = "Operator retry of failed loop %s (failed run %s). This loop restarts the arc from its first step in a new linked run.\n\n"
	failedLoopOutcome              = "failed"
	truncatedLoopOutcome           = "truncated"
	publishAgentActionType         = "publish_agent"
	retryAuditSource               = "chainpause"
	retryAuditConfidence           = 1.0
	retryResumedTaskPredicate      = "chain.decision.resumed-task-id"
	retryMetadataPriorLoopKey      = "prior_loop_id"
	retryMetadataFlagKey           = "chain_retry"
	retryMetadataDecisionVerbKey   = "decision_verb"
	retryMetadataFailedRunEntityID = "failed_run_entity_id"
)

// retryNamespace roots the UUIDv5 retry loop IDs. It is fixed so a repeated
// decision for one failed loop derives the same retry run (design D1, D3).
var retryNamespace = uuid.MustParse("8f0b6c4e-2d7a-4e1b-9c35-6a0d4f2e7b19")

// retryPack names a live pack's category (the coordinator decision that
// started it) and the rule whose spawn action is the pack's first step.
type retryPack struct {
	category    string
	spawnRuleID string
}

var (
	researchRetry     = retryPack{category: "research", spawnRuleID: "research_coordinator_spawn_plan"}
	autoresearchRetry = retryPack{category: "autoresearch", spawnRuleID: "autoresearch_coordinator_spawn_baseline"}
)

// retryPacks maps each retryable role to its pack. A failed research role
// restarts at planning and a failed autoresearch role at the baseline, so the
// fan-out, join and iteration state all belong to the retry run (design D1).
var retryPacks = map[string]retryPack{
	"researcher-research-plan":       researchRetry,
	"researcher-research-gather":     researchRetry,
	"researcher-research-synthesize": researchRetry,
	"reviewer-research":              researchRetry,
	"autoresearch-baseline":          autoresearchRetry,
	"autoresearch-propose":           autoresearchRetry,
	"autoresearch-synthesize":        autoresearchRetry,
	"reviewer-autoresearch":          autoresearchRetry,
}

// retryRunProperties are the spawn properties whose $entity.instance names
// the retry run R; every related_loops value also names R. Every other
// $entity.instance names the original coordinator C (design D1: C is the
// parent loop and the prompt's read target; R carries the run state).
var retryRunProperties = map[string]bool{"run_loop_id": true}

// RuleReader reads the effective rule set (file rules overlaid with stored
// overrides). *rule.ConfigManager satisfies it.
type RuleReader interface {
	GetRule(ctx context.Context, id string) (*rulepkg.Definition, error)
}

// ToolLister lists registered tool definitions. *tools.ExecutorRegistry
// satisfies it.
type ToolLister interface {
	ListTools() []agentic.ToolDefinition
}

// retryPlan is a validated retry: every read the retry needs has succeeded
// and nothing has been written yet.
type retryPlan struct {
	failedLoopID      string
	failedRunEntityID string
	coordinatorLoopID string
	retryLoopID       string
	issueRef          string // the work item the failed run was started for, or ""
	pack              retryPack
}

// singleString returns the single string object of pred, or false when the
// predicate is absent, multi-valued or empty.
func singleString(triples map[string][]any, pred string) (string, bool) {
	values := triples[pred]
	if len(values) != 1 {
		return "", false
	}
	s, ok := values[0].(string)
	return s, ok && s != ""
}

// failedRunAnchor returns the one run a failed loop belongs to, from its
// agent.run.entity-id and agent.lineage.run-loop-entity-id statements together
// (autoresearch roles below the iteration driver carry only lineage). The same
// run may be stated more than once: a retry baseline is born anchored and a
// later run_scope "new" publish restamps that anchor from another source,
// and SemEngine keeps both statements. Absent, empty, non-string or
// disagreeing values have no single anchor.
func failedRunAnchor(triples map[string][]any) (string, bool) {
	anchor := ""
	for _, pred := range []string{agvocab.LoopRunEntityID, predicateLineageRunLoopEntity} {
		for _, v := range triples[pred] {
			s, ok := v.(string)
			if !ok || s == "" || (anchor != "" && s != anchor) {
				return "", false
			}
			anchor = s
		}
	}
	return anchor, anchor != ""
}

func invalidf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidDecision}, args...)...)
}

// planRetry validates the failed loop and resolves its root coordinator.
// It writes nothing, so a refused retry leaves no state behind.
func (h *DecisionHandler) planRetry(ctx context.Context, failedLoopID, failedRunEntityID string, loop map[string][]any) (retryPlan, error) {
	role, ok := singleString(loop, agvocab.LoopRole)
	if !ok {
		return retryPlan{}, invalidf("failed loop %q has no single %s", failedLoopID, agvocab.LoopRole)
	}
	pack, ok := retryPacks[role]
	if !ok {
		return retryPlan{}, invalidf("role %q of failed loop %q has no retry entry", role, failedLoopID)
	}
	outcome, _ := singleString(loop, agvocab.LoopOutcome)
	if outcome != failedLoopOutcome && outcome != truncatedLoopOutcome {
		return retryPlan{}, invalidf("failed loop %q has outcome %q, want failed or truncated", failedLoopID, outcome)
	}
	coordinatorLoopID, issueRef, err := h.rootCoordinator(ctx, failedRunEntityID, pack)
	if err != nil {
		return retryPlan{}, err
	}
	return retryPlan{
		failedLoopID:      failedLoopID,
		failedRunEntityID: failedRunEntityID,
		coordinatorLoopID: coordinatorLoopID,
		issueRef:          issueRef,
		retryLoopID:       uuid.NewSHA1(retryNamespace, []byte(failedLoopID)).String(),
		pack:              pack,
	}, nil
}

// rootCoordinator follows agent.run.parent-entity-id from the failed run to
// the root run, and requires the root's single origin to be a same-authority
// coordinator loop that decided the pack's category. It also returns the work
// item the failed run itself was started for, or "".
func (h *DecisionHandler) rootCoordinator(ctx context.Context, failedRunEntityID string, pack retryPack) (coordinatorLoopID, issueRef string, err error) {
	runID := failedRunEntityID
	for edges := 0; ; edges++ {
		run, err := h.entities.ReadEntityAll(ctx, runID)
		if err != nil {
			return "", "", fmt.Errorf("read run %q: %w", runID, err)
		}
		if len(run) == 0 {
			return "", "", invalidf("run %q is absent from the graph", runID)
		}
		if edges == 0 {
			issueRef, _ = singleString(run, agvocab.RunIssueRef)
		}
		parents := run[predicateRunParentEntityID]
		if len(parents) == 0 {
			coordinatorLoopID, err = h.coordinatorOrigin(ctx, runID, run, pack)
			return coordinatorLoopID, issueRef, err
		}
		parent, ok := singleString(run, predicateRunParentEntityID)
		if !ok {
			return "", "", invalidf("run %q has %d parent links, want one", runID, len(parents))
		}
		if edges == maxParentRunHops {
			return "", "", invalidf("run %q has more than %d parent runs", failedRunEntityID, maxParentRunHops)
		}
		runID = parent
	}
}

func (h *DecisionHandler) coordinatorOrigin(ctx context.Context, rootRunID string, run map[string][]any, pack retryPack) (string, error) {
	origin, ok := singleString(run, agvocab.RunOriginEntityID)
	if !ok {
		return "", invalidf("root run %q has no single %s", rootRunID, agvocab.RunOriginEntityID)
	}
	coordinatorLoopID, ok := agentic.LoopIDFromExecutionEntityID(origin)
	if !ok {
		return "", invalidf("root run %q origin %q is not a loop execution", rootRunID, origin)
	}
	local, err := agentic.TryLoopExecutionEntityID(h.platform.Org, h.platform.Platform, coordinatorLoopID)
	if err != nil || local != origin {
		return "", invalidf("root run %q origin %q is not this deployment's loop", rootRunID, origin)
	}
	coordinator, err := h.entities.ReadEntityAll(ctx, origin)
	if err != nil {
		return "", fmt.Errorf("read origin %q: %w", origin, err)
	}
	if role, _ := singleString(coordinator, agvocab.LoopRole); role != coordinatorRole {
		return "", invalidf("root run %q origin %q has role %q, want %s", rootRunID, origin, role, coordinatorRole)
	}
	if decision, _ := singleString(coordinator, agvocab.CoordinatorNextAction); decision != pack.category {
		return "", invalidf("root run %q coordinator decided %q, want %q", rootRunID, decision, pack.category)
	}
	return coordinatorLoopID, nil
}

// spawnAction is the subset of a publish_agent body a retry entry supports.
// Unknown keys are refused, so a spawn rule that grows a field this entry does
// not carry fails the retry instead of silently dropping the field.
type spawnAction struct {
	Type              string              `json:"type"`
	MaxIterations     *int                `json:"max_iterations"`
	RunScope          string              `json:"run_scope"`
	Subject           string              `json:"subject"`
	Role              string              `json:"role"`
	Model             string              `json:"model"`
	Prompt            string              `json:"prompt"`
	LoopMaxIterations string              `json:"loop_max_iterations"`
	Tools             []string            `json:"tools"`
	ToolChoice        *agentic.ToolChoice `json:"tool_choice"`
	ActionAllowlist   []string            `json:"action_allowlist"`
	Properties        map[string]any      `json:"properties"`
	RelatedLoops      map[string]string   `json:"related_loops"`
}

// leftoverToken matches a rule substitution token ($entity…, $state…, a
// for_each variable); a bare "$" in prose such as a regex anchor is not one.
var leftoverToken = regexp.MustCompile(`\$[A-Za-z_]`)

// substitute replaces $entity.instance and refuses any other token left over.
func substitute(template, instance string) (string, error) {
	out := strings.ReplaceAll(template, entityInstanceToken, instance)
	if leftoverToken.MatchString(out) {
		return "", fmt.Errorf("unsupported substitution token in %q", template)
	}
	return out, nil
}

// spawnActionFor decodes the effective spawn rule's publish_agent action,
// refusing fields the retry does not understand.
func (h *DecisionHandler) spawnActionFor(ctx context.Context, ruleID string) (*spawnAction, error) {
	def, err := h.rules.GetRule(ctx, ruleID)
	if err != nil {
		return nil, fmt.Errorf("read spawn rule %q: %w", ruleID, err)
	}
	for i := range def.OnEnter {
		if def.OnEnter[i].Type != publishAgentActionType {
			continue
		}
		action := &spawnAction{}
		dec := json.NewDecoder(bytes.NewReader(def.OnEnter[i].Body))
		dec.DisallowUnknownFields()
		if err := dec.Decode(action); err != nil {
			return nil, fmt.Errorf("spawn rule %q: %w", ruleID, err)
		}
		return action, nil
	}
	return nil, fmt.Errorf("spawn rule %q has no %s action", ruleID, publishAgentActionType)
}

// buildEntryTask builds the pack's first step from the effective spawn rule:
// its action fields as written, with C and R substituted as design D1 says.
func (h *DecisionHandler) buildEntryTask(ctx context.Context, plan retryPlan, now time.Time) (string, *agentic.TaskMessage, error) {
	action, err := h.spawnActionFor(ctx, plan.pack.spawnRuleID)
	if err != nil {
		return "", nil, err
	}

	c, r := plan.coordinatorLoopID, plan.retryLoopID
	prompt, err := substitute(action.Prompt, c)
	if err != nil {
		return "", nil, err
	}
	maxIter, err := strconv.Atoi(action.LoopMaxIterations)
	if err != nil || maxIter < 1 {
		return "", nil, fmt.Errorf("spawn rule %q: loop_max_iterations %q is not a positive integer", plan.pack.spawnRuleID, action.LoopMaxIterations)
	}
	tools, err := h.resolveTools(action.Tools)
	if err != nil {
		return "", nil, fmt.Errorf("spawn rule %q: %w", plan.pack.spawnRuleID, err)
	}

	metadata := map[string]any{
		retryMetadataFlagKey:           true,
		retryMetadataPriorLoopKey:      plan.failedLoopID,
		retryMetadataDecisionVerbKey:   string(VerbRetry),
		retryMetadataFailedRunEntityID: plan.failedRunEntityID,
	}
	for key, value := range action.Properties {
		s, isString := value.(string)
		if !isString {
			metadata[key] = value
			continue
		}
		instance := c
		if retryRunProperties[key] {
			instance = r
		}
		if metadata[key], err = substitute(s, instance); err != nil {
			return "", nil, err
		}
	}
	if len(action.ActionAllowlist) > 0 {
		allowlist := make([]any, 0, len(action.ActionAllowlist))
		for _, name := range action.ActionAllowlist {
			allowlist = append(allowlist, name)
		}
		metadata[agentic.MetadataKeyDecideActionAllowlist] = allowlist
	}
	if len(action.RelatedLoops) > 0 {
		related := make(map[string]any, len(action.RelatedLoops))
		for label, template := range action.RelatedLoops {
			if related[label], err = substitute(template, r); err != nil {
				return "", nil, err
			}
		}
		metadata[agentic.MetadataKeyRelatedLoops] = related
	}

	task := &agentic.TaskMessage{
		LoopID:        r,
		TaskID:        fmt.Sprintf("%s%s-%d", retryTaskIDPrefix, r, now.UnixNano()),
		Role:          action.Role,
		Model:         action.Model,
		Prompt:        fmt.Sprintf(retryPromptHeaderFormat, plan.failedLoopID, plan.failedRunEntityID) + prompt,
		ParentLoopID:  c,
		RunID:         r,
		MaxIterations: &maxIter,
		Tools:         tools,
		ToolChoice:    action.ToolChoice,
		Metadata:      metadata,
	}
	if err := task.Validate(); err != nil {
		return "", nil, fmt.Errorf("retry task: %w", err)
	}
	return action.Subject, task, nil
}

// resolveTools maps tool names to registered definitions; a missing tool
// fails the retry rather than spawning a loop without it.
func (h *DecisionHandler) resolveTools(names []string) ([]agentic.ToolDefinition, error) {
	if names == nil {
		return nil, nil
	}
	byName := make(map[string]agentic.ToolDefinition)
	for _, def := range h.tools.ListTools() {
		byName[def.Name] = def
	}
	out := make([]agentic.ToolDefinition, 0, len(names))
	for _, name := range names {
		def, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("tool %q is not registered", name)
		}
		out = append(out, def)
	}
	return out, nil
}

// retry mints the self-origin retry run R, links it to the failed run, and
// publishes the pack's first step into it; the handoff is stamped only after
// the publish succeeds (design D1, D3).
func (h *DecisionHandler) retry(ctx context.Context, plan retryPlan, now time.Time) error {
	org, platform := h.platform.Org, h.platform.Platform
	retryRunEntityID, err := agentic.TryChainExecutionEntityID(org, platform, plan.retryLoopID)
	if err != nil {
		return fmt.Errorf("retry run entity id: %w", err)
	}
	retryLoopEntityID, err := agentic.TryLoopExecutionEntityID(org, platform, plan.retryLoopID)
	if err != nil {
		return fmt.Errorf("retry loop entity id: %w", err)
	}

	// A retry run that has left "dispatched" answers 409 whatever the spawn
	// rule says now, so check it before building a task. A Get error (the
	// run is not minted yet, or the read failed) is not a decision: Mint's
	// phase guard below is the authority.
	if p, err := h.runs.Get(ctx, agentrun.WorkflowName, retryRunEntityID); err == nil {
		if run, ok := p.(*agentrun.AgentRun); ok && run.Phase() != retryRunPhaseBeforeHandoff {
			return fmt.Errorf("%w: retry run %q for failed loop %q is %q", ErrRetryStarted, retryRunEntityID, plan.failedLoopID, run.Phase())
		}
	}

	// A repeat in "dispatched" publishes only when the retry loop does not
	// exist yet; otherwise an earlier decision already published and only
	// the handoff stamp is missing, which needs no task.
	existing, err := h.entities.ReadEntityAll(ctx, retryLoopEntityID)
	if err != nil {
		return fmt.Errorf("read retry loop %q: %w", retryLoopEntityID, err)
	}
	publish := len(existing) == 0
	var (
		subject string
		task    *agentic.TaskMessage
	)
	if publish {
		if subject, task, err = h.buildEntryTask(ctx, plan, now); err != nil {
			return err
		}
	}

	run, err := agentrun.Mint(ctx, h.runs, org, platform, plan.retryLoopID, retryLoopEntityID, plan.issueRef)
	if err != nil {
		return fmt.Errorf("mint retry run %q: %w", retryRunEntityID, err)
	}
	if phase := run.Phase(); phase != retryRunPhaseBeforeHandoff {
		return fmt.Errorf("%w: retry run %q for failed loop %q is %q", ErrRetryStarted, retryRunEntityID, plan.failedLoopID, phase)
	}
	if err := h.publisher.Append(ctx, []message.Triple{h.auditTriple(retryRunEntityID, predicateRunParentEntityID, plan.failedRunEntityID, now)}); err != nil {
		return fmt.Errorf("link retry run %q to failed run %q: %w", retryRunEntityID, plan.failedRunEntityID, err)
	}
	if publish {
		if err := h.tasks.PublishTask(ctx, subject, task); err != nil {
			return fmt.Errorf("publish retry task: %w", err)
		}
	}

	if err := h.publisher.Append(ctx, []message.Triple{h.auditTriple(retryRunEntityID, predicateRunHandoff, plan.coordinatorLoopID, now)}); err != nil {
		return fmt.Errorf("retry task published but handoff on %q not recorded (repeat the decision to record it): %w", retryRunEntityID, err)
	}
	if !publish {
		return nil
	}
	return h.publisher.Append(ctx, []message.Triple{h.auditTriple(plan.failedRunEntityID, retryResumedTaskPredicate, task.TaskID, now)})
}

func (h *DecisionHandler) auditTriple(subject, predicate, object string, now time.Time) message.Triple {
	return message.Triple{
		Subject:    subject,
		Predicate:  predicate,
		Object:     object,
		Source:     retryAuditSource,
		Timestamp:  now,
		Confidence: retryAuditConfidence,
	}
}
