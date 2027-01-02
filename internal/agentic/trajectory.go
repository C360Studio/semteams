package agentic

import (
	"fmt"
	"time"
)

// TrajectoryStep represents a single step in an agentic trajectory
type TrajectoryStep struct {
	Timestamp time.Time `json:"timestamp"`
	StepType  string    `json:"step_type"`
	RequestID string    `json:"request_id,omitempty"`
	// RequestOnly marks a model_call step that records a request being sent. Its
	// answer is a step of its own, and only that one counts toward the totals.
	RequestOnly bool   `json:"request_only,omitempty"`
	Prompt      string `json:"prompt,omitempty"`
	Response    string `json:"response,omitempty"`
	TokensIn    int    `json:"tokens_in,omitempty"`
	TokensOut   int    `json:"tokens_out,omitempty"`
	// TokensCachedIn is the part of TokensIn read from the provider's cache;
	// nil when the provider reported no count.
	TokensCachedIn *int `json:"tokens_cached_in,omitempty"`
	// CostUSD is the list price of a model_call; nil when it is not known.
	CostUSD       *float64       `json:"cost_usd,omitempty"`
	ToolName      string         `json:"tool_name,omitempty"`
	ToolArguments map[string]any `json:"tool_arguments,omitempty"`
	ToolResult    string         `json:"tool_result,omitempty"`
	Duration      int64          `json:"duration"`              // milliseconds
	Messages      []ChatMessage  `json:"messages,omitempty"`    // Full request messages (detail=full)
	ToolCalls     []ToolCall     `json:"tool_calls,omitempty"`  // Assistant tool calls (detail=full)
	Model         string         `json:"model,omitempty"`       // Model used
	Provider      string         `json:"provider,omitempty"`    // LLM provider (anthropic, openai, etc.)
	Capability    string         `json:"capability,omitempty"`  // Role/purpose (coding, planning, reviewing, etc.)
	RetryCount    int            `json:"retry_count,omitempty"` // Number of retries before success
	Utilization   float64        `json:"utilization,omitempty"` // Context utilization at compaction trigger (0.0-1.0)
	// Tool outcome fields, populated for tool_call steps. Emitted as graph
	// triples (agent.step.tool_status / error_message / error_category) so
	// ops agents can query failure rates by tool and category.
	ToolStatus    string `json:"tool_status,omitempty"`    // "success" | "failed"
	ErrorMessage  string `json:"error_message,omitempty"`  // Raw error text; omitted on success
	ErrorCategory string `json:"error_category,omitempty"` // ToolErrorKind string form; omitted on success
	// URLsFetched lists external URLs a bash step fetched (curl/wget/httpie),
	// derived from the command string (gh#146). Lets citation/audit/governance
	// dashboards filter and count external reach independently of generic shell
	// activity. Empty/omitted when the step fetched no URL.
	URLsFetched []string `json:"url_fetched,omitempty"`
}

// Validate checks if the TrajectoryStep is valid
func (s TrajectoryStep) Validate() error {
	if s.StepType != "model_call" && s.StepType != "tool_call" && s.StepType != "context_compaction" {
		return fmt.Errorf("step_type must be one of: model_call, tool_call, context_compaction")
	}
	if s.Timestamp.IsZero() {
		return fmt.Errorf("timestamp required")
	}
	return nil
}

// Trajectory represents the complete execution path of an agentic loop
type Trajectory struct {
	LoopID         string           `json:"loop_id"`
	StartTime      time.Time        `json:"start_time"`
	EndTime        *time.Time       `json:"end_time,omitempty"`
	Steps          []TrajectoryStep `json:"steps"`
	Outcome        string           `json:"outcome,omitempty"`
	TotalTokensIn  int              `json:"total_tokens_in"`
	TotalTokensOut int              `json:"total_tokens_out"`
	// TotalTokensCachedIn sums the reported cached counts; nil when no call
	// reported one.
	TotalTokensCachedIn *int `json:"total_tokens_cached_in,omitempty"`
	// TotalCostUSD sums the known costs. Read it through Cost, which knows
	// whether a call without a known cost makes the sum too low.
	TotalCostUSD float64 `json:"total_cost_usd,omitempty"`
	CostUnknown  bool    `json:"cost_unknown,omitempty"`
	Duration     int64   `json:"duration"` // milliseconds
}

// AddStep adds a step to the trajectory and updates totals.
// Only model_call steps add to the token and cost totals. The TokensIn/Out of
// both kinds of compaction step represent evicted/summarized tokens, not new
// LLM API consumption, and were already tallied by prior model_call steps.
func (t *Trajectory) AddStep(step TrajectoryStep) {
	t.Steps = append(t.Steps, step)
	t.Duration += step.Duration
	// An answer counts even with no tokens: a missing price still makes the cost
	// unknown, and a reported cached count of 0 is still a count.
	if step.StepType != "model_call" || step.RequestOnly {
		return
	}
	t.TotalTokensIn += step.TokensIn
	t.TotalTokensOut += step.TokensOut
	if step.TokensCachedIn != nil {
		total := *step.TokensCachedIn
		if t.TotalTokensCachedIn != nil {
			total += *t.TotalTokensCachedIn
		}
		t.TotalTokensCachedIn = &total
	}
	if step.CostUSD == nil {
		t.CostUnknown = true
		return
	}
	t.TotalCostUSD += *step.CostUSD
}

// Cost is the loop's cost in USD, or 0 when a call's cost is not known: a sum
// without that call would be too low and would not show it.
func (t Trajectory) Cost() float64 {
	if t.CostUnknown {
		return 0
	}
	return t.TotalCostUSD
}

// NewTrajectory creates a new Trajectory with initialized values
func NewTrajectory(loopID string) Trajectory {
	return Trajectory{
		LoopID:    loopID,
		StartTime: time.Now(),
		Steps:     []TrajectoryStep{},
	}
}
