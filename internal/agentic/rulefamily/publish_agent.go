package rulefamily

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/pkg/errs"
	semtypes "github.com/c360studio/semengine/pkg/types"
	"github.com/c360studio/semengine/processor/rule"
	"github.com/c360studio/semengine/processor/rule/expression"
	"github.com/c360studio/semengine/types"
	"github.com/c360studio/semteams/internal/agentic"
	"github.com/c360studio/semteams/internal/agentic/agentrun"
	agvocab "github.com/c360studio/semteams/internal/agentic/vocab"
)

// spawnedTaskPredicate is the back-reference stamped on the firing entity
// after a successful publish, read by chained rules as
// $entity.triple.rule.spawned_task (declared in cmd/semteams/vocab).
const spawnedTaskPredicate = "rule.task.spawned"

// publishAgentAction is the publish_agent body. The engine reads type, when,
// id and max_iterations itself; every other key is the handler's. A key not
// listed here is refused at load (Check), so an authoring typo fails closed.
type publishAgentAction struct {
	Type          string                           `json:"type"`
	When          []expression.ConditionExpression `json:"when,omitempty"`
	ID            string                           `json:"id,omitempty"`
	MaxIterations *int                             `json:"max_iterations,omitempty"`

	Subject           string                  `json:"subject"`
	Role              string                  `json:"role"`
	Model             string                  `json:"model"`
	Prompt            string                  `json:"prompt"`
	Tools             []string                `json:"tools,omitempty"`
	ActionAllowlist   []string                `json:"action_allowlist,omitempty"`
	ResponseFormat    *agentic.ResponseFormat `json:"response_format,omitempty"`
	ToolChoice        *agentic.ToolChoice     `json:"tool_choice,omitempty"`
	RelatedLoops      map[string]string       `json:"related_loops,omitempty"`
	FilesystemPolicy  string                  `json:"filesystem_policy,omitempty"`
	ScratchPaths      []string                `json:"scratch_paths,omitempty"`
	RunScope          string                  `json:"run_scope,omitempty"`
	WorkflowSlug      string                  `json:"workflow_slug,omitempty"`
	WorkflowStep      string                  `json:"workflow_step,omitempty"`
	Properties        map[string]any          `json:"properties,omitempty"`
	LoopMaxIterations string                  `json:"loop_max_iterations,omitempty"`
	ForEach           string                  `json:"for_each,omitempty"`
	ForEachVar        string                  `json:"for_each_var,omitempty"`
}

var validRunScopeValues = map[string]bool{"": true, "new": true, "inherit": true, "none": true}

// PublishAgentHandler is the publish_agent rule.ActionHandler.
type PublishAgentHandler struct {
	platform  types.PlatformMeta
	lifecycle agentrun.MintableManager
	tools     agentic.ToolRegistryReader
	logger    *slog.Logger
}

// NewPublishAgentHandler builds the handler from cfg.
func NewPublishAgentHandler(cfg Config) *PublishAgentHandler {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &PublishAgentHandler{
		platform:  cfg.Platform,
		lifecycle: cfg.Lifecycle,
		tools:     cfg.Tools,
		logger:    logger,
	}
}

