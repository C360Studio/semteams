package contract

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"sync"
	"testing"

	"github.com/c360studio/semengine/message"
	"github.com/c360studio/semengine/processor/rule"
	"github.com/c360studio/semengine/types"
	semteamsvocab "github.com/c360studio/semteams/cmd/semteams/vocab"
	"github.com/c360studio/semteams/internal/agentic/rulefamily"
	agvocab "github.com/c360studio/semteams/internal/agentic/vocab"
	"github.com/stretchr/testify/require"
)

// The contract tests drive SemTeams's publish_agent handler
// (internal/agentic/rulefamily) as the rule processor does: Check at load,
// Run with the firing's execution context and an Outputs stand-in. SemEngine
// exports no executor for one action outside a running rule processor, and
// documents Outputs stand-ins as the way to test a product handler
// (processor/rule/outputs.go:15-22).

// publishAgentFields is the test-local view of a publish_agent action body;
// it reads the JSON keys, never the handler's own decode.
type publishAgentFields struct {
	Subject           string `json:"subject"`
	Role              string `json:"role"`
	Model             string `json:"model"`
	LoopMaxIterations string `json:"loop_max_iterations"`
	ForEach           string `json:"for_each"`
}

func publishAgentBody(t *testing.T, action rule.Action) publishAgentFields {
	t.Helper()
	var fields publishAgentFields
	require.NoError(t, json.Unmarshal(action.Body, &fields))
	return fields
}

// ruleFamilyPublisher is the Outputs stand-in: it captures what the handler
// publishes and the triples it writes. It proves emission, not NATS delivery.
type ruleFamilyPublisher struct {
	mu       sync.Mutex
	subjects []string
	messages [][]byte
	triples  []message.Triple
}

func (p *ruleFamilyPublisher) Publish(_ context.Context, subject string, data []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.subjects = append(p.subjects, subject)
	p.messages = append(p.messages, append([]byte(nil), data...))
	return nil
}

func (p *ruleFamilyPublisher) AddTriple(_ context.Context, subject, predicate string, object any) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.triples = append(p.triples, message.Triple{Subject: subject, Predicate: predicate, Object: object})
	return nil
}

// runPublishAgent checks and runs one publish_agent action with no lifecycle
// manager and no tool registry, as frozen NewActionExecutorFull(logger, nil,
// publisher, platform) did.
func runPublishAgent(t *testing.T, platform types.PlatformMeta, action rule.Action, ec *rule.ExecutionContext, out rule.Outputs) error {
	t.Helper()
	handler := rulefamily.NewPublishAgentHandler(rulefamily.Config{Platform: platform, Logger: discardLogger()})
	if err := handler.Check(action); err != nil {
		return err
	}
	return handler.Run(t.Context(), action, ec, out)
}

// contractRuleHandlers is the rule processor's handler set: the built-ins
// plus SemTeams's, with triple writes and lifecycle actions on. rule.Load
// refuses an undeclared predicate, so the vocabularies register first, as
// cmd/semteams/main.go does at boot; both Register calls are idempotent.
func contractRuleHandlers(t *testing.T, platform types.PlatformMeta) rule.Handlers {
	t.Helper()
	agvocab.Register()
	semteamsvocab.Register()
	handlers, err := rule.NewHandlers(rulefamily.Handlers(rulefamily.Config{Platform: platform, Logger: discardLogger()}),
		rule.HandlerConfig{TripleWrites: true, LifecycleActions: true})
	require.NoError(t, err)
	return handlers
}

// decodeRuleFile decodes a rule file as the rule processor does.
func decodeRuleFile(t *testing.T, path string) rule.Definition {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	def, err := rule.DecodeDefinition(bytes.TrimSpace(data), path)
	require.NoError(t, err)
	return def
}

// loadContractRule loads def with the product handler set.
func loadContractRule(t *testing.T, platform types.PlatformMeta, def rule.Definition, source string) *rule.Rule {
	t.Helper()
	loaded, err := rule.Load(def, source, contractRuleHandlers(t, platform))
	require.NoError(t, err)
	return loaded
}
