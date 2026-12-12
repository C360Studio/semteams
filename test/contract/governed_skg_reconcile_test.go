package contract

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	semtypes "github.com/c360studio/semengine/pkg/types"
	"github.com/stretchr/testify/require"
)

// Rule-pack projection reconcile fences (beta.160 dialect; historically the
// ADR-056 #278 replace_owned lane through beta.159).
//
// These pins guard the rule-pack projection adoption: the substrate rule
// processor declares pack_id "semteams" + a reconcile-mode projection
// contract, and the autoresearch single-valued scalar-replace rules
// (best.value / best.experiment_id / run.status) write via the
// `reconcile_predicates` lane whose predicate set falls INSIDE that contract.
//
// Why this is a structural gate and not a comment: the framework's boot-time
// projection derivation (processor/rule/projection_derivation.go
// validateProjectionActionSelectors + validateDeclaredProjectionSuperset)
// HARD-FAILS boot when a reconcile_predicates action names a predicate outside
// the pack's declared reconcile groups — a misconfigured envelope is a
// boot-abort, not a degraded run. This test reproduces that envelope check over the committed
// config so the drift surfaces in CI (and in a code review) rather than at
// container start. It also reproduces the "predicate must be a literal" rule:
// a `$`-bearing replace_owned predicate is rejected at load.
//
// Owner-claim disjointness (rule-pack.semteams's autoresearch.* predicates vs
// the lifecycle agent-run owner's agent.run.* predicates on the SAME
// *.*.chain.agent.execution.* entity pattern) is verified live at boot — the
// multi-owner-by-predicate-group pattern is observe-only on this tag (an overlap
// would WARN, not brick). It is not re-derived here; this test scopes to the
// boot-fatal envelope.

// ownershipFlowConfig is the minimal slice of a flow config needed to read the
// rule processor's pack_id + projection contracts.
type ownershipFlowConfig struct {
	Components map[string]struct {
		Name   string          `json:"name"`
		Config json.RawMessage `json:"config"`
	} `json:"components"`
}

type ruleProcessorOwnershipConfig struct {
	PackID              string `json:"pack_id"`
	ProjectionContracts []struct {
		Name          string `json:"name"`
		EntityPattern string `json:"entity_pattern"`
		Groups        []struct {
			Name       string   `json:"name"`
			Mode       string   `json:"mode"`
			Predicates []string `json:"predicates"`
		} `json:"groups"`
	} `json:"projection_contracts"`
}

// ownershipRuleJSON captures EVERY action list a replace_owned action can appear
// in, matching the framework's validateRuleReplaceOwnedActions (semstreams
// processor/rule/processor.go), which validates all five lists uniformly:
// on_enter, on_exit, while_true, on_recovery (expression rules) + actions (cron
// rules). Missing while_true/on_recovery here would let a replace_owned action in
// those blocks slip past CI and hard-fail boot in production — the exact failure
// this test exists to prevent.
type ownershipRuleJSON struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Entity struct {
		Pattern string `json:"pattern"`
	} `json:"entity"`
	OnEnter    []ownershipActionJSON `json:"on_enter"`
	OnExit     []ownershipActionJSON `json:"on_exit"`
	WhileTrue  []ownershipActionJSON `json:"while_true"`
	OnRecovery []ownershipActionJSON `json:"on_recovery"`
	Actions    []ownershipActionJSON `json:"actions"`
}

type ownershipActionJSON struct {
	ID                 string `json:"id"`
	Type               string `json:"type"`
	Predicate          string `json:"predicate"`
	Subject            string `json:"subject"`
	ProjectionContract string `json:"projection_contract"`
	ProjectionGroup    string `json:"projection_group"`
}

func (r ownershipRuleJSON) allActions() []ownershipActionJSON {
	out := make([]ownershipActionJSON, 0,
		len(r.OnEnter)+len(r.OnExit)+len(r.WhileTrue)+len(r.OnRecovery)+len(r.Actions))
	out = append(out, r.OnEnter...)
	out = append(out, r.OnExit...)
	out = append(out, r.WhileTrue...)
	out = append(out, r.OnRecovery...)
	out = append(out, r.Actions...)
	return out
}

