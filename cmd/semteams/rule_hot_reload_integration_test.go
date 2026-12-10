//go:build integration

package main

import "testing"

// TestRootRuleManagerHotReloadsIntoTheProcessor proves the parts the root
// composes, assembled by hand in the root's shape: the rule ConfigManager
// registers its family with the config manager through
// StartValidatedConfigManager, the "rule-config" service starts it once the
// processor runs, and a rule saved through the manager's CRUD reaches the
// running processor's ApplyConfigUpdate. It passes the processor as the target
// directly, so it does not prove how the production root finds its targets;
// TestBinaryBootOrder (internal/maxdelivery) pins that wiring in run.go and
// TestComponentsImplementingReturnsTheBuiltComponentsThatImplementTheSeam
// (service) proves the walk it uses.
//
// upstream spec: semstreams component-runtime-config / Config Manager delivers a registered key family to its owner
//
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestRootRuleManagerHotReloadsIntoTheProcessor(t *testing.T) {
	// Drove the deleted rule-config service over frozen
	// Processor.ApplyConfigUpdate; SemEngine's rule.ConfigManager applies
	// stored rules itself (processor/rule/config_manager.go:115). Task 4.2's
	// stored-rule restart test replaces it.
	t.Skip("phase B: task 2.5 replaces this (#404)")
}
