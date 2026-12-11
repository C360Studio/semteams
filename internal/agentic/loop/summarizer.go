package agenticloop

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/c360studio/semengine/pkg/errs"
	"github.com/c360studio/semteams/internal/agentic"
	wire "github.com/c360studio/semteams/internal/agentic/modelwire"
)

// Summarizer abstracts the LLM call for context compaction.
type Summarizer interface {
	// Summarize generates a concise summary of the given conversation messages.
	// maxTokens limits the response length.
	Summarize(ctx context.Context, messages []agentic.ChatMessage, maxTokens int) (string, error)
}

// SummaryRequest is one single-turn summarization call. It replaces frozen
// SemStreams graph/llm.ChatRequest, which SemEngine does not ship.
type SummaryRequest struct {
	SystemPrompt string
	UserPrompt   string
	MaxTokens    int
	Temperature  *float64
}

// SummaryResponse carries the generated summary text.
type SummaryResponse struct {
	Content string
}

// SummaryClient is the model call LLMSummarizer needs.
type SummaryClient interface {
	ChatCompletion(ctx context.Context, req SummaryRequest) (*SummaryResponse, error)
}

// LLMSummarizer implements Summarizer using a SummaryClient.
type LLMSummarizer struct {
	client SummaryClient
	logger *slog.Logger
}

// NewLLMSummarizer creates a summarizer backed by an LLM client.
func NewLLMSummarizer(client SummaryClient, logger *slog.Logger) *LLMSummarizer {
	if logger == nil {
		logger = slog.Default()
	}
	return &LLMSummarizer{client: client, logger: logger}
}

const summarizationSystemPrompt = `You are a conversation summarizer for an AI agent system.
Summarize the key decisions, findings, tool results, and current state from this conversation.
Be concise but preserve important details like entity IDs, file paths, specific values, and error messages.
Focus on what happened and what was learned, not the conversation flow itself.`

// Summarize calls the LLM to generate a summary of the conversation messages.
func (s *LLMSummarizer) Summarize(ctx context.Context, messages []agentic.ChatMessage, maxTokens int) (string, error) {
	userPrompt := formatMessagesForSummary(messages)

	temp := 0.3
	resp, err := s.client.ChatCompletion(ctx, SummaryRequest{
		SystemPrompt: summarizationSystemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    maxTokens,
		Temperature:  &temp,
	})
	if err != nil {
		return "", fmt.Errorf("summarization LLM call failed: %w", err)
	}

	return resp.Content, nil
}

// formatMessagesForSummary converts chat messages into a structured text block
// suitable for the summarization prompt.
func formatMessagesForSummary(messages []agentic.ChatMessage) string {
	var b strings.Builder
	b.WriteString("Conversation to summarize:\n\n")
	for _, msg := range messages {
		fmt.Fprintf(&b, "[%s]: %s\n", msg.Role, msg.Content)
		// Include tool call info if present
		for _, tc := range msg.ToolCalls {
			fmt.Fprintf(&b, "  -> tool_call: %s(%v)\n", tc.Name, tc.Arguments)
		}
	}
	return b.String()
}

// summaryMaxRetries is the frozen graph/llm client's default retry count
// (SemStreams 8b99efe9 graph/llm/openai_client.go:148-150): a summary is tried
// up to summaryMaxRetries+1 times before the compactor takes its lossy stub.
const summaryMaxRetries = 3

// wireSummaryClient adapts the OpenAI-compatible modelwire client to
// SummaryClient with the frozen client's retry: every error is retried, the
// wait before attempt n is n*n*100ms, and a cancelled context ends the wait.
// SemEngine pkg/retry has only geometric backoff, and the model client's
// retry classifies errors, so neither reproduces this schedule.
type wireSummaryClient struct {
	client          *wire.Client
	model           string
	reasoningEffort string
}

// ChatCompletion sends a system and a user message and returns the first
// choice's text content, retrying as the frozen graph/llm client did
// (SemStreams 8b99efe9 graph/llm/openai_client.go:260-306).
func (w *wireSummaryClient) ChatCompletion(ctx context.Context, req SummaryRequest) (*SummaryResponse, error) {
	var lastErr error
	for attempt := 0; attempt <= summaryMaxRetries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt*attempt) * 100 * time.Millisecond
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}
		resp, err := w.chatOnce(ctx, req)
		if err == nil {
			return resp, nil
		}
		lastErr = err
	}
	return nil, errs.WrapTransient(lastErr, "wireSummaryClient", "ChatCompletion",
		fmt.Sprintf("failed after %d retries", summaryMaxRetries+1))
}

// chatOnce is one summarization request.
func (w *wireSummaryClient) chatOnce(ctx context.Context, req SummaryRequest) (*SummaryResponse, error) {
	var msgs []wire.Message
	if req.SystemPrompt != "" {
		var m wire.Message
		m.Role = "system"
		if err := m.SetContentString(req.SystemPrompt); err != nil {
			return nil, err
		}
		msgs = append(msgs, m)
	}
	var user wire.Message
	user.Role = "user"
	if err := user.SetContentString(req.UserPrompt); err != nil {
		return nil, err
	}
	msgs = append(msgs, user)

	resp, err := w.client.ChatCompletion(ctx, &wire.ChatCompletionRequest{
		Model:           w.model,
		Messages:        msgs,
		MaxTokens:       req.MaxTokens,
		Temperature:     req.Temperature,
		ReasoningEffort: w.reasoningEffort,
	})
	if err != nil {
		return nil, err
	}
	if len(resp.Choices) == 0 || resp.Choices[0].Message == nil {
		return nil, fmt.Errorf("summarization response has no message choice")
	}
	content, ok := resp.Choices[0].Message.ContentString()
	if !ok {
		return nil, fmt.Errorf("summarization response content is not text")
	}
	return &SummaryResponse{Content: content}, nil
}