const (
	flowBootstrapPath    = "../../configs/flow-bootstrap.json"
	e2eFlowBootstrapPath = "../../configs/e2e-flow-bootstrap.json"
	rulesRootDir         = "../../configs/rules"
	expectedPackID       = "semteams"
	runAnchorPattern     = "*.*.chain.agent.execution.*"
)

// loadRuleProcessorOwnership reads the named flow config and returns the rule
// processor component's ownership config.
func loadRuleProcessorOwnership(t *testing.T, flowPath string) ruleProcessorOwnershipConfig {
	t.Helper()
	raw, err := os.ReadFile(flowPath) //nolint:gosec // test-controlled config path
	require.NoError(t, err, "read flow config %s", flowPath)

	var flow ownershipFlowConfig
	require.NoError(t, json.Unmarshal(raw, &flow), "unmarshal flow config %s", flowPath)

	comp, ok := flow.Components["rule"]
	require.Truef(t, ok, "%s: missing 'rule' component", flowPath)
	require.Equalf(t, "rule-processor", comp.Name, "%s: 'rule' component is not the rule-processor factory", flowPath)

	var cfg ruleProcessorOwnershipConfig
	require.NoError(t, json.Unmarshal(comp.Config, &cfg), "unmarshal rule processor config %s", flowPath)
	return cfg
}

// declaredReplaceOwnedPredicates returns the union of every ModeReplaceOwned
// group's predicates across the processor's contracts — the boot-time envelope.
func declaredReplaceOwnedPredicates(cfg ruleProcessorOwnershipConfig) map[string]struct{} {
	set := map[string]struct{}{}
	for _, c := range cfg.ProjectionContracts {
		for _, g := range c.Groups {
			if g.Mode != "reconcile" {
				continue
			}
			for _, p := range g.Predicates {
				set[p] = struct{}{}
			}
		}
	}
	return set
}

// TestReconcile_FlowConfigsDeclarePackContract pins that BOTH the production
// and e2e flow configs declare the rule-pack projection ownership identically:
// pack_id "semteams" + an autoresearch replace-owned contract on the run-anchor
// entity pattern carrying the three migrated single-valued predicates. The e2e
// config is a mock-LLM clone of production (CLAUDE.md), so the ownership shape
// must match or the mock journey would validate a different envelope than ships.
func TestReconcile_FlowConfigsDeclarePackContract(t *testing.T) {
	wantPredicates := []string{
		// PR #219 — autoresearch single-valued scalar replaces.
		"autoresearch.best.value",
		"autoresearch.best.experiment-id",
		"autoresearch.run.status",
		// Fast-follow — autoresearch iteration presence marker.
		"autoresearch.iteration.pending",
		// The dev-via-test retry/iteration gates left the envelope when the
		// dev packs were parked (ADR-058); re-add them (in canonical
		// three-segment form) when the pack is re-authored and re-wired.
	}

	for _, flowPath := range []string{flowBootstrapPath, e2eFlowBootstrapPath} {
		cfg := loadRuleProcessorOwnership(t, flowPath)

		require.Equalf(t, expectedPackID, cfg.PackID,
			"%s: rule processor must declare pack_id %q so replace_owned actions resolve owner rule-pack.%s",
			flowPath, expectedPackID, expectedPackID)

		// Find the autoresearch contract.
		var found bool
		declared := declaredReplaceOwnedPredicates(cfg)
		for _, c := range cfg.ProjectionContracts {
			if c.EntityPattern == runAnchorPattern {
				found = true
			}
		}
		require.Truef(t, found,
			"%s: expected a projection contract on the run-anchor pattern %q (where autoresearch.best.* + run.status are stamped)",
			flowPath, runAnchorPattern)

		for _, p := range wantPredicates {
			_, ok := declared[p]
			require.Truef(t, ok,
				"%s: predicate %q must be in a replace-owned projection-contract group; "+
					"otherwise its replace_owned rule action hard-fails boot", flowPath, p)
		}
	}
}

