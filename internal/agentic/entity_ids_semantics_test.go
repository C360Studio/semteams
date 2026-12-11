package agentic_test

import (
	"strings"
	"testing"

	semtypes "github.com/c360studio/semengine/pkg/types"
	"github.com/c360studio/semteams/internal/agentic"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFrameworkBuildersMintUnderDeploymentAuthorityInCanonicalOrder pins, for
// every framework identity family, that positions 1-2 are the supplied
// deployment authority and positions 3-4 are `<component>.<reserved-domain>`
// in the canonical org.platform.system.domain.type.instance order (ADR-102
// d1, d2, d4). ADR-076's fixed `semstreams.framework` namespace is gone.
//
// carried from SemStreams 8b99efe9 (inherited coverage)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestFrameworkBuildersMintUnderDeploymentAuthorityInCanonicalOrder(t *testing.T) {
	t.Parallel()

	const org, platform = "acme", "dep1"
	tests := []struct {
		name     string
		build    func(t *testing.T) string
		wantMid  string // positions 3-5: system.domain.type
		wantLeaf string // position 6 when fixed by the fixture, "" when derived
	}{
		{"model endpoint", func(*testing.T) string { return agentic.ModelEndpointEntityID(org, platform, "claude-sonnet") }, "model-registry.agent.endpoint", "claude-sonnet"},
		{"loop execution", func(*testing.T) string { return agentic.LoopExecutionEntityID(org, platform, "abc123") }, "agentic-loop.agent.execution", "abc123"},
		{"loop execution (Try)", func(t *testing.T) string {
			id, err := agentic.TryLoopExecutionEntityID(org, platform, "abc123")
			require.NoError(t, err)
			return id
		}, "agentic-loop.agent.execution", "abc123"},
		{"chain execution", func(*testing.T) string { return agentic.ChainExecutionEntityID(org, platform, "chain1") }, "chain.agent.execution", "chain1"},
		{"chain execution (Try)", func(t *testing.T) string {
			id, err := agentic.TryChainExecutionEntityID(org, platform, "chain1")
			require.NoError(t, err)
			return id
		}, "chain.agent.execution", "chain1"},
		{"lesson", func(*testing.T) string { return agentic.AgentLessonEntityID(org, platform, "lesson-1") }, "lesson.agent.record", "lesson-1"},
		{"web observation", func(t *testing.T) string {
			id, _, err := agentic.TryWebObservationEntityID(org, platform, "https://example.org/a")
			require.NoError(t, err)
			return id
		}, "web.agent.observation", ""},
		{"ops diagnosis", func(*testing.T) string { return agentic.OpsDiagnosisEntityID(org, platform, "diag-1") }, "diagnosis.ops.finding", "diag-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			id := tt.build(t)
			require.NoError(t, semtypes.ValidateEntityID(id), id)
			parsed, err := semtypes.ParseEntityID(id)
			require.NoError(t, err)
			assert.Equal(t, org, parsed.Org, id)
			assert.Equal(t, platform, parsed.Platform, id)
			assert.Equal(t, tt.wantMid, parsed.System+"."+parsed.Domain+"."+parsed.Type, id)
			assert.True(t, semtypes.IsFrameworkEntityDomain(parsed.Domain), "domain %q is not framework-reserved: %s", parsed.Domain, id)
			if tt.wantLeaf != "" {
				assert.Equal(t, tt.wantLeaf, parsed.Instance, id)
			}
			assert.False(t, strings.Contains(id, "semstreams.framework"), "ADR-076 fixed namespace survives in %s", id)
		})
	}
}

// TestFrameworkPrefixesAndPatternsFollowCanonicalOrder pins the record prefix,
// the gated-DAG fan-out pattern (re-slotted under `agent`, O-9), and the
// loop-id extractor against the canonical order.
//
// carried from SemStreams 8b99efe9 (inherited coverage)
// spec: openspec/changes/semengine-swap/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestFrameworkPrefixesAndPatternsFollowCanonicalOrder(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "acme.dep1.lesson.agent.record", agentic.AgentLessonRecordPrefix("acme", "dep1"))
	require.NoError(t, semtypes.ValidateEntityIDPrefix(agentic.AgentLessonRecordPrefix("acme", "dep1")))
	assert.True(t, strings.HasPrefix(agentic.AgentLessonEntityID("acme", "dep1", "x"), agentic.AgentLessonRecordPrefix("acme", "dep1")+"."))

	// Frozen SemStreams processor/gated-dag.FanOutEntityIDPattern; gated-dag
	// is not composed in SemTeams, so the pattern is inlined.
	const gatedDAGFanOutEntityIDPattern = "*.*.gated-dag.agent.fanout.*"
	matched, err := semtypes.MatchEntityIDPattern(gatedDAGFanOutEntityIDPattern, "acme.dep1.gated-dag.agent.fanout.f1")
	require.NoError(t, err)
	assert.True(t, matched)

	loopID, ok := agentic.LoopIDFromExecutionEntityID("acme.dep1.agentic-loop.agent.execution.abc123")
	assert.True(t, ok)
	assert.Equal(t, "abc123", loopID)
	// The retired order org.platform.domain.system.type.instance must NOT parse
	// as a loop execution. Kept as a literal, not derived from the canonical one:
	// a token-order sweep over this file flattened it into the positive case once.
	const retiredOrder = "acme.dep1.agent.agentic-loop.execution.abc123"
	_, ok = agentic.LoopIDFromExecutionEntityID(retiredOrder)
	assert.False(t, ok, "the retired order must not be admitted as a loop execution")
}
