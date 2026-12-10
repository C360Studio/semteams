package agentic

import "context"

// ToolRegistryReader is the shared tool executor registry the agent-runtime
// components read. *tools.ExecutorRegistry satisfies it. Frozen SemStreams
// carried it as agentic.ToolRegistryReader on component.Dependencies;
// SemEngine's Dependencies carries no tool registry (semengine#29), so the
// composition root hands it to each component's registration explicitly.
type ToolRegistryReader interface {
	// Execute implementations that may cause external effects MUST use
	// ToolCall.ExecutionID as the downstream idempotency key, never
	// ToolCall.ID, which is the provider's token and may repeat across turns
	// of one conversation. agentic-tools persists only completed outcomes,
	// so a crash after the external effect but before durable completion may
	// redeliver the same execution to Execute.
	Execute(ctx context.Context, call ToolCall) (ToolResult, error)
	ListTools() []ToolDefinition
}