// TestReconcile_RuleActionsWithinDeclaredEnvelope reproduces the framework's
// boot-time envelope check across every BOOTSTRAP-WIRED rule file: every
// replace_owned action's predicate MUST be a literal (no `$` substitution) AND
// fall inside the production config's declared replace-owned predicate set. A
// failure here is a boot-abort in production — catch it in CI. Parked packs
// (unwired from flow-bootstrap, ADR-058) are out of scope: their files stay on
// disk in the pre-migration dialect and never reach the boot-time check.
func TestReconcile_RuleActionsWithinDeclaredEnvelope(t *testing.T) {
	declared := declaredReplaceOwnedPredicates(loadRuleProcessorOwnership(t, flowBootstrapPath))
	require.NotEmpty(t, declared, "production config declares no replace-owned predicates — envelope check is vacuous")

	var scanned int
	for _, path := range bootstrapLoadedRules(t) {
		raw, readErr := os.ReadFile(path) //nolint:gosec // test-controlled config path
		require.NoError(t, readErr, "read rule file %s", path)

		var rule ownershipRuleJSON
		require.NoErrorf(t, json.Unmarshal(raw, &rule), "unmarshal rule file %s", path)

		for _, a := range rule.allActions() {
			if a.Type != "reconcile_predicates" {
				continue
			}
			scanned++
			require.Falsef(t, strings.Contains(a.Predicate, "$"),
				"%s action %q: replace_owned predicate %q must be a literal (no $ substitution) — the loader rejects $-bearing predicates",
				path, a.ID, a.Predicate)
			_, ok := declared[a.Predicate]
			require.Truef(t, ok,
				"%s action %q: replace_owned predicate %q is OUTSIDE the declared replace-owned envelope %v — "+
					"this hard-fails boot. Add it to a projection_contract replace-owned group in flow-bootstrap.json "+
					"(and e2e-flow-bootstrap.json), or use add_triple/update_triple.",
				path, a.ID, a.Predicate, keysOf(declared))
		}
	}
	require.Positive(t, scanned, "no replace_owned actions found in bootstrap-wired rules — the migration regressed to update_triple/add_triple")
}

// TestReconcile_MigratedRulesUseOwnedLane is the regression pin against a
// silent revert: the three autoresearch scalar-replace predicates MUST be
// written by a replace_owned action (not the non-atomic update_triple they used
// 2026-06-03..2026-06-14, nor an appending add_triple). Keyed by (file,
// predicate) so a reorder of actions within a rule does not flake the test.
//
// spec: openspec/specs/framework-adoption/spec.md#Requirement: Frozen framework adoption preserves qualified product behavior
func TestReconcile_MigratedRulesUseOwnedLane(t *testing.T) {
	type target struct {
		file      string
		predicate string
	}
	targets := []target{
		// PR #219 — autoresearch single-valued scalar replaces.
		{"../../configs/rules/autoresearch/04c-execute-promote-best-on-kept.json", "autoresearch.best.value"},
		{"../../configs/rules/autoresearch/04c-execute-promote-best-on-kept.json", "autoresearch.best.experiment-id"},
		{"../../configs/rules/autoresearch/05-iteration-dispatch.json", "autoresearch.run.status"},
		// Fast-follow — autoresearch iteration presence marker (set 04a/04b, clear 05).
		{"../../configs/rules/autoresearch/04a-execute-stamp-completion.json", "autoresearch.iteration.pending"},
		{"../../configs/rules/autoresearch/04b-execute-stamp-failed.json", "autoresearch.iteration.pending"},
		{"../../configs/rules/autoresearch/05-iteration-dispatch.json", "autoresearch.iteration.pending"},
		// The run's first values, seeded by a rule so the rules' reconciles
		// replace them (SemEngine reconciles only the writer's statements).
		{"../../configs/rules/autoresearch/02-baseline-seed-run-state.json", "autoresearch.run.status"},
		{"../../configs/rules/autoresearch/02-baseline-seed-run-state.json", "autoresearch.best.value"},
		{"../../configs/rules/autoresearch/02-baseline-seed-run-state.json", "autoresearch.best.experiment-id"},
		{"../../configs/rules/autoresearch/02-baseline-seed-run-state.json", "autoresearch.iteration.pending"},
		// The dev-via-test retry gates left this pin when the pack was PARKED
		// (ADR-058) — those files stay on disk in the pre-beta.160 dialect
		// (replace_owned) and are deliberately NOT audited. Re-add their rows
		// (re-authored onto reconcile_predicates) when the pack is re-wired.
	}

	for _, tg := range targets {
		raw, err := os.ReadFile(tg.file) //nolint:gosec // test-controlled config path
		require.NoError(t, err, "read %s", tg.file)
		var rule ownershipRuleJSON
		require.NoError(t, json.Unmarshal(raw, &rule), "unmarshal %s", tg.file)

		// Assert EVERY action touching this predicate is on the owned lane —
		// not just the last one — so a future mixed-lane write (one
		// replace_owned + one stray add_triple/remove_triple on the same
		// predicate in the same file) can't slip past on last-write-wins.
		var lanes []string
		for _, a := range rule.allActions() {
			if a.Predicate == tg.predicate {
				lanes = append(lanes, a.Type)
			}
		}
		require.NotEmptyf(t, lanes, "%s: predicate %q has no triple action — migration regressed", tg.file, tg.predicate)
		for _, lane := range lanes {
			require.Equalf(t, "reconcile_predicates", lane,
				"%s: predicate %q must be written ONLY by replace_owned actions (atomic owned replace, ADR-056 Decision 3), got %q among %v",
				tg.file, tg.predicate, lane, lanes)
		}
	}
}