// decodePublishAgent decodes a publish_agent body strictly.
func decodePublishAgent(a rule.Action) (publishAgentAction, error) {
	var body publishAgentAction
	dec := json.NewDecoder(bytes.NewReader(a.Body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		return publishAgentAction{}, fmt.Errorf("publish_agent body: %w", err)
	}
	return body, nil
}

// Check refuses, at load and with no I/O, a publish_agent body the handler
// cannot run (frozen SemStreams config_validation.go:337-418 and the up-front
// checks of executePublishAgent).
func (h *PublishAgentHandler) Check(a rule.Action) error {
	body, err := decodePublishAgent(a)
	if err != nil {
		return errs.WrapInvalid(err, "PublishAgentHandler", "Check", "decode action")
	}
	switch {
	case body.Subject == "":
		return invalid("subject is required for publish_agent action")
	case body.Role == "":
		return invalid("role is required for publish_agent action")
	case body.Model == "":
		return invalid("model is required for publish_agent action")
	case body.Prompt == "":
		return invalid("prompt is required for publish_agent action")
	case body.ForEach != "" && body.ForEachVar == "":
		return invalid("for_each_var is required when for_each is set on publish_agent action")
	case !validRunScopeValues[body.RunScope]:
		return invalid(fmt.Sprintf("run_scope %q is invalid; valid values: new, inherit, none (or omit for inherit default)", body.RunScope))
	case !agentic.IsKnownFilesystemPolicy(body.FilesystemPolicy):
		return invalid(fmt.Sprintf("filesystem_policy %q is invalid; valid values: read_only, workspace_write, host_write (or omit for workspace_write default)", body.FilesystemPolicy))
	}
	if body.ForEachVar != "" && !isWordRun(body.ForEachVar) {
		return invalid(fmt.Sprintf("for_each_var %q is not one segment of letters, digits and underscores", body.ForEachVar))
	}
	keys := make([]string, 0, len(body.RelatedLoops))
	for key := range body.RelatedLoops {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if _, err := agentic.LineageTriplePredicate(key); err != nil {
			return errs.WrapInvalid(fmt.Errorf("related_loops role key %q: %w", key, err),
				"PublishAgentHandler", "Check", "validate related_loops role key")
		}
		if body.RelatedLoops[key] == "" {
			return invalid(fmt.Sprintf("related_loops role key %q has an empty source value", key))
		}
	}
	return nil
}

func invalid(msg string) error {
	return errs.WrapInvalid(errors.New(msg), "PublishAgentHandler", "Check", "validate action")
}

func isWordRun(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return s != ""
}

// Run spawns one agent task, or one per item of a for_each list (ADR-046
// Phase 1). It returns the first publish error so the rule processor counts
// it; the transition is not retried (design D3).
func (h *PublishAgentHandler) Run(ctx context.Context, a rule.Action, ec *rule.ExecutionContext, out rule.Outputs) error {
	body, err := decodePublishAgent(a)
	if err != nil {
		return errs.WrapInvalid(err, "PublishAgentHandler", "Run", "decode action")
	}
	if body.ForEach == "" {
		return h.publishOnce(ctx, body, ec, out, nil)
	}
	items, ok := resolveListValue(ec, body.ForEach)
	if !ok {
		h.logger.Warn("publish_agent for_each: list reference did not resolve to a list; degenerating to single dispatch with iter-var unbound",
			"for_each", body.ForEach,
			"for_each_var", body.ForEachVar,
			"rule_id", ec.RuleID(),
			"entity_id", ec.EntityID,
			"for_each_resolution_failure_reason", diagnoseForEachResolutionFailure(body.ForEach, ec))
		return h.publishOnce(ctx, body, ec, out, nil)
	}
	if len(items) == 0 {
		h.logger.Info("publish_agent for_each: empty list — no dispatches",
			"for_each", body.ForEach, "rule_id", ec.RuleID(), "entity_id", ec.EntityID)
		return nil
	}
	for _, item := range items {
		if err := h.publishOnce(ctx, body, ec, out, map[string]string{body.ForEachVar: item}); err != nil {
			return err
		}
	}
	return nil
}

// substitute fills a template with the framework tokens and, on a for_each
// iteration, the iteration variable.
func substitute(ctx context.Context, ec *rule.ExecutionContext, template string, iter map[string]string) (string, error) {
	if len(iter) == 0 {
		return ec.SubstituteVariables(ctx, template), nil
	}
	return ec.SubstituteVariablesWith(ctx, template, iter)
}

// publishOnce is one dispatch: build, validate and publish the TaskMessage,
// then stamp the back-reference (frozen publishAgentOnce).
//
//revive:disable-next-line:function-length // carried from SemStreams 8b99efe9: ordered state transitions kept whole; refactoring concurrency-sensitive code is out of scope for the bounded port
func (h *PublishAgentHandler) publishOnce(
	ctx context.Context,
	body publishAgentAction,
	ec *rule.ExecutionContext,
	out rule.Outputs,
	iter map[string]string,
) error {
	entityID := ec.EntityID
	sub := func(template string) (string, error) { return substitute(ctx, ec, template, iter) }

	subject, err := sub(body.Subject)
	if err != nil {
		return err
	}
	prompt, err := sub(body.Prompt)
	if err != nil {
		return err
	}
	role, err := sub(body.Role)
	if err != nil {
		return err
	}
	workflowSlug, err := sub(body.WorkflowSlug)
	if err != nil {
		return err
	}
	workflowStep, err := sub(body.WorkflowStep)
	if err != nil {
		return err
	}

	taskID := fmt.Sprintf("rule-%s-%d", entityID, time.Now().UnixNano())
	task := agentic.TaskMessage{
		TaskID:       taskID,
		Role:         role,
		Model:        body.Model,
		Prompt:       prompt,
		WorkflowSlug: workflowSlug,
		WorkflowStep: workflowStep,
	}
	// A rule-fanned spawn from a loop entity carries its parent loop, so
	// chain consumers can walk agent.loop.parent (semteams ADR-038).
	if parentLoopID, ok := agentic.LoopIDFromExecutionEntityID(entityID); ok {
		task.ParentLoopID = parentLoopID
	}

	pendingMintLoopID := h.applyRunScope(&task, body.RunScope, ec)

	if body.Tools != nil {
		resolved := h.resolveToolNames(body.Tools)
		if resolved == nil {
			resolved = []agentic.ToolDefinition{}
		}
		task.Tools = resolved
	}

	if err := h.stampAuthorMetadata(&task, body, ec, sub); err != nil {
		return err
	}
	if len(body.ActionAllowlist) > 0 {
		ensureMetadata(&task)
		allowlist := make([]any, 0, len(body.ActionAllowlist))
		for _, name := range body.ActionAllowlist {
			allowlist = append(allowlist, name)
		}
		task.Metadata[agentic.MetadataKeyDecideActionAllowlist] = allowlist
	}
	if body.ResponseFormat != nil {
		task.ResponseFormat = body.ResponseFormat
	}
	if body.ToolChoice != nil {
		task.ToolChoice = body.ToolChoice
	}
	if err := stampRelatedLoops(&task, body.RelatedLoops, sub); err != nil {
		return errs.WrapInvalid(err, "PublishAgentHandler", "Run", "validate substituted related_loops")
	}
	stampFilesystemPolicy(&task, body)
	if err := stampLoopMaxIterations(&task, body.LoopMaxIterations, sub); err != nil {
		return errs.WrapInvalid(err, "PublishAgentHandler", "Run", "validate substituted loop_max_iterations")
	}
	if err := task.Validate(); err != nil {
		return errs.WrapInvalid(err, "PublishAgentHandler", "Run", "validate substituted task")
	}

	// Framework writes to the firing entity are made only when it carries
	// this deployment's authority (ADR-102 d5): an import is a read-only
	// mirror, and a dispatch with no establishable entity has nothing to
	// write to. The skip is logged once per dispatch.
	skipReason := h.foreignFiringSkipReason(entityID)
	var skipped []string
	defer func() {
		if len(skipped) > 0 {
			h.logger.Info("publish_agent: framework writes to the firing entity skipped",
				slog.String("rule_id", ec.RuleID()),
				slog.String("skipped", strings.Join(skipped, "; ")),
				slog.String("reason", skipReason))
		}
	}()

	if pendingMintLoopID != "" {
		// run_scope=new commits only after the complete task validated.
		issueRef := h.firingIssueRef(ctx, ec)
		if _, mintErr := agentrun.Mint(ctx, h.lifecycle, h.platform.Org, h.platform.Platform, pendingMintLoopID, entityID, issueRef); mintErr != nil {
			task.RunID = ""
			h.logger.Error("publish_agent: agentrun.Mint failed — spawning without run association",
				slog.String("entity_id", entityID),
				slog.String("firing_loop_id", pendingMintLoopID),
				slog.String("rule_id", ec.RuleID()),
				slog.Any("error", mintErr))
		} else if skipReason != "" {
			skipped = append(skipped, agvocab.LoopRun+","+agvocab.LoopRunEntityID+
				" (linkage on the local run as "+agvocab.RunOriginEntityID+")")
		} else {
			h.stampRunAnchors(ctx, out, ec, entityID, pendingMintLoopID)
		}
	}

	data, err := json.Marshal(message.NewBaseMessage(task.Schema(), &task, "rule-engine"))
	if err != nil {
		return fmt.Errorf("marshal task message: %w", err)
	}
	if err := out.Publish(ctx, subject, data); err != nil {
		return fmt.Errorf("publish agent task to %s: %w", subject, err)
	}

	if skipReason != "" {
		skipped = append(skipped, spawnedTaskPredicate)
		return nil
	}
	if err := out.AddTriple(ctx, entityID, spawnedTaskPredicate, taskID); err != nil {
		// The task already published; returning an error would report a
		// failed action for a spawn that happened. Logged at Error: a rule
		// chained off rule.task.spawned will not fire for this task.
		h.logger.Error("Failed to record spawned task triple",
			"entity_id", entityID, "task_id", taskID, "rule_id", ec.RuleID(), "error", err)
	}
	return nil
}

// applyRunScope sets task.RunID per run_scope (ADR-053 D4) and returns the
// firing loop ID to mint a run for, or "" (frozen publishAgentOnce).
func (h *PublishAgentHandler) applyRunScope(task *agentic.TaskMessage, scope string, ec *rule.ExecutionContext) string {
	inherit := func() {
		if ec.Entity == nil {
			return
		}
		if value, ok := ec.Entity.GetPropertyValue(agvocab.LoopRun); ok {
			if runID, ok := value.(string); ok && runID != "" {
				task.RunID = runID
			}
		}
	}
	switch scope {
	case "none":
		return ""
	case "new":
		firingLoopID, isLoop := agentic.LoopIDFromExecutionEntityID(ec.EntityID)
		switch {
		case !isLoop:
			h.logger.Warn("publish_agent: run_scope=new on non-loop trigger entity — falling back to inherit",
				slog.String("entity_id", ec.EntityID), slog.String("rule_id", ec.RuleID()))
			inherit()
			return ""
		case h.lifecycle == nil:
			h.logger.Warn("publish_agent: run_scope=new but no lifecycle manager wired — falling back to inherit",
				slog.String("entity_id", ec.EntityID), slog.String("rule_id", ec.RuleID()))
			inherit()
			return ""
		}
		task.RunID = firingLoopID
		return firingLoopID
	default:
		inherit()
		return ""
	}
}

// firingIssueRef is the GitHub issue a run started by this firing is for: the
// firing loop's own reference, else that of the run the loop is in, which is
// how a replan or an answer stays on the item. A run that cannot be read costs
// the new run its link, not the work, as a failed Mint does.
func (h *PublishAgentHandler) firingIssueRef(ctx context.Context, ec *rule.ExecutionContext) string {
	if ec.Entity == nil {
		return ""
	}
	if value, ok := ec.Entity.GetPropertyValue(agvocab.RunIssueRef); ok {
		if ref, ok := value.(string); ok && ref != "" {
			return ref
		}
	}
	value, _ := ec.Entity.GetPropertyValue(agvocab.LoopRunEntityID)
	runEntityID, ok := value.(string)
	if !ok || runEntityID == "" {
		return ""
	}
	participant, err := h.lifecycle.Get(ctx, agentrun.WorkflowName, runEntityID)
	if err == nil {
		if run, ok := participant.(*agentrun.AgentRun); ok {
			return run.IssueRef
		}
		err = fmt.Errorf("unexpected participant type %T", participant)
	}
	h.logger.Error("publish_agent: the firing loop's run could not be read — the new run is not linked to a work item",
		slog.String("entity_id", ec.EntityID),
		slog.String("run_entity_id", runEntityID),
		slog.String("rule_id", ec.RuleID()),
		slog.Any("error", err))
	return ""
}

// foreignFiringSkipReason is "" when entityID carries this deployment's
// authority; otherwise why framework writes to it are skipped. With no
// deployment authority every entity reads foreign: it fails closed.
func (h *PublishAgentHandler) foreignFiringSkipReason(entityID string) string {
	err := semtypes.ValidateEntityIDAuthority(entityID, h.platform.Org, h.platform.Platform, false)
	if err == nil {
		return ""
	}
	var classified *errs.ClassifiedError
	if errors.As(err, &classified) && classified.Code == semtypes.ErrorCodeEntityIDAuthorityInvalid {
		return semtypes.EntityIDReasonForeignAuthority
	}
	return "unresolvable_firing_entity"
}

// stampRunAnchors writes the reciprocal run anchors (agent.loop.run,
// agent.loop.run-entity-id) onto the firing loop through the rule processor's
// AddTriple. A failure is logged, as on the frozen pin.
func (h *PublishAgentHandler) stampRunAnchors(ctx context.Context, out rule.Outputs, ec *rule.ExecutionContext, entityID, firingLoopID string) {
	stamp := func(predicate, object string) {
		if err := out.AddTriple(ctx, entityID, predicate, object); err != nil {
			h.logger.Warn("publish_agent: run_scope=new: failed to stamp run anchor on firing entity",
				slog.String("entity_id", entityID),
				slog.String("predicate", predicate),
				slog.String("firing_loop_id", firingLoopID),
				slog.String("rule_id", ec.RuleID()),
				slog.Any("error", err))
		}
	}
	stamp(agvocab.LoopRun, firingLoopID)
	if runEntityID, err := agentic.TryChainExecutionEntityID(h.platform.Org, h.platform.Platform, firingLoopID); err == nil {
		stamp(agvocab.LoopRunEntityID, runEntityID)
	}
}

// resolveToolNames looks the named tools up in the shared registry, dropping
// unknown names with a warning.
func (h *PublishAgentHandler) resolveToolNames(names []string) []agentic.ToolDefinition {
	if len(names) == 0 {
		return nil
	}
	if h.tools == nil {
		h.logger.Debug("publish_agent: no shared tool registry; tools resolution skipped", "requested", names)
		return nil
	}
	byName := make(map[string]agentic.ToolDefinition)
	for _, def := range h.tools.ListTools() {
		byName[def.Name] = def
	}
	resolved := make([]agentic.ToolDefinition, 0, len(names))
	for _, name := range names {
		if def, ok := byName[name]; ok {
			resolved = append(resolved, def)
			continue
		}
		h.logger.Warn("publish_agent tool name not found in registry; dropped", "tool_name", name)
	}
	return resolved
}

func ensureMetadata(task *agentic.TaskMessage) {
	if task.Metadata == nil {
		task.Metadata = map[string]any{}
	}
}

// stampAuthorMetadata carries author properties onto task.Metadata (gh#354).
// Framework-owned agent.* keys are skipped; string values are substituted.
func (h *PublishAgentHandler) stampAuthorMetadata(
	task *agentic.TaskMessage,
	body publishAgentAction,
	ec *rule.ExecutionContext,
	sub func(string) (string, error),
) error {
	keys := make([]string, 0, len(body.Properties))
	for key := range body.Properties {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if strings.HasPrefix(key, "agent.") {
			h.logger.Warn("publish_agent: ignoring reserved framework metadata key in properties",
				slog.String("key", key), slog.String("rule_id", ec.RuleID()), slog.String("entity_id", ec.EntityID))
			continue
		}
		ensureMetadata(task)
		value := body.Properties[key]
		if s, ok := value.(string); ok {
			resolved, err := sub(s)
			if err != nil {
				return err
			}
			task.Metadata[key] = resolved
			continue
		}
		task.Metadata[key] = value
	}
	return nil
}

// stampRelatedLoops writes the cross-arc loop lineage map onto
// task.Metadata[agentic.MetadataKeyRelatedLoops].
func stampRelatedLoops(task *agentic.TaskMessage, related map[string]string, sub func(string) (string, error)) error {
	if len(related) == 0 {
		return nil
	}
	resolved := make(map[string]any, len(related))
	for label, loopID := range related {
		if _, err := agentic.LineageTriplePredicate(label); err != nil {
			return fmt.Errorf("related_loops role key %q: %w", label, err)
		}
		value, err := sub(loopID)
		if err != nil {
			return err
		}
		if value == "" {
			return fmt.Errorf("related_loops role key %q resolved to an empty loop ID", label)
		}
		resolved[label] = value
	}
	ensureMetadata(task)
	task.Metadata[agentic.MetadataKeyRelatedLoops] = resolved
	return nil
}

// stampFilesystemPolicy threads the read-only execution policy (ADR-067).
func stampFilesystemPolicy(task *agentic.TaskMessage, body publishAgentAction) {
	if body.FilesystemPolicy == "" && len(body.ScratchPaths) == 0 {
		return
	}
	ensureMetadata(task)
	if body.FilesystemPolicy != "" {
		task.Metadata[agentic.MetadataKeyFilesystemPolicy] = body.FilesystemPolicy
	}
	if len(body.ScratchPaths) > 0 {
		scratch := make([]any, 0, len(body.ScratchPaths))
		for _, p := range body.ScratchPaths {
			scratch = append(scratch, p)
		}
		task.Metadata[agentic.MetadataKeyScratchPaths] = scratch
	}
}

// stampLoopMaxIterations sets the spawned loop's iteration budget (gh#528);
// a value that does not resolve to a positive integer fails the dispatch.
func stampLoopMaxIterations(task *agentic.TaskMessage, template string, sub func(string) (string, error)) error {
	if template == "" {
		return nil
	}
	resolved, err := sub(template)
	if err != nil {
		return err
	}
	resolved = strings.TrimSpace(resolved)
	n, convErr := strconv.Atoi(resolved)
	if convErr != nil || n < 1 {
		return fmt.Errorf("loop_max_iterations %q resolved to %q, which is not a positive integer", template, resolved)
	}
	task.MaxIterations = &n
	return nil
}

const entityTriplePrefix = "$entity.triple."

// resolveListValue reads a list-valued triple of the firing entity for
// for_each. SemEngine's execution context has no list resolver and no
// $related namespace; only $entity.triple.<predicate> is supported.
func resolveListValue(ec *rule.ExecutionContext, reference string) ([]string, bool) {
	if !strings.HasPrefix(reference, entityTriplePrefix) || ec.Entity == nil {
		return nil, false
	}
	predicate := strings.TrimPrefix(reference, entityTriplePrefix)
	for _, triple := range ec.Entity.Triples {
		if triple.Predicate == predicate {
			return coerceToStrings(triple.Object)
		}
	}
	return nil, false
}

// coerceToStrings extracts a []string from a triple object: a []string, a
// []any, or a JSON-encoded list string.
func coerceToStrings(obj any) ([]string, bool) {
	switch v := obj.(type) {
	case []string:
		return v, true
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			out = append(out, fmt.Sprintf("%v", item))
		}
		return out, true
	case string:
		var decoded []any
		if err := json.Unmarshal([]byte(v), &decoded); err != nil {
			return nil, false
		}
		return coerceToStrings(decoded)
	}
	return nil, false
}

func diagnoseForEachResolutionFailure(reference string, ec *rule.ExecutionContext) string {
	if !strings.HasPrefix(reference, entityTriplePrefix) {
		return "unsupported namespace (only $entity.triple.* is supported)"
	}
	if ec.Entity == nil {
		return "trigger entity is nil (message-path rule with no entity in scope?)"
	}
	predicate := strings.TrimPrefix(reference, entityTriplePrefix)
	for _, triple := range ec.Entity.Triples {
		if triple.Predicate == predicate {
			return fmt.Sprintf("predicate found but Object shape %T is not list-coercible", triple.Object)
		}
	}
	return fmt.Sprintf("predicate %q not present on entity at fire time (typo or race with late triple arrival)", predicate)
}
