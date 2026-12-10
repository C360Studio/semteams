//go:build integration

package contract

import "testing"

// These tests ran the autoresearch reply rules through the frozen SemStreams
// matcher, StatefulEvaluator and ActionExecutor, which SemEngine does not
// export (it runs rules only inside its rule processor). Phase B re-homes them.

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Autoresearch returns use the run's authoritative origin
func TestAutoresearchReplyNativeOrigin(t *testing.T) {
	t.Skip("phase B: task 2.5 replaces this (#404)")
}

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Autoresearch returns use the run's authoritative origin
func TestAutoresearchReplyPhaseAndOriginGuards(t *testing.T) {
	t.Skip("phase B: task 2.5 replaces this (#404)")
}

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Autoresearch returns use the run's authoritative origin
func TestAutoresearchReplyExistingRunMint(t *testing.T) {
	t.Skip("phase B: task 2.5 replaces this (#404)")
}

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Autoresearch returns use the run's authoritative origin
func TestAutoresearchIterationCapAboveDefaultActionLimit(t *testing.T) {
	t.Skip("phase B: task 2.5 replaces this (#404)")
}

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Autoresearch returns use the run's authoritative origin
func TestAutoresearchReplySourceBoundaries(t *testing.T) {
	t.Skip("phase B: task 2.5 replaces this (#404)")
}

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Autoresearch returns use the run's authoritative origin
func TestAutoresearchReplyAmbiguousSourceAnchor(t *testing.T) {
	t.Skip("phase B: task 2.5 replaces this (#404)")
}

// spec: openspec/specs/framework-adoption/spec.md#Requirement: Autoresearch returns use the run's authoritative origin
func TestAutoresearchReplyAdmitsChildOfTerminalRun(t *testing.T) {
	t.Skip("phase B: task 2.5 replaces this (#404)")
}