// TestReconcile_ResolvedTargetsWithinContractScope mirrors the framework's
// boot-time obligation validation (semstreams
// processor/rule/projection_derivation.go validateDeclaredProjectionSuperset)
// for every wired replace_owned action:
//
//  1. The named contract must be declared, hold the named group in
//     replace-owned mode, and cover the action's predicate — upstream checks
//     these for EVERY obligation, including dynamic-subject ones (go-reviewer
//     C1: a projection_contract typo in 04a/b/c was CI-green, boot-dead).
//  2. For statically resolved targets — subject ""/"$entity.id" (the firing
//     entity, i.e. the rule's entity.pattern) or a literal entity ID — the
//     contract's entity_pattern must CONTAIN the resolved target pattern.
//     Dynamic $-template subjects (e.g. $entity.triple.agent.lineage.<key>)
//     are unresolved at boot and exempt from containment ONLY, exactly as
//     upstream's `if obligation.unresolved { continue }` skips just that step.
//
// The entity.pattern blanket sweep tripped step 2 live (2026-08-14): rule 05
// fires on the run entity but declared *.*.*.*.*.*, which the contract scope
// *.*.chain.agent.execution.* cannot contain — a boot-abort the structural
// entity.pattern fence could not see. This is the go-test-speed pin for the
// class.
//
// Intentional divergence from upstream: a firing-entity target on a
// pattern-less rule is "unresolved" (containment-exempt) upstream, but here it
// fails — TestWiredRulesDeclareEntityPattern already outlaws pattern-less
// wired rules (the beta.159 silent-skip class), so the strictness is aligned;
// do not "fix" this back to upstream's exemption.
//
// Auditing bootstrapLoadedRules (production's rules_files) against BOTH flow
// configs' contracts is sound because TestBootstrapRuleListsMatch pins the two
// rules_files lists identical.
func TestReconcile_ResolvedTargetsWithinContractScope(t *testing.T) {
	type groupDecl struct {
		mode       string
		predicates []string
	}
	type contractDecl struct {
		pattern string
		groups  map[string]groupDecl
	}
	for _, flowPath := range []string{flowBootstrapPath, e2eFlowBootstrapPath} {
		cfg := loadRuleProcessorOwnership(t, flowPath)
		contracts := map[string]contractDecl{}
		for _, c := range cfg.ProjectionContracts {
			// Upstream hard-fails duplicate contract names before any
			// containment runs; last-write-wins here would mask that.
			_, dup := contracts[c.Name]
			require.Falsef(t, dup,
				"%s: duplicate projection contract %q — upstream boot-aborts on duplicates", flowPath, c.Name)
			decl := contractDecl{pattern: c.EntityPattern, groups: map[string]groupDecl{}}
			for _, g := range c.Groups {
				decl.groups[g.Name] = groupDecl{mode: g.Mode, predicates: g.Predicates}
			}
			contracts[c.Name] = decl
		}
		var checked int
		for _, path := range bootstrapLoadedRules(t) {
			raw, err := os.ReadFile(path) //nolint:gosec // test-controlled config path
			require.NoError(t, err, "read rule file %s", path)
			var rule ownershipRuleJSON
			require.NoErrorf(t, json.Unmarshal(raw, &rule), "unmarshal rule file %s", path)

			for _, a := range rule.allActions() {
				if a.Type != "reconcile_predicates" {
					continue
				}
				// Step 1 — contract/group/mode/predicate: EVERY obligation,
				// dynamic subjects included (upstream lines 255-296).
				c, ok := contracts[a.ProjectionContract]
				require.Truef(t, ok,
					"%s action %q: replace_owned references undeclared projection contract %q in %s — boot-abort",
					path, a.ID, a.ProjectionContract, flowPath)
				g, ok := c.groups[a.ProjectionGroup]
				require.Truef(t, ok,
					"%s action %q: contract %q does not cover projection group %q in %s — boot-abort",
					path, a.ID, a.ProjectionContract, a.ProjectionGroup, flowPath)
				require.Equalf(t, "reconcile", g.mode,
					"%s action %q: contract %q group %q uses mode %q, want replace-owned — boot-abort",
					path, a.ID, a.ProjectionContract, a.ProjectionGroup, g.mode)
				require.Containsf(t, g.predicates, a.Predicate,
					"%s action %q: contract %q group %q does not cover predicate %q — boot-abort",
					path, a.ID, a.ProjectionContract, a.ProjectionGroup, a.Predicate)

				// Step 2 — containment for statically resolved targets only
				// (upstream inferProjectionActionPattern + the containment
				// check; dynamic $-subjects are exempt from THIS step only).
				target := rule.Entity.Pattern
				switch {
				case a.Subject == "" || a.Subject == "$entity.id":
					// firing entity — the rule's declared pattern
				case strings.Contains(a.Subject, "$"):
					continue
				default:
					// Literal subjects must be canonical entity IDs upstream
					// (ValidateEntityID — no wildcards) before containment.
					require.NoErrorf(t, semtypes.ValidateEntityID(a.Subject),
						"%s action %q: literal replace_owned subject %q is not a canonical entity ID — boot-abort",
						path, a.ID, a.Subject)
					target = a.Subject
				}
				checked++
				// Upstream validates both sides via ValidateEntityIDPattern
				// (six canonical positions) before comparing — use the real
				// validators, not a hand mirror.
				require.NoErrorf(t, semtypes.ValidateEntityIDPattern(c.pattern),
					"%s: contract %q entity_pattern %q is not a valid entity-ID pattern", flowPath, a.ProjectionContract, c.pattern)
				require.NoErrorf(t, semtypes.ValidateEntityIDPattern(target),
					"%s action %q: resolved target pattern %q is not a valid entity-ID pattern", path, a.ID, target)
				require.Truef(t, patternContains(c.pattern, target),
					"%s action %q: contract %q entity_pattern %q does not contain the resolved target pattern %q — "+
						"this hard-fails rule load at boot. Narrow the rule's entity.pattern to the contract scope "+
						"(or widen the contract).",
					path, a.ID, a.ProjectionContract, c.pattern, target)
			}
		}
		require.Positivef(t, checked,
			"%s: no resolved-target replace_owned actions checked — fence is vacuous", flowPath)
	}
}

// patternContains mirrors the segment comparison in semstreams
// projectionPatternContains; both inputs are pre-validated with
// semtypes.ValidateEntityIDPattern above, matching upstream's order.
func patternContains(declared, derived string) bool {
	dp, vp := strings.Split(declared, "."), strings.Split(derived, ".")
	if len(dp) != len(vp) {
		return false
	}
	for i := range dp {
		if dp[i] != "*" && dp[i] != vp[i] {
			return false
		}
	}
	return true
}

func keysOf(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
